package algorithm

import (
	"strings"

	rtypes "github.com/modelflow/modelflow/internal/router/types"
)

// CodeTaskClass 是代码任务的复杂度分类，用来决定事前升云策略。
// 注意它只针对"代码任务"；非代码任务返回 none，不参与本判定。
type CodeTaskClass string

const (
	CodeTaskNone    CodeTaskClass = "none"    // 非代码任务
	CodeTaskSimple  CodeTaskClass = "simple"  // 简单代码：单函数/单文件/明确小任务，本地模型胜任
	CodeTaskComplex CodeTaskClass = "complex" // 复杂代码：系统级/并发/多模块/长代码审查，需更大模型
)

// CodeTaskVerdict 带可审计理由，便于在决策日志里说明"为何留本地/为何升云"。
type CodeTaskVerdict struct {
	Class   CodeTaskClass `json:"class"`
	Score   float64       `json:"score"`
	Reasons []string      `json:"reasons"`
}

// 系统级复杂信号：命中任一类即说明是工程/系统级任务，本地 9B 难以稳定胜任。
// 这些词来自真实压测中本地出错的类别（秒杀架构、并发审查）与常见系统设计场景。
var codeSystemSignals = []string{
	"架构", "系统设计", "高并发", "秒杀", "限流", "削峰", "熔断", "降级",
	"消息队列", "分布式", "微服务", "缓存一致性", "竞态", "并发安全", "死锁",
	"线程安全", "race condition", "data race", "concurren", "distributed",
	"microservice", "rate limit", "high availability", "load balanc", "scalab",
	"throughput", "qps", "吞吐量", "性能瓶颈", "profiling", "benchmark",
}

// 工程级/多模块信号：跨文件、跨模块、代码审查，超出单函数范围。
var codeProjectSignals = []string{
	"重构", "代码库", "整个项目", "代码审查", "审查以下", "代码评审",
	"多个文件", "多模块", "跨服务", "系统集成", "codebase", "refactor",
}

// 分析推理信号：对代码做分析/比较/评估，而非简单编写，本地 9B 易答不准。
var codeAnalysisSignals = []string{
	"分析代码", "比较实现", "代码比较", "评估", "最优",
	"analyze", "compare implementation", "review and compare", "trade-off",
	"权衡", "为什么", "why",
}

// 简单代码信号：单函数、明确的小算法/转换任务，本地模型实测可正确完成。
var codeSimpleSignals = []string{
	"写一个函数", "写个函数", "编写一个函数", "实现一个函数", "实现函数",
	"编写函数", "函数", "function", "method",
	"write a function", "implement a function", "斐波那契", "fibonacci",
	"阶乘", "排序", "格式化", "转换", "解析", "小工具", "脚本",
	"sort a list", "calculate", "convert", "parse",
}

// matchedSignals 返回命中的信号词（每类只计一次），用于可审计理由。
func matchedSignals(lower string, needles []string) []string {
	var out []string
	for _, n := range needles {
		if strings.Contains(lower, n) {
			out = append(out, n)
		}
	}
	return out
}

// ClassifyCodeTask 判定代码任务的简单/复杂，供事前升云策略使用。
//
// 判定规则（按优先级，命中即给出理由）：
//  1. 非代码任务 → none，不影响原有升云逻辑。
//  2. 系统级信号（架构/并发/分布式/限流…）→ complex。
//  3. 工程级信号（代码审查/重构/多模块…）→ complex。
//  4. 长 Prompt（如整段代码审查）→ complex。
//  5. 多步骤代码工程（≥3 个枚举行）→ complex。
//  6. 其余（单函数/小算法/明确转换）→ simple。
//
// 分数只是相对的复杂度指示（0-100），真正的判定是上述硬规则；
// reasons 记录具体命中的信号，供决策日志审计。
func ClassifyCodeTask(profile rtypes.TaskProfile, msgs []Message) CodeTaskVerdict {
	var sb strings.Builder
	for _, m := range msgs {
		sb.WriteString(m.Content)
		sb.WriteByte('\n')
	}
	lower := strings.ToLower(sb.String())

	// 判定"是否代码任务"用自己的完整词表，不依赖 5 信号法的粗判定
	// （后者中文只认"代码/编程"，"写个函数""秒杀架构""重构"都会漏判）。
	sysHits := matchedSignals(lower, codeSystemSignals)
	projHits := matchedSignals(lower, codeProjectSignals)
	analysisHits := matchedSignals(lower, codeAnalysisSignals)
	simpleHits := matchedSignals(lower, codeSimpleSignals)
	codeHits := matchedSignals(lower, codeSignals)
	isCodeTask := profile.NeedsCode ||
		len(sysHits)+len(projHits)+len(analysisHits)+len(simpleHits)+len(codeHits) > 0
	if !isCodeTask {
		return CodeTaskVerdict{Class: CodeTaskNone, Reasons: []string{"no_code_signal"}}
	}

	var reasons []string
	score := 10.0

	if len(sysHits) > 0 {
		score += 50
		reasons = append(reasons, "system_signal:"+strings.Join(sysHits, ","))
	}
	if len(projHits) > 0 {
		score += 30
		reasons = append(reasons, "project_signal:"+strings.Join(projHits, ","))
	}
	if len(analysisHits) > 0 {
		score += 30
		reasons = append(reasons, "analysis_signal:"+strings.Join(analysisHits, ","))
	}
	if profile.LongPrompt || profile.InputTokens >= rtypes.LongPromptTokenThreshold {
		score += 35 // 长代码审查本地易吃满预算，单独即可判定复杂
		reasons = append(reasons, "long_prompt")
	}
	enumCount := 0
	for _, m := range msgs {
		enumCount += len(enumLineRe.FindAllString(m.Content, -1))
	}
	if enumCount >= 3 {
		score += 20
		reasons = append(reasons, "multi_step_code")
	}

	// 未命中任何复杂信号时，记录简单信号作为佐证。
	if len(reasons) == 0 {
		if len(simpleHits) > 0 {
			reasons = append(reasons, "simple_signal:"+strings.Join(simpleHits, ","))
		} else {
			reasons = append(reasons, "single_scope_code")
		}
	}

	if score >= 40 {
		return CodeTaskVerdict{Class: CodeTaskComplex, Score: min100(score), Reasons: reasons}
	}
	return CodeTaskVerdict{Class: CodeTaskSimple, Score: min100(score), Reasons: reasons}
}

func min100(v float64) float64 {
	if v > 100 {
		return 100
	}
	if v < 0 {
		return 0
	}
	return v
}
