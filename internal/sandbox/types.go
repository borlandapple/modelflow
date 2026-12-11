// Package sandbox 实现不可信代码的一次性 Docker 执行环境（P1-2）。
//
// 安全边界：
//   - 执行只发生在独立的 Sandbox Worker（cmd/worker）中，API 服务不接触 Docker；
//   - 容器无网络、只读根文件系统、非 root、丢弃全部 capabilities、禁止提权；
//   - 环境白名单传递，不继承宿主机密钥；不挂载 Docker Socket；
//   - 代码经 P0-1 Outbox 异步入队，质量评估主链路只记录"已排队"，绝不声称执行通过。
package sandbox

import (
	"context"
	"time"
)

// 支持的显式语言（与 metadata.modelflow_quality.code_language 对齐）。
const (
	LanguageGo         = "go"
	LanguagePython     = "python"
	LanguageJavaScript = "javascript"
	LanguageTypeScript = "typescript"
)

// Job 是一条待执行的代码作业。Source 为完全不可信输入，禁止写入日志。
type Job struct {
	JobID        string
	TenantID     string
	RequestID    string
	CallRecordID string
	Language     string
	Source       string
	Timeout      time.Duration
}

// Result 是一次沙箱执行的可观测结果。
type Result struct {
	Executed   bool // true = 容器确实启动过（可用于区分"未验证"与"验证失败"）
	Passed     bool // 仅 Executed=true 且退出码 0 时为 true
	ExitCode   int  // 容器退出码；超时为 -1
	TimedOut   bool
	Truncated  bool   // 输出达到上限被截断
	Detail     string // 受长度限制的标准输出+错误输出
	DurationMs int64
}

// Runner 是 Sandbox Worker 消费的窄端口。
// 基础设施不可用时返回 error；执行完毕（无论通过与否）返回 Result，error=nil。
type Runner interface {
	Run(ctx context.Context, job Job) (Result, error)
}

// Config 由 internal/config.SandboxConfig 装配；Worker 独占使用。
type Config struct {
	DockerBinary   string
	ImageGo        string
	ImagePython    string
	ImageNode      string
	Timeout        time.Duration
	MemoryMB       int
	CPUs           float64
	PIDs           int
	MaxOutputBytes int64
	MaxSourceBytes int
}

// DefaultConfig 给出保守默认值；生产应由配置覆盖镜像为固定 digest。
func DefaultConfig() Config {
	return Config{
		DockerBinary:   "docker",
		ImageGo:        "modelflow-sandbox-go:1.0",
		ImagePython:    "modelflow-sandbox-python:1.0",
		ImageNode:      "modelflow-sandbox-node:1.0",
		Timeout:        60 * time.Second,
		MemoryMB:       1024,
		CPUs:           1,
		PIDs:           64,
		MaxOutputBytes: 32 << 10,
		MaxSourceBytes: 128 << 10,
	}
}
