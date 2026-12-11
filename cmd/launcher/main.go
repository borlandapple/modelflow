// Command launcher 是 ModelFlow AI 的一键启动器（Windows 双击即用）。
//
// 流程：检查 Docker → 就绪 PostgreSQL 容器 → 迁移 → 种子数据 → 启动 api + worker → 打开浏览器。
// 所有文件在启动器同目录：modelflow-api.exe / modelflow-worker.exe / modelflow-migrate.exe /
// web/dist / migrations / .env(可选)。
// 退出启动器（回车或 Ctrl+C）会一并停止 api 与 worker 子进程。
package main

import (
	"bufio"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
)

const pgContainer = "modelflow-postgres"
const pgImage = "postgres:16-alpine"
const pgVolume = "modelflow_pgdata"

type config struct {
	dbUser, dbPass, dbName string
	dbPort                 string // 宿主机端口
	serverAddr             string
	masterKey, jwtSecret   string
}

// managed 保存由本启动器拉起的子进程（API + Worker），退出时一并清理。
// 复用已运行实例的分支不会写入这里，避免误杀外部进程。
var (
	managedMu sync.Mutex
	managed   []*exec.Cmd
)

func track(cmd *exec.Cmd) {
	managedMu.Lock()
	managed = append(managed, cmd)
	managedMu.Unlock()
}

// stopManaged 终止所有本启动器拉起的子进程并等待退出。
// Windows 上 Process.Kill 走 TerminateProcess（不可捕获），但能保证「一并退出」。
func stopManaged() {
	managedMu.Lock()
	procs := append([]*exec.Cmd(nil), managed...)
	managed = nil
	managedMu.Unlock()
	for _, cmd := range procs {
		if cmd.Process == nil {
			continue
		}
		_ = cmd.Process.Kill()
	}
	for _, cmd := range procs {
		if cmd.Process == nil {
			continue
		}
		_, _ = cmd.Process.Wait()
	}
}

func main() {
	dir := exeDir()
	fmt.Println("==============================================")
	fmt.Println("  ModelFlow AI 一键启动")
	fmt.Println("==============================================")
	noOpen := len(os.Args) > 1 && os.Args[1] == "-no-open"

	if err := run(dir, noOpen); err != nil {
		fmt.Println()
		fmt.Println("[启动失败]", err)
		fmt.Println()
		fmt.Println("排查建议：")
		fmt.Println("  1) 是否已安装并启动 Docker Desktop（系统托盘有鲸鱼图标）")
		fmt.Println("  2) 首次启动需要联网下载 PostgreSQL 镜像，网络受限时见包内 README.txt")
		fmt.Println()
		stopManaged() // 失败前可能已拉起 API/Worker，避免残留
		pause()
		os.Exit(1)
	}
	waitForExit()
	stopManaged()
}

