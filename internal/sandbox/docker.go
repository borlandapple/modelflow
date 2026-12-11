package sandbox

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// DockerRunner 用一次性容器执行不可信代码。
// run/cleanup 可在单测中替换；生产路径只使用 exec.Command，绝不拼接 shell。
type DockerRunner struct {
	cfg     Config
	run     func(ctx context.Context, binary string, args, env []string, stdout, stderr io.Writer) (int, error)
	cleanup func(container string)
}

func NewDockerRunner(cfg Config) *DockerRunner {
	if cfg.DockerBinary == "" {
		cfg.DockerBinary = "docker"
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 60 * time.Second
	}
	if cfg.MaxOutputBytes <= 0 {
		cfg.MaxOutputBytes = 32 << 10
	}
	if cfg.MaxSourceBytes <= 0 {
		cfg.MaxSourceBytes = 128 << 10
	}
	return &DockerRunner{cfg: cfg, run: execRun, cleanup: execCleanup}
}

var (
	jobIDRe  = regexp.MustCompile(`^[0-9a-fA-F][0-9a-fA-F-]{34}[0-9a-fA-F]$`)
	imageRe  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/-]*:[A-Za-z0-9._-]+$`)
	envKeyRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
)

// Run 执行一次作业。基础设施不可用返回 error；执行结果（通过/失败/超时）返回 Result。
func (r *DockerRunner) Run(ctx context.Context, job Job) (Result, error) {
	started := time.Now()
	lang := normalizeLanguage(job.Language)
	if _, ok := languageSpec(lang, r.cfg); !ok {
		return Result{Detail: "unsupported sandbox language: " + job.Language}, nil
	}
	if !jobIDRe.MatchString(job.JobID) {
		return Result{Detail: "invalid sandbox job id"}, nil
	}
	if len(job.Source) == 0 {
		return Result{Detail: "empty source"}, nil
	}
	if len(job.Source) > r.cfg.MaxSourceBytes {
		return Result{Detail: fmt.Sprintf("source exceeds %d bytes", r.cfg.MaxSourceBytes)}, nil
	}
	if strings.ContainsRune(job.Source, 0) {
		return Result{Detail: "source contains NUL byte"}, nil
	}

	dir, err := os.MkdirTemp("", "mf-sandbox-*")
	if err != nil {
		return Result{}, fmt.Errorf("create sandbox workspace: %w", err)
	}
	defer os.RemoveAll(dir)

	if err := writeSources(dir, lang, job.Source); err != nil {
		return Result{}, fmt.Errorf("write sandbox sources: %w", err)
	}
	args, err := BuildRunArgs(job, r.cfg, dir)
	if err != nil {
		return Result{}, err
	}
	container := containerName(job.JobID)
	defer func() {
		// --rm 覆盖正常退出；超时/崩溃时 docker CLI 被杀，容器可能残留，必须强制清理。
		if r.cleanup != nil {
			r.cleanup(container)
		}
	}()

	timeout := r.cfg.Timeout
	if job.Timeout > 0 && job.Timeout < timeout {
		timeout = job.Timeout
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	out := &cappedBuffer{limit: r.cfg.MaxOutputBytes}
	exitCode, runErr := r.run(runCtx, r.cfg.DockerBinary, args, dockerCLIEnv(), out, out)
	res := Result{
		Executed:   true,
		ExitCode:   exitCode,
		Detail:     clampOutput(out.String()),
		Truncated:  out.truncated || int64(len(out.String())) > int64(8000),
		DurationMs: time.Since(started).Milliseconds(),
	}
	if deadlineExceeded(runCtx, runErr) {
		res.TimedOut = true
		res.ExitCode = -1
		res.Detail = "sandbox timeout after " + timeout.String() + "\n" + clampOutput(out.String())
		return res, nil
	}
	if ctx.Err() != nil {
		res.TimedOut = true
		res.ExitCode = -1
		res.Detail = "sandbox cancelled: " + ctx.Err().Error()
		return res, nil
	}
	if runErr != nil && exitCode < 0 {
		return Result{Detail: "sandbox runner unavailable: " + runErr.Error()}, runErr
	}
	res.Passed = runErr == nil && exitCode == 0
	if !res.Passed && res.Detail == "" {
		res.Detail = fmt.Sprintf("sandbox exited with code %d", exitCode)
	}
	return res, nil
}

// BuildRunArgs 生成 docker run 参数，供单测逐项核对安全约束。
// 参数始终分开传递，语言/代码/镜像不能注入 shell 命令。
func BuildRunArgs(job Job, cfg Config, hostDir string) ([]string, error) {
	lang := normalizeLanguage(job.Language)
	spec, ok := languageSpec(lang, cfg)
	if !ok {
		return nil, fmt.Errorf("unsupported sandbox language: %s", job.Language)
	}
	if !jobIDRe.MatchString(job.JobID) {
		return nil, fmt.Errorf("invalid sandbox job id")
	}
	if !imageRe.MatchString(spec.image) || strings.HasSuffix(spec.image, ":latest") {
		return nil, fmt.Errorf("sandbox image must be pinned with a non-latest tag: %s", spec.image)
	}
	abs, err := filepath.Abs(hostDir)
	if err != nil {
		return nil, fmt.Errorf("resolve sandbox workspace: %w", err)
	}
	memory := cfg.MemoryMB
	if memory <= 0 {
		memory = 1024
	}
	cpus := cfg.CPUs
	if cpus <= 0 {
		cpus = 1
	}
	pids := cfg.PIDs
	if pids <= 0 {
		pids = 64
	}
	args := []string{
		"run", "--rm",
		"--name", containerName(job.JobID),
		"--network", "none",
		"--read-only",
		"--user", "65532:65532",
		"--cap-drop", "ALL",
		"--security-opt", "no-new-privileges:true",
		"--pids-limit", fmt.Sprintf("%d", pids),
		"--memory", fmt.Sprintf("%dm", memory),
		"--memory-swap", fmt.Sprintf("%dm", memory),
		"--cpus", fmt.Sprintf("%g", cpus),
		// Go 测试二进制由编译器写入 /tmp 后需执行，因此显式加 exec（Docker tmpfs 默认 noexec）；
		// 容器仍受 --network none / --read-only / 非 root / 资源限制约束。
		"--tmpfs", "/tmp:rw,nosuid,nodev,exec,size=512m",
		"--tmpfs", "/workspace:rw,nosuid,nodev,size=128m",
		"--ulimit", "nofile=256:256",
		"--ulimit", "nproc=64:64",
		"--ulimit", "core=0",
		"--log-driver", "none",
		"--restart", "no",
		"--workdir", "/sandbox/input",
	}
	for _, e := range containerEnv(lang) {
		args = append(args, "--env", e)
	}
	args = append(args, "-v", filepath.ToSlash(abs)+":/sandbox/input:ro", spec.image)
	args = append(args, spec.command...)
	return args, nil
}

type langSpec struct {
	image   string
	command []string
}

func languageSpec(lang string, cfg Config) (langSpec, bool) {
	switch lang {
	case LanguageGo:
		return langSpec{image: cfg.ImageGo, command: []string{"go", "test", "-p=1", "-vet=off", "./..."}}, true
	case LanguagePython:
		return langSpec{image: cfg.ImagePython, command: []string{"python", "-B", "/sandbox/input/main.py"}}, true
	case LanguageJavaScript:
		return langSpec{image: cfg.ImageNode, command: []string{"node", "--check", "/sandbox/input/main.js"}}, true
	case LanguageTypeScript:
		return langSpec{image: cfg.ImageNode, command: []string{"tsc", "--noEmit", "--skipLibCheck", "/sandbox/input/main.ts"}}, true
	default:
		return langSpec{}, false
	}
}

// containerEnv 只给容器白名单变量；禁止继承宿主机密钥/代理认证/DB 密码。
func containerEnv(lang string) []string {
	env := []string{"HOME=/tmp", "PATH=/usr/local/bin:/usr/local/go/bin:/usr/bin:/bin"}
	if lang == LanguageGo {
		env = append(env,
			"GOCACHE=/tmp/gocache", "GOMODCACHE=/tmp/gomodcache",
			"GOTOOLCHAIN=local", "GOPROXY=off", "GOFLAGS=-mod=mod", "GOMAXPROCS=1")
	}
	if lang == LanguagePython {
		env = append(env, "PYTHONDONTWRITEBYTECODE=1", "PYTHONNOUSERSITE=1")
	}
	return env
}

// dockerCLIEnv 只保留 Docker CLI 连接 daemon 所需的宿主机变量。
func dockerCLIEnv() []string {
	allowed := map[string]bool{
		"PATH": true, "SYSTEMROOT": true, "TEMP": true, "TMP": true,
		"DOCKER_HOST": true, "DOCKER_CONTEXT": true, "DOCKER_TLS_VERIFY": true,
		"DOCKER_CERT_PATH": true, "DOCKER_API_VERSION": true,
	}
	env := make([]string, 0, len(allowed))
	for _, kv := range os.Environ() {
		parts := strings.SplitN(kv, "=", 2)
		if len(parts) == 2 && envKeyRe.MatchString(parts[0]) && allowed[parts[0]] {
			env = append(env, kv)
		}
	}
	return env
}

func writeSources(dir, lang, source string) error {
	var files map[string]string
	switch lang {
	case LanguageGo:
		// 模型常返回不带 package 的片段；沙箱补一个最小 package 声明显式执行。
		src := source
		if !regexp.MustCompile(`(?m)^\s*package\s+\w+`).MatchString(src) {
			src = "package main\n\n" + src
		}
		name := "main.go"
		if strings.Contains(src, "func Test") {
			name = "main_test.go"
		}
		files = map[string]string{
			"go.mod": "module sandbox\n\ngo 1.22\n",
			name:     src,
		}
	case LanguagePython:
		files = map[string]string{"main.py": source}
	case LanguageJavaScript:
		files = map[string]string{"main.js": source}
	case LanguageTypeScript:
		files = map[string]string{"main.ts": source}
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			return err
		}
	}
	return nil
}

func normalizeLanguage(lang string) string {
	switch strings.ToLower(strings.TrimSpace(lang)) {
	case "golang":
		return LanguageGo
	case "py":
		return LanguagePython
	case "js", "jsx":
		return LanguageJavaScript
	case "ts", "tsx":
		return LanguageTypeScript
	default:
		return strings.ToLower(strings.TrimSpace(lang))
	}
}

func containerName(jobID string) string {
	return "mf-sandbox-" + strings.ReplaceAll(jobID, "-", "")
}

func deadlineExceeded(ctx context.Context, err error) bool {
	return errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded)
}

func execRun(ctx context.Context, binary string, args, env []string, stdout, stderr io.Writer) (int, error) {
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Env = env
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	err := cmd.Run()
	if err == nil {
		return 0, nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode(), err
	}
	return -1, err
}

func execCleanup(container string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "docker", "rm", "-f", container)
	if out, err := cmd.CombinedOutput(); err != nil && !strings.Contains(string(out), "No such container") {
		slog.Warn("sandbox container cleanup failed", "container", container, "error", err)
	}
}

// cappedBuffer 限制输出总量，避免恶意代码用海量输出打爆 Worker 内存。
type cappedBuffer struct {
	mu        sync.Mutex
	buf       bytes.Buffer
	limit     int64
	written   int64
	truncated bool
}

func (b *cappedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	remaining := b.limit - b.written
	if remaining <= 0 {
		b.truncated = true
		return len(p), nil
	}
	originalLen := len(p)
	if int64(len(p)) > remaining {
		p = p[:remaining]
		b.truncated = true
	}
	n, _ := b.buf.Write(p)
	b.written += int64(n)
	return originalLen, nil
}

func (b *cappedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

const maxDetailRunes = 8000

func clampOutput(s string) string {
	r := []rune(s)
	if len(r) <= maxDetailRunes {
		return strings.TrimSpace(s)
	}
	return strings.TrimSpace(string(r[:maxDetailRunes])) + "\n... [output truncated by sandbox]"
}
