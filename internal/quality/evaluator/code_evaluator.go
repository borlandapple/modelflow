// Package evaluator 实现质量引擎的语义与代码检查（TASK-P08-003/004）。
package evaluator

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Result 是代码输出编译级检查的结果（V1.0 只编译不运行，沙箱关闭）。
type Result struct {
	Language string
	Passed   bool
	Skipped  bool
	Detail   string
}

// checkTimeout 是单次编译检查上限；超时记 skipped（不判失败）。
const checkTimeout = 10 * time.Second

var (
	pythonRe    = regexp.MustCompile(`(?m)^\s*(?:def |import |from |class |print\(|async def )`)
	goPackageRe = regexp.MustCompile(`(?m)^package\s+\w+`)
)

// availableTools 探测一次各语言工具链（进程生命周期内缓存）。
var availableTools = map[string]string{}
var toolsOnce sync.Once

func detectTools() {
	toolsOnce.Do(func() {
		for _, c := range [][]string{
			{"go", "go"},
			{"python", "python"}, {"python", "python3"}, {"python", "py"},
			{"typescript", "tsc"}, {"javascript", "tsc"},
		} {
			if _, ok := availableTools[c[0]]; ok {
				continue
			}
			if _, err := exec.LookPath(c[1]); err == nil {
				availableTools[c[0]] = c[1]
			}
		}
	})
}

// InferLanguage 从代码内容粗略推断语言（围栏语言标记优先由调用方处理）。
func InferLanguage(code string) string {
	l := strings.ToLower(code)
	switch {
	case goPackageRe.MatchString(code):
		return "go"
	case pythonRe.MatchString(code) && !strings.Contains(l, "func("):
		return "python"
	case strings.Contains(l, "typescript") || strings.Contains(code, ": string") || strings.Contains(code, "interface "):
		return "typescript"
	default:
		return ""
	}
}

// CheckCode 对指定语言做编译/语法检查。工具链缺失、语言未知 → Skipped。
func CheckCode(ctx context.Context, language, code string) Result {
	language = normalizeLang(language)
	res := Result{Language: language}
	if language == "" || strings.TrimSpace(code) == "" {
		res.Skipped = true
		res.Detail = "no checkable language identified"
		return res
	}
	detectTools()

	cctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()

	switch language {
	case "go":
		return checkGo(cctx, code, res)
	case "python":
		return checkPython(cctx, code, res)
	case "typescript", "javascript":
		return checkTypeScript(cctx, code, res)
	default:
		res.Skipped = true
		res.Detail = "language not supported by compile check: " + language
		return res
	}
}

func normalizeLang(lang string) string {
	switch strings.ToLower(strings.TrimSpace(lang)) {
	case "golang":
		return "go"
	case "py":
		return "python"
	case "ts", "typescript":
		return "typescript"
	case "js", "jsx", "javascript":
		return "javascript"
	case "tsx":
		return "typescript"
	default:
		return strings.ToLower(strings.TrimSpace(lang))
	}
}

func checkGo(ctx context.Context, code string, res Result) Result {
	if !goPackageRe.MatchString(code) {
		res.Skipped = true
		res.Detail = "go snippet without package clause; compile check skipped"
		return res
	}
	tool, ok := availableTools["go"]
	if !ok {
		res.Skipped = true
		res.Detail = "go toolchain not found"
		return res
	}
	dir, err := os.MkdirTemp("", "quality-go-*")
	if err != nil {
		res.Skipped = true
		res.Detail = "temp dir: " + err.Error()
		return res
	}
	defer os.RemoveAll(dir)

	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module qualitycheck\n\ngo 1.22\n"), 0o600); err != nil {
		res.Skipped = true
		res.Detail = err.Error()
		return res
	}
	if err := os.WriteFile(filepath.Join(dir, "code.go"), []byte(code), 0o600); err != nil {
		res.Skipped = true
		res.Detail = err.Error()
		return res
	}
	// go vet + go build（README TASK-P08-004）。不覆盖 GOCACHE：借用户级缓存避免冷编译。
	env := append(os.Environ(), "GOFLAGS=-mod=mod", "GOPROXY=off")
	for _, args := range [][]string{{"vet", "."}, {"build", "."}} {
		cmd := exec.CommandContext(ctx, tool, args...)
		cmd.Dir = dir
		cmd.Env = env
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			if ctx.Err() == context.DeadlineExceeded {
				res.Skipped = true
				res.Detail = "go check timed out"
				return res
			}
			res.Passed = false
			res.Detail = firstLines("go "+args[0]+": "+stderr.String(), 5)
			return res
		}
	}
	res.Passed = true
	return res
}

func checkPython(ctx context.Context, code string, res Result) Result {
	tool, ok := availableTools["python"]
	if !ok {
		res.Skipped = true
		res.Detail = "python not found"
		return res
	}
	cmd := exec.CommandContext(ctx, tool, "-c", "import ast,sys; ast.parse(sys.stdin.read())")
	cmd.Stdin = strings.NewReader(code)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			res.Skipped = true
			res.Detail = "python check timed out"
			return res
		}
		res.Passed = false
		res.Detail = firstLines(stderr.String(), 5)
		return res
	}
	res.Passed = true
	return res
}

func checkTypeScript(ctx context.Context, code string, res Result) Result {
	tool, ok := availableTools["typescript"]
	if !ok {
		res.Skipped = true
		res.Detail = "tsc not found"
		return res
	}
	dir, err := os.MkdirTemp("", "quality-ts-*")
	if err != nil {
		res.Skipped = true
		res.Detail = err.Error()
		return res
	}
	defer os.RemoveAll(dir)
	name := "snippet.ts"
	args := []string{"--noEmit", "--skipLibCheck"}
	if normalizeLang(res.Language) == "javascript" {
		name = "snippet.js"
		// tsc 默认拒绝 .js 输入（TS6504），JS 片段需显式 allowJs + checkJs 才真正做语法/类型检查。
		args = append(args, "--allowJs", "--checkJs")
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(code), 0o600); err != nil {
		res.Skipped = true
		res.Detail = err.Error()
		return res
	}
	args = append(args, filepath.Join(dir, name))
	cmd := exec.CommandContext(ctx, tool, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			res.Skipped = true
			res.Detail = "tsc timed out"
			return res
		}
		res.Passed = false
		res.Detail = firstLines("tsc: "+stderr.String(), 5)
		return res
	}
	res.Passed = true
	return res
}

func firstLines(s string, n int) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return s
	}
	lines := strings.Split(s, "\n")
	if len(lines) > n {
		lines = append(lines[:n], fmt.Sprintf("... (%d more lines)", len(lines)-n))
	}
	return strings.Join(lines, "\n")
}
