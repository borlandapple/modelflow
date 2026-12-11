// Package types 定义 Cost 模块的领域类型。
package types

import "time"

// 计量精度等级，与 usage_ledger.token_precision 的 CHECK 约束保持一致。
const (
	PrecisionProvider  = "PRECISE_PROVIDER"
	PrecisionTokenizer = "PRECISE_TOKENIZER"
	PrecisionEstimated = "ESTIMATED"
)

// ModelPrice 是模型价格的一个版本快照。
// 价格单位为「每 1K Token」的货币金额；录入时支持每 1M 报价自动换算。
// CachedPricePer1K 为 nil 表示未单独配置缓存命中价，按普通输入价计费。
type ModelPrice struct {
	ID                string     `json:"id"`
	ModelID           string     `json:"model_id"`
	Version           int        `json:"version"`
	InputPricePer1K   float64    `json:"input_price_per_1k"`
	OutputPricePer1K  float64    `json:"output_price_per_1k"`
	CachedPricePer1K  *float64   `json:"cached_price_per_1k,omitempty"`
	EffectiveFrom     time.Time  `json:"effective_from"`
	EffectiveTo       *time.Time `json:"effective_to,omitempty"`
	CreatedAt         time.Time  `json:"created_at"`
}

// Cost 表示一次调用计算出的费用明细。
type Cost struct {
	InputCost  float64 `json:"input_cost"`
	OutputCost float64 `json:"output_cost"`
	TotalCost  float64 `json:"total_cost"`
}

// Prediction 是调用前的 Token 与费用预估。
type Prediction struct {
	ModelID        string  `json:"model_id"`
	InputTokens    int64   `json:"input_tokens"`
	OutputTokens   int64   `json:"output_tokens"`
	TotalTokens    int64   `json:"total_tokens"`
	InputCost      float64 `json:"input_cost"`
	OutputCost     float64 `json:"output_cost"`
	TotalCost      float64 `json:"total_cost"`
	PriceVersionID *string `json:"price_version_id,omitempty"`
	Precision      string  `json:"precision"`
}

// UsageInput 是写入 usage_ledger 所需的输入。
type UsageInput struct {
	RequestID    string // request_records.id (UUID)
	CallRecordID string // call_records.id (UUID)
	TenantID     string
	ModelID      string
	ProviderID   string

	InputTokens    int64
	OutputTokens   int64
	TotalTokens    int64
	// CachedTokens 是上游回报的缓存命中输入 Token（input_tokens 的子集）。
	CachedTokens   int64
	TokenPrecision string
	// OptimizationCost 是本次请求因 Prompt 优化额外产生的费用（P1-7），默认 0。
	OptimizationCost float64
}

// UsageRecord 是 usage_ledger 的一条账本记录。
type UsageRecord struct {
	ID             string    `json:"id"`
	RequestID      string    `json:"request_id"`
	CallRecordID   string    `json:"call_record_id"`
	TenantID       string    `json:"tenant_id"`
	ModelID        string    `json:"model_id"`
	ProviderID     string    `json:"provider_id"`
	InputTokens    int64     `json:"input_tokens"`
	OutputTokens   int64     `json:"output_tokens"`
	TotalTokens    int64     `json:"total_tokens"`
	CachedTokens   int64     `json:"cached_tokens"`
	TokenPrecision string    `json:"token_precision"`
	InputCost      float64   `json:"input_cost"`
	OutputCost     float64   `json:"output_cost"`
	TotalCost      float64   `json:"total_cost"`
	// OptimizationCost 是本次请求因 Prompt 优化额外产生的费用（P1-7）。
	OptimizationCost float64  `json:"optimization_cost"`
	PriceVersionID *string   `json:"price_version_id,omitempty"`
	RecordedAt     time.Time `json:"recorded_at"`
}

// UsageFilter 是账本查询条件。
type UsageFilter struct {
	TenantID   string
	ModelID    string
	ProviderID string
	StartTime  *time.Time
	EndTime    *time.Time
	Limit      int
	Offset     int
}

// UsageSummary 是账本聚合结果，用于 /api/v1/costs。
// TrendBucket 是按时间粒度聚合的用量趋势点（P09 Dashboard 折线/柱状图数据源）。
type TrendBucket struct {
	Bucket       time.Time `json:"bucket"`
	Requests     int64     `json:"requests"`
	InputTokens  int64     `json:"input_tokens"`
	OutputTokens int64     `json:"output_tokens"`
	TotalTokens  int64     `json:"total_tokens"`
	TotalCost    float64   `json:"total_cost"`
}

type UsageSummary struct {
	Records      int64   `json:"records"`
	InputTokens  int64   `json:"input_tokens"`
	OutputTokens int64   `json:"output_tokens"`
	TotalTokens  int64   `json:"total_tokens"`
	CachedTokens int64   `json:"cached_tokens"`
	InputCost    float64 `json:"input_cost"`
	OutputCost   float64 `json:"output_cost"`
	TotalCost    float64 `json:"total_cost"`
	// OptimizationCost 是优化额外费用汇总（P1-7）。
	OptimizationCost float64 `json:"optimization_cost"`
}