func run(dir string, noOpen bool) error {
	// 0. 文件完整性（worker.exe 缺失时降级为警告，兼容旧包）
	for _, need := range []string{"modelflow-api.exe", "modelflow-migrate.exe", "web/dist/index.html", "migrations"} {
		if _, err := os.Stat(filepath.Join(dir, need)); err != nil {
			return fmt.Errorf("缺少 %s（发布包不完整）", need)
		}
	}

	cfg, err := loadOrInitConfig(dir)
	if err != nil {
		return err
	}

	// 1. Docker 可用性
	if err := dockerReady(); err != nil {
		return err
	}

	// 2. PostgreSQL 容器
	if err := ensurePostgres(cfg); err != nil {
		return err
	}

	// 3. 迁移
	fmt.Println("· 初始化/检查数据库结构 ...")
	if out, err := runCmdEnv(dir, dbEnv(cfg), filepath.Join(dir, "modelflow-migrate.exe"), "--action=migrate"); err != nil {
		return fmt.Errorf("数据库迁移失败: %v\n%s", err, out)
	}

	// 4. 种子数据（幂等，仅空库时实际写入）
	// F2-12：seed 失败必须显式提示，不能静默吞掉；但种子只是默认演示数据，
	// 数据库结构与已有用户数据均完好，失败不应阻断服务启动（用户仍可登录并使用既有配置）。
	if _, err := runCmd(dir, "docker", "cp",
		filepath.Join(dir, "migrations", "seed_admin.sql"),
		pgContainer+":/tmp/seed.sql"); err != nil {
		fmt.Printf("· [警告] 复制种子 SQL 失败（不影响已有数据）: %v\n", err)
	} else if out, err := runCmd(dir, "docker", "exec", pgContainer,
		"psql", "-U", cfg.dbUser, "-d", cfg.dbName, "-v", "ON_ERROR_STOP=1", "-f", "/tmp/seed.sql"); err != nil {
		fmt.Printf("· [警告] 种子数据写入失败（不影响已有数据，可稍后手动执行 migrations/seed_admin.sql）: %v\n%s\n", err, out)
	}

	// 5. 启动 api（若端口已有健康实例则复用）
	base := "http://localhost" + addrPort(cfg.serverAddr)
	if !healthOK(base) {
		fmt.Println("· 启动 ModelFlow 服务 ...")
		if err := startAPI(dir, cfg, base); err != nil {
			return err
		}
	} else {
		fmt.Println("· 检测到已在运行的 ModelFlow 服务，直接复用")
	}
	// 后台 Worker 随启动器拉起：多个 Worker 通过 SKIP LOCKED 竞争是安全的。
	startWorker(dir, cfg)

	// 6. 完成
	fmt.Println()
	fmt.Println("==============================================")
	fmt.Println("  启动完成！浏览器地址: " + base + "/")
	fmt.Println("  管理后台账号: admin@modelflow.local / admin123")
	fmt.Println("  API 地址:     " + base + "/v1/chat/completions (model=auto)")
	fmt.Println("==============================================")
	if !noOpen {
		openBrowser(base + "/")
	}
	return nil
}

// --- 步骤实现 ---

func dockerReady() error {
	if _, err := exec.LookPath("docker"); err != nil {
		return fmt.Errorf("未找到 docker 命令。请先安装 Docker Desktop: https://www.docker.com/products/docker-desktop/")
	}
	out, err := runCmd("", "docker", "info")
	if err != nil {
		_ = out
		return fmt.Errorf("Docker 未运行。请启动 Docker Desktop 并等待其就绪后重试")
	}
	return nil
}

func ensurePostgres(cfg *config) error {
	state, err := runCmd("", "docker", "inspect", "-f", "{{.State.Status}}", pgContainer)
	if err == nil {
		switch strings.TrimSpace(string(state)) {
		case "running":
			fmt.Println("· 复用已运行的数据库容器（数据保留）")
			return waitPgReady(cfg)
		case "exited":
			fmt.Println("· 启动已存在的数据库容器 ...")
			if _, err := runCmd("", "docker", "start", pgContainer); err != nil {
				return fmt.Errorf("启动数据库容器失败")
			}
			return waitPgReady(cfg)
		}
	}

	// 不存在 → 创建（首次需要拉镜像，可能耗时）
	fmt.Println("· 首次运行：创建数据库容器（需下载镜像，请稍候）...")
	if _, err := runCmd("", "docker", "image", "inspect", pgImage); err != nil {
		fmt.Println("  正在拉取镜像 " + pgImage + " ...（网络受限时见 README.txt 离线导入说明）")
		if out, err := runCmd("", "docker", "pull", pgImage); err != nil {
			return fmt.Errorf("拉取镜像失败（可离线导入，见 README.txt）: %s", lastLines(string(out), 2))
		}
	}
	args := []string{"run", "-d", "--name", pgContainer, "--restart", "unless-stopped",
		"-e", "POSTGRES_USER=" + cfg.dbUser,
		"-e", "POSTGRES_PASSWORD=" + cfg.dbPass,
		"-e", "POSTGRES_DB=" + cfg.dbName,
		"-p", cfg.dbPort + ":5432",
		"-v", pgVolume + ":/var/lib/postgresql/data",
		pgImage}
	if out, err := runCmd("", "docker", args...); err != nil {
		return fmt.Errorf("创建数据库容器失败: %s", lastLines(string(out), 2))
	}
	return waitPgReady(cfg)
}

