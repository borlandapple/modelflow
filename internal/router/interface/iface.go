// Package iface 定义 Router 模块对外暴露的接口。
// 由调用方（Application）依赖，Router 模块实现。
package iface

import "context"

// Message 是路由决策所需的最小消息镜像。
type Message struct {
	Role    string
	Content string
}

// RoutingInput 是一次 AUTO 路由决策的输入。
type RoutingInput struct {
	RequestRecordID string // request_records.id（决策日志外键，为空则不写日志）
	RequestID       string
	TraceID         string
	TenantID        string
	Messages        []Message
	Tools           int // len(req.Tools)
	// AnalysisMessages 是结构化 Prompt 改写前的原始消息，仅供复杂度分析使用。
	// 为空时回退到 Messages。这样复杂度反映用户真实意图，而非改写器注入的
	// 模板词（如"代码块""必须/不得"）；成本预测与实际发送仍用 Messages（改写后文本）。
	AnalysisMessages []Message
	// Sensitive 标记本次请求含敏感信息（P1-4）：来自 metadata.modelflow_privacy.sensitive
	// 或 OpenAI 常用 metadata.sensitivity（restricted/confidential/secret/sensitive）。
	// 为 true 且租户 allow_cloud=false 时，云端 Provider 候选被硬过滤。
	Sensitive bool
}

// ModelTarget 是路由选出的可执行目标。
type ModelTarget struct {
	ModelID       string // model_registry UUID
	ProviderID    string
	ExternalModel string // Provider 侧模型名
	DisplayName   string
	Reasoning     bool // 模型声明 supports_reasoning，云适配器据此关闭思考避免空输出
}

// RoutingPlan 是路由决策输出：Candidates[0] 为 Top1，其余为故障转移备选。
type RoutingPlan struct {
	DecisionID         string // router_decisions.id；未落库时为空
	Complexity         string // simple | medium | complex
	Candidates         []ModelTarget
	EstimatedCost      float64
	EstimatedLatencyMs int64
}

// Router 是 AUTO 智能路由决策接口（纯决策层，不调用 Provider）。
type Router interface {
	Decide(ctx context.Context, in RoutingInput) (*RoutingPlan, error)
}
