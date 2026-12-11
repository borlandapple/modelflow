package sandbox

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const testJobID = "11111111-2222-4333-8444-555555555555"

func hasPair(args []string, flag, value string) bool {
	for i, a := range args {
		if a == flag && i+1 < len(args) && args[i+1] == value {
			return true
		}
	}
	return false
}

func TestBuildRunArgsEnforcesDockerSandbox(t *testing.T) {
	cfg := DefaultConfig()
	for _, lang := range []string{LanguageGo, LanguagePython, LanguageJavaScript, LanguageTypeScript} {
		t.Run(lang, func(t *testing.T) {
			args, err := BuildRunArgs(Job{JobID: testJobID, Language: lang, Source: "x"}, cfg, t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			s := strings.Join(args, "\x00")
			for _, want := range []string{
				"--rm", "--network\x00none", "--read-only", "--user\x0065532:65532",
				"--cap-drop\x00ALL", "--security-opt\x00no-new-privileges:true",
				"--pids-limit\x0064", "--memory\x001024m", "--memory-swap\x001024m", "--cpus\x001",
				"--log-driver\x00none", "--restart\x00no",
			} {
				if !strings.Contains(s, want) {
					t.Errorf("missing %q in %v", want, args)
				}
			}
			if !hasPair(args, "--name", containerName(testJobID)) {
				t.Error("container name must be derived from job id")
			}
			if !strings.Contains(s, ":/sandbox/input:ro") {
				t.Error("source workspace must be mounted read-only")
			}
			if !hasPair(args, "--env", "HOME=/tmp") || !hasPair(args, "--env", "PATH=/usr/local/bin:/usr/local/go/bin:/usr/bin:/bin") {
				t.Error("container env must be an explicit whitelist")
			}
			if strings.Contains(s, "docker.sock") || strings.Contains(s, "--privileged") ||
				strings.Contains(s, "--network\x00host") {
				t.Error("sandbox must not expose docker socket or host namespaces")
			}
		})
	}
}

func TestBuildRunArgsRejectsUnsafeConfig(t *testing.T) {
	cfg := DefaultConfig()
	cfg.ImageGo = "modelflow-sandbox-go:latest"
	if _, err := BuildRunArgs(Job{JobID: testJobID, Language: LanguageGo}, cfg, t.TempDir()); err == nil {
		t.Error("latest image must be rejected")
	}
	cfg = DefaultConfig()
	cfg.ImageGo = "image; rm -rf /"
	if _, err := BuildRunArgs(Job{JobID: testJobID, Language: LanguageGo}, cfg, t.TempDir()); err == nil {
		t.Error("invalid image name must be rejected")
	}
	if _, err := BuildRunArgs(Job{JobID: "bad", Language: LanguageGo}, DefaultConfig(), t.TempDir()); err == nil {
		t.Error("invalid job id must be rejected")
	}
}

func TestDockerRunnerRejectsUnusableInputWithoutExecuting(t *testing.T) {
	cfg := DefaultConfig()
	runner := &DockerRunner{cfg: cfg, cleanup: func(string) {}}
	called := false
	runner.run = func(context.Context, string, []string, []string, io.Writer, io.Writer) (int, error) {
		called = true
		return 0, nil
	}
	for _, job := range []Job{
		{JobID: testJobID, Language: "brainfuck", Source: "+++"},
		{JobID: testJobID, Language: LanguagePython, Source: ""},
		{JobID: testJobID, Language: LanguagePython, Source: strings.Repeat("x", cfg.MaxSourceBytes+1)},
		{JobID: testJobID, Language: LanguagePython, Source: "a\x00b"},
	} {
		res, err := runner.Run(context.Background(), job)
		if err != nil {
			t.Fatal(err)
		}
		if res.Executed {
			t.Errorf("job must not execute: %+v", res)
		}
	}
	if called {
		t.Error("runner must not be called for rejected input")
	}
}

func TestDockerRunnerOutcomes(t *testing.T) {
	cases := []struct {
		name     string
		exitCode int
		runErr   error
		wantExec bool
		wantPass bool
		wantTime bool
	}{
		{name: "pass", exitCode: 0, wantExec: true, wantPass: true},
		{name: "malicious exit", exitCode: 3, runErr: errors.New("exit status 3"), wantExec: true},
		{name: "timeout", exitCode: -1, runErr: context.DeadlineExceeded, wantExec: true, wantTime: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := DefaultConfig()
			cfg.Timeout = 50 * time.Millisecond
			cleaned := false
			runner := &DockerRunner{cfg: cfg, cleanup: func(string) { cleaned = true }}
			runner.run = func(_ context.Context, _ string, args, _ []string, stdout, _ io.Writer) (int, error) {
				if !hasPair(args, "--network", "none") {
					t.Error("sandbox run missing --network none")
				}
				_, _ = io.WriteString(stdout, "sandbox output")
				return tc.exitCode, tc.runErr
			}
			res, err := runner.Run(context.Background(), Job{
				JobID: testJobID, Language: LanguagePython, Source: "print(1)",
			})
			if err != nil && !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("unexpected error: %v", err)
			}
			if res.Executed != tc.wantExec || res.Passed != tc.wantPass || res.TimedOut != tc.wantTime {
				t.Errorf("result = %+v", res)
			}
			if !cleaned {
				t.Error("container cleanup must always run")
			}
		})
	}
}

func TestCappedBufferStopsHugeOutput(t *testing.T) {
	b := &cappedBuffer{limit: 12}
	n, _ := b.Write([]byte("0123456789abcdef"))
	if n != 16 || b.String() != "0123456789ab" || !b.truncated {
		t.Errorf("capped buffer = %q, n=%d, truncated=%v", b.String(), n, b.truncated)
	}
}

func TestWriteSourcesWrapsGoSnippet(t *testing.T) {
	dir := t.TempDir()
	if err := writeSources(dir, LanguageGo, "func Add(a, b int) int { return a + b }"); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "main.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(b), "package main\n") || !strings.Contains(string(b), "func Add") {
		t.Errorf("wrapped source = %q", b)
	}
}