func waitPgReady(cfg *config) error {
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		out, err := runCmd("", "docker", "exec", pgContainer, "pg_isready", "-U", cfg.dbUser)
		if err == nil && strings.Contains(string(out), "accepting connections") {
			fmt.Println("· 数据库就绪")
			return nil
		}
		time.Sleep(2 * time.Second)
	}
	return fmt.Errorf("数据库 60 秒内未就绪")
}

func startAPI(dir string, cfg *config, base string) error {
	logFile, err := os.OpenFile(filepath.Join(dir, "launcher.log"),
		os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		logFile = nil
	}
	api := exec.Command(filepath.Join(dir, "modelflow-api.exe"))
	api.Dir = dir
	api.Env = append(os.Environ(), apiEnv(cfg)...)
	if logFile != nil {
		api.Stdout = io.MultiWriter(logFile)
		api.Stderr = io.MultiWriter(logFile)
	}
	if err := api.Start(); err != nil {
		return fmt.Errorf("无法启动 modelflow-api.exe: %v", err)
	}
	track(api)
	fmt.Println("· 等待服务就绪 ...")
	for i := 0; i < 30; i++ {
		if healthOK(base) {
			return nil
		}
		time.Sleep(1 * time.Second)
	}
	_ = api.Process.Kill()
	out, _ := os.ReadFile(filepath.Join(dir, "launcher.log"))
	return fmt.Errorf("服务 30 秒内未就绪，详见 launcher.log:\n%s", lastLines(string(out), 8))
}

// startWorker 启动后台 Worker（结算补偿、画像重算、告警 Webhook、沙箱作业）。
// worker 无 HTTP 端口，只要 Start 成功即可；日志与 API 汇入同一 launcher.log。
// worker.exe 缺失（旧版包）时只打印警告，不阻断 API 启动。
func startWorker(dir string, cfg *config) {
	workerExe := filepath.Join(dir, "modelflow-worker.exe")
	if _, err := os.Stat(workerExe); err != nil {
		fmt.Println("· [警告] 未找到 modelflow-worker.exe，后台任务（补偿/画像/告警通知/沙箱）不会执行")
		return
	}
	logFile, err := os.OpenFile(filepath.Join(dir, "launcher.log"),
		os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		logFile = nil
	}
	w := exec.Command(workerExe)
	w.Dir = dir
	w.Env = append(os.Environ(), workerEnv(cfg)...)
	if logFile != nil {
		w.Stdout = io.MultiWriter(logFile)
		w.Stderr = io.MultiWriter(logFile)
	}
	if err := w.Start(); err != nil {
		fmt.Printf("· [警告] 无法启动 modelflow-worker.exe: %v（后台任务不可用）\n", err)
		return
	}
	track(w)
	fmt.Println("· 后台 Worker 已启动")
}

func workerEnv(cfg *config) []string {
	return append(dbEnv(cfg),
		"MOMELFLOW_CRYPTO_MASTER_KEY="+cfg.masterKey,
		"MOMELFLOW_AUTH_JWT_SECRET="+cfg.jwtSecret,
		"MOMELFLOW_LOG_LEVEL=info",
		"MOMELFLOW_SECURITY_DEV_MODE=true",
	)
}

// --- 配置 ---

