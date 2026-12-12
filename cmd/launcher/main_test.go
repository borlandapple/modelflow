package main

import (
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func writeTestEnv(t *testing.T, dir string, extra string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	body := "MOMELFLOW_DATABASE_USER=modelflow\nMOMELFLOW_DATABASE_NAME=modelflow\nMOMELFLOW_DATABASE_PORT=5432\n" + extra
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestBinNameFor(t *testing.T) {
	tests := []struct {
		goos string
		want string
	}{
		{"windows", "modelflow-api.exe"},
		{"darwin", "modelflow-api"},
		{"linux", "modelflow-api"},
	}
	for _, tt := range tests {
		t.Run(tt.goos, func(t *testing.T) {
			if got := binNameFor("modelflow-api", tt.goos); got != tt.want {
				t.Fatalf("binNameFor(modelflow-api, %s) = %q, want %q", tt.goos, got, tt.want)
			}
		})
	}
}

func TestInAppBundle(t *testing.T) {
	tests := []struct {
		dir  string
		want bool
	}{
		{"/Applications/ModelFlow.app/Contents/MacOS", true},
		{`C:\ModelFlow\win-launcher`, false},
		{"/opt/modelflow", false},
	}
	for _, tt := range tests {
		if got := inAppBundle(tt.dir); got != tt.want {
			t.Fatalf("inAppBundle(%q) = %v, want %v", tt.dir, got, tt.want)
		}
	}
}

func TestStateDirOverride(t *testing.T) {
	t.Setenv("MOMELFLOW_STATE_DIR", "/custom/state")
	if got := stateDir("/some/bin"); got != "/custom/state" {
		t.Fatalf("stateDir = %q, want /custom/state", got)
	}
	t.Setenv("MOMELFLOW_STATE_DIR", "  ")
	if got := stateDir("/some/bin"); got != "/some/bin" {
		t.Fatalf("stateDir with blank override = %q, want /some/bin", got)
	}
}

func TestHasArg(t *testing.T) {
	args := []string{"-app", "-no-open"}
	for _, want := range []string{"-app", "-no-open"} {
		if !hasArg(args, want) {
			t.Fatalf("hasArg(%q) = false, want true", want)
		}
	}
	if hasArg(args, "-missing") {
		t.Fatal("hasArg(-missing) = true, want false")
	}
	if hasArg(nil, "-app") {
		t.Fatal("hasArg(nil, -app) = true, want false")
	}
}

func TestLoadOrInitConfigRestoresMasterKeyAfterReextract(t *testing.T) {
	root := t.TempDir()
	// 隔离用户配置目录，避免影响本机真实备份
	t.Setenv("APPDATA", filepath.Join(root, "appdata"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))

	dir1 := filepath.Join(root, "package-1")
	writeTestEnv(t, dir1, "")
	cfg1, err := loadOrInitConfig(dir1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := base64.StdEncoding.DecodeString(cfg1.masterKey); err != nil {
		t.Fatalf("generated master key is not base64: %v", err)
	}

	// 模拟重新解压启动包：.env 被删掉，但数据库没变
	dir2 := filepath.Join(root, "package-2")
	writeTestEnv(t, dir2, "")
	cfg2, err := loadOrInitConfig(dir2)
	if err != nil {
		t.Fatal(err)
	}
	if cfg2.masterKey != cfg1.masterKey {
		t.Fatalf("master key not restored after re-extract: got ...%s, want ...%s",
			cfg2.masterKey[len(cfg2.masterKey)-5:], cfg1.masterKey[len(cfg1.masterKey)-5:])
	}
	b, err := os.ReadFile(filepath.Join(dir2, ".env"))
	if err != nil || !strings.Contains(string(b), cfg1.masterKey) {
		t.Fatalf("restored key not written back to .env: %q, %v", string(b), err)
	}
}

func TestLoadOrInitConfigRejectsTruncatedMasterKey(t *testing.T) {
	root := t.TempDir()
	t.Setenv("APPDATA", filepath.Join(root, "appdata"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	dir := filepath.Join(root, "package")
	writeTestEnv(t, dir, "MOMELFLOW_CRYPTO_MASTER_KEY=AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA\n") // 少一个 =
	if _, err := loadOrInitConfig(dir); err == nil || !strings.Contains(err.Error(), "43") {
		t.Fatalf("expected truncation error, got %v", err)
	}
}

func TestTrackAndStopManaged(t *testing.T) {
	managedMu.Lock()
	managed = nil
	managedMu.Unlock()

	// 用当前平台可用的长驻命令作为子进程，验证 track/stop 生命周期。
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("ping", "-n", "60", "127.0.0.1")
	} else {
		cmd = exec.Command("sleep", "60")
	}
	if err := cmd.Start(); err != nil {
		t.Skipf("no suitable long-running command: %v", err)
	}
	track(cmd)

	managedMu.Lock()
	n := len(managed)
	managedMu.Unlock()
	if n != 1 {
		t.Fatalf("tracked %d processes, want 1", n)
	}

	stopManaged()
	managedMu.Lock()
	after := len(managed)
	managedMu.Unlock()
	if after != 0 {
		t.Fatalf("managed not cleared: %d", after)
	}
	// 再次调用应幂等
	stopManaged()
}
