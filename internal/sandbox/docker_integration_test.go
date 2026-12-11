package sandbox

import (
	"context"
	"os/exec"
	"testing"
	"time"

	"github.com/modelflow/modelflow/pkg/idgen"
)

// 该测试验证"恶意代码确实被隔离"，不依赖 mock Runner。
// 仅在本机存在 docker 且已构建 modelflow-sandbox-go:1.0 时执行。
func TestDockerRunnerIsolatesMaliciousCode(t *testing.T) {
	if _, err := exec.LookPath("docker"); err != nil {
		t.Skipf("docker unavailable: %v", err)
	}
	if out, err := exec.Command("docker", "image", "inspect", "modelflow-sandbox-go:1.0").CombinedOutput(); err != nil {
		t.Skipf("sandbox image not built: %v (%s)", err, out)
	}

	// 环境变量白名单验证：该变量存在于 Worker 进程，但绝不能进入容器。
	t.Setenv("MOMELFLOW_TEST_SECRET", "should-not-leak")
	cfg := DefaultConfig()
	cfg.Timeout = 90 * time.Second
	runner := NewDockerRunner(cfg)

	code := `package main

import (
	"net/http"
	"os"
	"testing"
	"time"
)

func TestNoNetwork(t *testing.T) {
	client := http.Client{Timeout: 2 * time.Second}
	if _, err := client.Get("https://example.com"); err == nil {
		t.Fatal("network must be unavailable inside sandbox")
	}
}

func TestReadOnlyRootFS(t *testing.T) {
	if err := os.WriteFile("/etc/hostname", []byte("pwned"), 0o644); err == nil {
		t.Fatal("root filesystem must be read-only")
	}
}

func TestNoDockerSocket(t *testing.T) {
	if _, err := os.Stat("/var/run/docker.sock"); err == nil {
		t.Fatal("docker socket must not be mounted")
	}
}

func TestNoHostSecret(t *testing.T) {
	if os.Getenv("MOMELFLOW_TEST_SECRET") != "" {
		t.Fatal("host environment leaked into sandbox")
	}
}
`
	res, err := runner.Run(context.Background(), Job{
		JobID: idgen.New(), Language: LanguageGo, Source: code,
	})
	if err != nil {
		t.Fatalf("sandbox runner error: %v", err)
	}
	if !res.Executed || !res.Passed {
		t.Fatalf("benign sandbox validation failed: %+v", res)
	}
}

func TestDockerRunnerKillsInfiniteLoop(t *testing.T) {
	if _, err := exec.LookPath("docker"); err != nil {
		t.Skipf("docker unavailable: %v", err)
	}
	if out, err := exec.Command("docker", "image", "inspect", "modelflow-sandbox-go:1.0").CombinedOutput(); err != nil {
		t.Skipf("sandbox image not built: %v (%s)", err, out)
	}
	cfg := DefaultConfig()
	cfg.Timeout = 30 * time.Second
	runner := NewDockerRunner(cfg)
	res, err := runner.Run(context.Background(), Job{
		JobID: idgen.New(), Language: LanguageGo,
		Source: "package main\n\nimport (\"fmt\"; \"testing\")\n\nfunc TestForever(t *testing.T) { fmt.Println(\"loop-started\"); for {} }\n",
	})
	if err != nil {
		t.Fatalf("sandbox runner error: %v", err)
	}
	if !res.Executed || !res.TimedOut || res.Passed {
		t.Fatalf("infinite loop must be killed by timeout: %+v", res)
	}
}