func loadOrInitConfig(dir string) (*config, error) {
	envPath := filepath.Join(dir, ".env")
	vals := map[string]string{}
	if b, err := os.ReadFile(envPath); err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			if k, v, ok := strings.Cut(line, "="); ok {
				vals[strings.TrimSpace(k)] = strings.TrimSpace(v)
			}
		}
	}

	cfg := &config{
		dbUser:     vals["MOMELFLOW_DATABASE_USER"],
		dbName:     vals["MOMELFLOW_DATABASE_NAME"],
		dbPass:     vals["MOMELFLOW_DATABASE_PASSWORD"],
		dbPort:     vals["MOMELFLOW_DATABASE_PORT"],
		serverAddr: vals["MOMELFLOW_SERVER_ADDR"],
		masterKey:  vals["MOMELFLOW_CRYPTO_MASTER_KEY"],
		jwtSecret:  vals["MOMELFLOW_AUTH_JWT_SECRET"],
	}
	// master key 必须是合法 32 字节 base64（44 字符含尾部 =）。
	// 历史上多次出现复制/编辑时丢失尾部 = 导致 AES-256 解密全部失败、
	// 报错却伪装成"上游 401"的问题——启动时校验可以早发现早修。
	if cfg.masterKey != "" {
		decoded, decErr := base64.StdEncoding.DecodeString(cfg.masterKey)
		if decErr != nil || len(decoded) != 32 {
			return nil, fmt.Errorf(
				"MOMELFLOW_CRYPTO_MASTER_KEY 非法（长度 %d 字符，base64 解码后 %d 字节，需要恰好 32 字节 = 44 字符）；请检查 .env 是否被编辑器/复制粘贴截断，或删除该行让启动器从备份恢复/重新生成",
				len(cfg.masterKey), len(decoded))
		}
	}
	setDefaults := []string{}
	if cfg.dbUser == "" {
		cfg.dbUser = "modelflow"
	}
	if cfg.dbName == "" {
		cfg.dbName = "modelflow"
	}
	if cfg.dbPass == "" {
		cfg.dbPass = "modelflow"
		fmt.Println("[提示] 未设置数据库口令，使用开发默认值（本机使用可以，公网部署务必修改 .env）")
	}
	if cfg.dbPort == "" {
		cfg.dbPort = "5432"
	}
	if cfg.serverAddr == "" {
		cfg.serverAddr = ":8080"
	}
	// 密钥必须持久：写回 .env，同时在用户配置目录留一份按数据库身份命名的备份。
	// 重新解压/覆盖启动包时 .env 常被一起删掉，旧逻辑会生成新密钥，导致库中 Provider
	// 密文全部解不开（火山连接测试报 401）。备份让同一数据库的密钥自动续用。
	backupPath := secretBackupPath(cfg)
	validKey := func(s string) bool {
		decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(s))
		return err == nil && len(decoded) == 32
	}
	if cfg.masterKey != "" {
		if err := writeKeyBackup(backupPath, cfg.masterKey); err != nil {
			fmt.Printf("[警告] 无法写入主密钥备份 %s: %v\n", backupPath, err)
		}
	} else if b, err := os.ReadFile(backupPath); err == nil && validKey(string(b)) {
		cfg.masterKey = strings.TrimSpace(string(b))
		setDefaults = append(setDefaults, "MOMELFLOW_CRYPTO_MASTER_KEY="+cfg.masterKey)
		fmt.Printf("[提示] 已从密钥备份恢复 MOMELFLOW_CRYPTO_MASTER_KEY（%s），已有 Provider 密文可继续解密\n", backupPath)
	}
	// 备份缺失/损坏时才生成新密钥
	if cfg.masterKey == "" {
		cfg.masterKey = randomB64(32)
		setDefaults = append(setDefaults, "MOMELFLOW_CRYPTO_MASTER_KEY="+cfg.masterKey)
		if err := writeKeyBackup(backupPath, cfg.masterKey); err != nil {
			fmt.Printf("[警告] 无法写入主密钥备份 %s: %v\n", backupPath, err)
		}
	}
	if cfg.jwtSecret == "" {
		cfg.jwtSecret = randomB64(32)
		setDefaults = append(setDefaults, "MOMELFLOW_AUTH_JWT_SECRET="+cfg.jwtSecret)
	}
	if len(setDefaults) > 0 {
		f, err := os.OpenFile(envPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			return nil, fmt.Errorf("无法写入 %s: %w", envPath, err)
		}
		defer f.Close()
		_, _ = f.WriteString("\n# 由启动器自动生成，请勿随意删除（删除将导致已加密数据无法解密）\n")
		for _, l := range setDefaults {
			_, _ = f.WriteString(l + "\n")
		}
	}
	return cfg, nil
}

