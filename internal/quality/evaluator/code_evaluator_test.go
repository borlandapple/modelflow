package evaluator

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

// P1-8：Python/TS/JS 编译检查 golden test + 工具链缺失 skipped 路径覆盖。
//
// 现有 TASK-P08-010 只有 Go 的 3 例间接测试（quality_service_test.go），
// 且开发机缺 python/tsc 工具链。本测试：
//  1) 用 testdata 下的合法/非法样例做 golden 断言（工具可用时严格判定）；
//  2) 显式清空 PATH + 重置探测缓存，覆盖"工具链缺失 → skipped 不失败"路径，
//     该路径不依赖任何本机工具，CI 上必然执行。

// resetToolDetection 重置 sync.Once 与工具表，让下次 CheckCode 重新探测 PATH。
// 仅测试使用；生产路径仍是一次性探测。
func resetToolDetection() {
	toolsOnce = sync.Once{}
	availableTools = map[string]string{}
}

// goldenCase 描述一个 fixture 与其期望。
type goldenCase struct {
	file     string
	language string
	wantPass bool
}

func readFixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return string(b)
}

// prepareToolchain 尝试把可用的工具链放进 PATH，并重置探测。
// 返回某语言是否具备可用工具。
func prepareToolchain(t *testing.T) map[string]bool {
	t.Helper()
	have := map[string]bool{}

	// 保留系统 PATH，附加项目内 tsc（web/node_modules/.bin），避免依赖全局安装。
	origPath := os.Getenv("PATH")
	tscDir, err := filepath.Abs(filepath.Join("..", "..", "..", "web", "node_modules", ".bin"))
	if err == nil {
		if _, statErr := os.Stat(filepath.Join(tscDir, "tsc")); statErr == nil {
			sep := string(os.PathListSeparator)
			t.Setenv("PATH", tscDir+sep+origPath)
		}
	}
	resetToolDetection()
	detectTools()

	have["go"] = availableTools["go"] != ""
	have["python"] = availableTools["python"] != ""
	have["typescript"] = availableTools["typescript"] != ""
	have["javascript"] = availableTools["javascript"] != ""
	return have
}

func TestCodeCompileGolden(t *testing.T) {
	have := prepareToolchain(t)
	t.Logf("detected toolchains: %+v (GOOS=%s)", have, runtime.GOOS)

	cases := []goldenCase{
		{"python_valid.py", "python", true},
		{"python_valid_async.py", "python", true},
		{"python_invalid.py", "python", false},
		{"typescript_valid.ts", "typescript", true},
		{"typescript_invalid.ts", "typescript", false},
		{"javascript_valid.js", "javascript", true},
		{"javascript_invalid.js", "javascript", false},
	}

	for _, tc := range cases {
		t.Run(tc.file, func(t *testing.T) {
			code := readFixture(t, tc.file)
			res := CheckCode(context.Background(), tc.language, code)

			if res.Language != normalizeLang(tc.language) {
				t.Errorf("language = %s, want %s", res.Language, normalizeLang(tc.language))
			}
			// 工具链缺失时 skipped 是合法结果，不能判为失败。
			if res.Skipped {
				t.Skipf("toolchain unavailable for %s: %s", tc.language, res.Detail)
			}
			if res.Passed != tc.wantPass {
				t.Errorf("CheckCode(%s) Passed=%v, want %v; detail=%s", tc.file, res.Passed, tc.wantPass, res.Detail)
			}
			if !tc.wantPass && strings.TrimSpace(res.Detail) == "" {
				t.Errorf("failed compile must include diagnostic detail")
			}
		})
	}
}

// TestCodeCompileToolchainMissing 覆盖工具链缺失路径：清空 PATH 后所有语言应 skipped 且不失败。
func TestCodeCompileToolchainMissing(t *testing.T) {
	// 用隔离的空目录作为 PATH，保证 LookPath 找不到任何工具。
	t.Setenv("PATH", t.TempDir())
	resetToolDetection()
	detectTools()

	for _, lang := range []string{"go", "python", "typescript", "javascript"} {
		t.Run(lang+"_missing", func(t *testing.T) {
			code := "package main\nfunc main() {}"
			if lang == "python" {
				code = "def f():\n    return 1"
			}
			res := CheckCode(context.Background(), lang, code)
			if !res.Skipped {
				t.Fatalf("expected skipped when toolchain missing, got %+v", res)
			}
			if res.Passed {
				t.Errorf("skipped result must not be marked passed")
			}
		})
	}
}

// M-6: limitedBuffer caps output memory; sanitizedEnv drops sensitive vars.
func TestLimitedBufferCapsOutput(t *testing.T) {
	l := &limitedBuffer{max: 8}
	n, _ := l.Write([]byte("12345678901234567890"))
	if n != 20 {
		t.Errorf("Write must report full consumption to avoid child blocking, got %d", n)
	}
	if got := l.String(); got != "12345678" {
		t.Errorf("buffer = %q, want first 8 bytes", got)
	}
	// 后续写入不应继续增长。
	_, _ = l.Write([]byte("more"))
	if len(l.buf) != 8 {
		t.Errorf("buffer grew beyond cap: %d", len(l.buf))
	}
}

func TestSanitizedEnvDropsSecrets(t *testing.T) {
	t.Setenv("MOMELFLOW_AUTH_JWT_SECRET", "super-secret-value")
	t.Setenv("MOMELFLOW_CRYPTO_MASTER_KEY", "another-secret")
	t.Setenv("PATH", "/usr/bin:/bin")

	env := sanitizedEnv("GOPROXY=off", "GOMAXPROCS=1")
	joined := strings.Join(env, "\n")
	for _, leak := range []string{"super-secret-value", "another-secret", "MOMELFLOW_AUTH_JWT_SECRET", "MOMELFLOW_CRYPTO_MASTER_KEY"} {
		if strings.Contains(joined, leak) {
			t.Errorf("sanitizedEnv leaked %q: %v", leak, env)
		}
	}
	if !strings.Contains(joined, "PATH=/usr/bin:/bin") {
		t.Errorf("PATH missing from sanitized env: %v", env)
	}
	if !strings.Contains(joined, "GOPROXY=off") || !strings.Contains(joined, "GOMAXPROCS=1") {
		t.Errorf("required compile flags missing: %v", env)
	}
}

func TestInferLanguageAndNormalize(t *testing.T) {
	cases := []struct {
		code string
		want string
	}{
		{"package main\nfunc main() {}", "go"},
		{"def foo():\n    pass", "python"},
		{"import os\nprint(os.name)", "python"},
		{"interface User { name: string }", "typescript"},
		{"just plain text", ""},
	}
	for _, tc := range cases {
		if got := InferLanguage(tc.code); got != tc.want {
			t.Errorf("InferLanguage(%q) = %s, want %s", tc.code, got, tc.want)
		}
	}

	for in, want := range map[string]string{
		"golang": "go", "py": "python", "ts": "typescript", "tsx": "typescript",
		"js": "javascript", "JS": "javascript", "unknown": "unknown",
	} {
		if got := normalizeLang(in); got != want {
			t.Errorf("normalizeLang(%s) = %s, want %s", in, got, want)
		}
	}
}