// secretBackupPath 返回按「数据库身份」命名的主密钥备份路径。
// 同一数据库的不同解压目录共用一把密钥；换数据库则天然隔离，避免误用旧密钥。
func secretBackupPath(cfg *config) string {
	identity := fmt.Sprintf("%s@127.0.0.1:%s/%s", cfg.dbUser, cfg.dbPort, cfg.dbName)
	sum := sha256.Sum256([]byte(identity))
	base, err := os.UserConfigDir()
	if err != nil || base == "" {
		base = os.TempDir()
	}
	return filepath.Join(base, "ModelFlow", fmt.Sprintf("master-%x.key", sum[:6]))
}

func writeKeyBackup(path, key string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(strings.TrimSpace(key)+"\n"), 0o600)
}

func dbEnv(cfg *config) []string {
	return []string{
		"MOMELFLOW_DATABASE_HOST=localhost",
		"MOMELFLOW_DATABASE_PORT=" + cfg.dbPort,
		"MOMELFLOW_DATABASE_USER=" + cfg.dbUser,
		"MOMELFLOW_DATABASE_PASSWORD=" + cfg.dbPass,
		"MOMELFLOW_DATABASE_NAME=" + cfg.dbName,
		"MOMELFLOW_DATABASE_SSL_MODE=disable",
	}
}

func apiEnv(cfg *config) []string {
	return append(dbEnv(cfg),
		"MOMELFLOW_SERVER_ADDR="+cfg.serverAddr,
		"MOMELFLOW_CRYPTO_MASTER_KEY="+cfg.masterKey,
		"MOMELFLOW_AUTH_JWT_SECRET="+cfg.jwtSecret,
		"MOMELFLOW_DATABASE_AUTO_MIGRATE=false",
		"MOMELFLOW_LOG_LEVEL=info",
		// 一键包是本机开发/评估用途，保留 seed 的开发 API Key 可用（F0-3）。
		"MOMELFLOW_SECURITY_DEV_MODE=true",
	)
}

// --- 小工具 ---

func exeDir() string {
	exe, err := os.Executable()
	if err != nil {
		wd, _ := os.Getwd()
		return wd
	}
	return filepath.Dir(exe)
}

func runCmd(dir, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	if dir != "" {
		cmd.Dir = dir
	}
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// runCmdEnv 附加/覆盖环境变量执行命令。
func runCmdEnv(dir string, env []string, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// openBrowser 尽力打开默认浏览器；失败仅打印地址。
func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	if err := cmd.Start(); err != nil {
		fmt.Println("请手动在浏览器打开: " + url)
	}
}

func healthOK(base string) bool {
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get(base + "/health")
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	return resp.StatusCode == 200 && strings.Contains(string(body), "ok")
}

func addrPort(addr string) string {
	if i := strings.LastIndex(addr, ":"); i >= 0 {
		return ":" + addr[i+1:]
	}
	return ":8080"
}

func randomB64(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.StdEncoding.EncodeToString(b)
}

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

// pause 保留给失败分支：等回车后退出（此时通常没有子进程需要清理）。
func pause() {
	fmt.Println()
	fmt.Print("按回车键退出启动器 ...")
	_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
}

// waitForExit 等待回车或 Ctrl+C；任一触发即返回，由 main 统一 stopManaged。
func waitForExit() {
	fmt.Println()
	fmt.Print("按回车键或 Ctrl+C 退出启动器（将一并停止 API 与 Worker）...")
	done := make(chan struct{}, 1)
	go func() {
		_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
		done <- struct{}{}
	}()
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sig)
	select {
	case <-done:
	case <-sig:
		fmt.Println()
	}
}
