// 后端 DTO 类型（与 Go JSON tag 对齐，snake_case）。

// ---------- Auth ----------
export interface UserView {
  id: string
  tenant_id: string
  email: string
  full_name: string
  role: string
  role_id: string
  status: string
}

export interface LoginResult {
  access_token: string
  token_type: string
  expires_in: number
  // P0-4 起 refresh token 只走 HttpOnly Cookie，响应体恒为空串（XSS 无法读取）。
  refresh_token: string
  refresh_expires_in: number
  user: UserView
}

export interface MeResult {
  user: UserView
  permissions: string[]
}

// ---------- System ----------
export interface HealthResult {
  status: string
  version?: string
  time?: string
  checks?: Record<string, string>
}

export interface PublicConfig {
  app_name: string
  version: string
  features: {
    prompt_optimization: boolean
    structured_prompt_rewrite: boolean
    intelligent_optimizer: boolean
    quality_engine: boolean
    auto_budget: boolean
  }
}

// ---------- Provider ----------
export type HealthStatus = 'unknown' | 'healthy' | 'unhealthy' | 'degraded'

export interface Provider {
  id: string
  tenant_id: string
  name: string
  provider_type: 'ollama' | 'openai' | 'deepseek' | 'openai_compatible' | 'volc_agent_plan' | 'volc_coding_plan' | 'aliyun_token_plan' | 'aliyun_coding_plan' | 'aliyun_payg' | 'glm_payg' | 'glm_coding_plan' | 'kimi_payg' | 'kimi_coding_plan' | 'minimax_payg' | 'minimax_m_plan' | 'baidu_payg' | 'baidu_token_plan' | 'hunyuan_payg' | 'hunyuan_token_plan' | 'anthropic_payg'
  | 'volc_payg' | 'siliconflow_payg' | 'gemini_payg' | 'xai_payg' | 'openrouter_payg' | 'xiaomi_mimo_payg'
  base_url: string
  description?: string
  enabled: boolean
  config?: Record<string, unknown>
  health_status: HealthStatus
  last_health_check_at?: string
  created_at: string
  updated_at: string
}

export interface HealthCheckResult {
  status: HealthStatus
  latency_ms: number
  error?: string
  checked_at: string
  available_models?: string[]
}

// ---------- Model Registry ----------
export interface AdminModel {
  id: string
  tenant_id: string
  provider_id: string
  provider_name: string
  provider_type: string
  external_model_id: string
  display_name: string
  enabled: boolean
  context_window: number
  capabilities: string[]
  model_type: string
  status: string
  input_price_per_1k?: number
  output_price_per_1k?: number
  cached_price_per_1k?: number
  created_at: string
  updated_at: string
  deleted_at?: string | null
}

export interface ModelPayload {
  provider_id: string
  external_model_id: string
  display_name: string
  context_window?: number
  capabilities?: string[]
  model_type?: string
  enabled?: boolean
}

// ---------- Cost / Usage ----------
export interface UsageRecord {
  id: string
  request_id: string
  call_record_id: string
  tenant_id: string
  model_id: string
  provider_id: string
  input_tokens: number
  output_tokens: number
  total_tokens: number
  cached_tokens?: number
  token_precision: 'PRECISE_PROVIDER' | 'PRECISE_TOKENIZER' | 'ESTIMATED'
  input_cost: number
  output_cost: number
  total_cost: number
  optimization_cost: number
  price_version_id?: string
  recorded_at: string
}

export interface UsageSummary {
  records: number
  input_tokens: number
  output_tokens: number
  total_tokens: number
  cached_tokens?: number
  input_cost: number
  output_cost: number
  total_cost: number
  optimization_cost?: number
}

export interface TrendBucket {
  bucket: string
  requests: number
  input_tokens: number
  output_tokens: number
  total_tokens: number
  total_cost: number
}

export interface ModelPrice {
  id: string
  model_id: string
  version: number
  input_price_per_1k: number
  output_price_per_1k: number
  cached_price_per_1k?: number
  effective_from: string
  effective_to?: string
  created_at: string
}

// ---------- Budget ----------
export interface BudgetAccount {
  id: string
  tenant_id: string
  monthly_limit: number
  current_balance: number
  reserved_amount: number
  available: number
  status: string
  period_start: string
  period_end?: string
  created_at: string
  updated_at: string
}

// ---------- Routing ----------
export interface ScoreBreakdown {
  quality: number
  cost: number
  latency: number
  reliability: number
  total: number
}

export interface DecisionCandidate {
  model_id: string
  provider_id: string
  external_model: string
  model_name: string
  excluded_reason?: string
  scores?: ScoreBreakdown
  estimated_cost: number
  estimated_latency_ms: number
}

export interface TaskSignals {
  input_tokens: number
  long_prompt: boolean
  needs_code: boolean
  multi_step: boolean
  needs_json: boolean
  needs_tools: boolean
  needs_vision: boolean
}

export interface RoutingDecision {
  id: string
  request_record_id?: string
  tenant_id?: string
  trace_id?: string
  strategy_id?: string
  prompt_summary?: string
  complexity: 'trivial' | 'simple' | 'medium' | 'complex'
  selected_model_id: string
  final_score: number
  estimated_cost: number
  decision_reason: string
  candidates: DecisionCandidate[]
  duration_ms: number
  decided_at: string
  // M1 误判可观测：结构化复杂度信号与置信度
  task_score?: number
  task_confidence?: number
  confidence_level?: string
  signal_count?: number
  signals?: TaskSignals
  // M2 在线学习：探索标记
  bandit_mode?: string
  bandit_score?: number
}

export type CorrectionType = 'model_switch' | 'request_retry' | 'prompt_change' | 'manual_review'

export interface DecisionFeedback {
  id: string
  decision_id: string
  correction_type: CorrectionType
  original_model_id?: string
  corrected_model_id?: string
  complexity?: string
  source: string
  note?: string
  created_at: string
}

export interface CorrectionRateRow {
  complexity: string
  decisions: number
  corrections: number
  rate: number
}

export interface CorrectionRateSummary {
  rows: CorrectionRateRow[]
  total_decisions: number
  total_corrections: number
  rate: number
}

export interface RoutingStrategy {
  id: string
  name: string
  enabled: boolean
  weights: { quality: number; cost: number; latency: number; reliability: number }
  expected_output_tokens: Record<string, number>
  quality_scores: Record<string, number>
  latency_cold_start_ms: number
  max_candidates: number
  updated_at: string
  // P1-5 版本化元数据 / P1-8 四级复杂度
  version?: number
  status?: 'draft' | 'published' | 'archived'
  created_at?: string
  published_at?: string
  note?: string
}

// ---------- Quality ----------
export type FailureCategory =
  | ''
  | 'STRUCTURE_ERROR'
  | 'RULE_VIOLATION'
  | 'CODE_TEST_FAILED'
  | 'SEMANTIC_POOR'
  | 'PARTIAL_OK'
  | 'UNKNOWN'

export interface QualityCheckDetail {
  section: string
  name: string
  passed: boolean
  skipped?: boolean
  detail?: string
}

/** P1-3 单维度得分（internal/quality/types/types.go 的 DimensionScore）。 */
export interface DimensionScore {
  name: string
  score: number
  weight: number
  checks: number
  skipped?: boolean
}

/** P1-3 Quality 对应用层的 7 态建议动作（internal/quality/types/types.go）。 */
export type SuggestedAction =
  | 'accept'
  | 'retry_same_model'
  | 'upgrade_model'
  | 'change_prompt_strategy'
  | 'human_review'
  | 'reject'
  | 'stop'

export interface QualityRecord {
  id: string
  request_record_id: string
  call_record_id: string
  tenant_id?: string
  model_id?: string
  score: number
  passed: boolean
  failure_category: FailureCategory
  upgrade_decision: 'CONTINUE' | 'UPGRADE_NEEDED' | 'ACCEPT_WITH_WARNING'
  details: QualityCheckDetail[]
  duration_ms: number
  evaluated_at: string
  // 后端 Record（quality_result_repo.Record）不返回 dimensions；六维得分在评估结果接口中提供。
  task_type?: string
  complexity?: string
  suggested_action?: SuggestedAction
}

export interface ModelAggregate {
  model_id: string
  samples: number
  pass_rate: number
  avg_score: number
  failures_by_category: Record<string, number>
}

export interface QualityHistory {
  aggregate: ModelAggregate | null
  recent: QualityRecord[]
}

// ---------- Prompt ----------
export interface PromptRuleConfig {
  version: string
  updated_at?: string
  enabled_rules?: string[] // 空 = 全部内置规则开启
  optimize_system?: boolean
  remove_system_examples?: boolean
  compress_history?: boolean
  keep_recent_messages?: number
  history_max_runes?: number
  history_max_line_runes?: number
  protected_keywords?: string[]
  system_whitelist_keywords?: string[]
  system_blacklist_keywords?: string[]
  min_size_ratio?: number
  min_savings_tokens?: number
  intelligent_optimize?: boolean
  intelligent_mode?: 'conservative' | 'balanced' | 'aggressive'
  intelligent_trigger_tokens?: number
  intelligent_max_input_tokens?: number
  intelligent_max_output_tokens?: number
  intelligent_timeout_ms?: number
  intelligent_temp?: number
  intelligent_model_hint?: string
}

export interface ChatMessage {
  role: string
  content: string
  name?: string
}

export interface OptimizationStats {
  original_tokens: number
  optimized_tokens: number
  tokens_saved: number
  savings_ratio: number
  // P1-7 净收益三元组
  gross_saving?: number
  optimization_cost?: number
  net_saving?: number
  currency?: string
  price_source?: string
  original_chars: number
  optimized_chars: number
  protected_fragments: number
  compressed_messages: number
  tool_count: number
}

export interface OptimizationChange {
  rule_id: string
  message_index: number
  description: string
  before_chars: number
  after_chars: number
}

/** 保护片段（占位符原文），对齐后端 ProtectedFragment。 */
export interface ProtectedFragment {
  id: string
  message_index: number
  type: string
  start: number
  end: number
  original: string
  placeholder?: string
  reasons?: string[]
  priority: number
  allowed_removal?: boolean
}

/** 智能优化统计，对齐后端 IntelligentOptimizationStats。 */
export interface IntelligentOptimizationStats {
  triggered: boolean
  skipped?: boolean
  skipped_reason?: string
  status?: string
  optimization_model?: string
  input_tokens?: number
  output_tokens?: number
  cost?: number
  duration_ms?: number
}

export interface OptimizedPrompt {
  optimization_id?: string
  request_id?: string
  status: string
  rule_version: string
  original_messages: ChatMessage[]
  optimized_messages: ChatMessage[]
  fragments?: ProtectedFragment[]
  applied_rules?: string[]
  intelligent_stats?: IntelligentOptimizationStats
  changes?: OptimizationChange[]
  stats: OptimizationStats
  validation: PromptValidation
  rollback_reason?: string
  warnings?: string[]
  duration_ms: number
}

export interface OptimizationRun {
  id: string
  tenant_id?: string
  request_id: string
  request_record_id: string
  status: string
  original_tokens: number
  optimized_tokens: number
  tokens_saved: number
  // P1-7 净收益三元组
  optimization_cost?: number
  gross_saving?: number
  net_saving?: number
  currency?: string
  rule_version: string
  validation_status: string
  rollback_reason?: string
  duration_ms: number
  created_at: string
  metadata?: Record<string, unknown>
}

export interface PromptTemplate {
  id: string
  tenant_id?: string
  name: string
  type: string
  description?: string
  content: string
  variables: string[]
  version: number
  status: string
  builtin: boolean
  created_at?: string
  updated_at?: string
}

export interface TemplateVersion {
  id: string
  template_id: string
  version: number
  content: string
  variables: string[]
  created_at: string
}

export interface TemplateDetail {
  template: PromptTemplate
  versions: TemplateVersion[]
}

/** 创建 / 更新模板的输入；variables 留空时后端从 content 的 {{var}} 自动提取。 */
export interface TemplateInput {
  name: string
  type: string
  description?: string
  content: string
  variables?: string[]
}

// ---------- Audit (P0-2 / P2-4) ----------
export interface AuditEvent {
  id: string
  tenant_id?: string
  actor_user_id?: string
  actor_api_key_id?: string
  actor_type: 'USER' | 'API_KEY' | 'SYSTEM' | 'WORKER'
  actor_email?: string
  event_code: string
  category: string
  severity: 'LOW' | 'INFO' | 'MEDIUM' | 'HIGH' | 'CRITICAL'
  action: string
  resource_type: string
  resource_id?: string
  request_id?: string
  trace_id?: string
  source_ip?: string
  user_agent?: string
  result: 'SUCCESS' | 'FAILED' | 'DENIED'
  status_code?: number
  reason_code?: string
  description?: string
  before_data?: unknown
  after_data?: unknown
  metadata?: unknown
  occurred_at: string
  created_at: string
}

export interface AuditListResult {
  items: AuditEvent[]
  total: number
  limit: number
  offset: number
}

export interface AuditDetail {
  item: AuditEvent
  integrity_valid: boolean
}

export type AuditStats = Record<string, number>

// ---------- F1-3: 路由隐私 / 质量画像 / 沙箱作业 / 模型能力 / Prompt 工具 ----------

/** P1-4 租户隐私设置（GET/PUT /routing/privacy）。 */
export interface PrivacySettings {
  tenant_id: string
  allow_cloud: boolean
  updated_at?: string
}

/** P1-3 模型质量画像（GET /quality/profiles）。 */
export interface QualityProfile {
  id: string
  tenant_id: string
  model_id: string
  task_type: string
  complexity: string
  sample_count: number
  pass_count: number
  warning_count: number
  failure_count: number
  inconclusive_count: number
  average_score: number
  pass_rate: number
  failure_rate: number
  confidence: number
  dimension_weights: Record<string, number>
  profile_version: string
  window_start?: string
  window_end?: string
  updated_at: string
}

/** P1-2 沙箱作业（GET /sandbox/jobs）。源码字段后端不外泄。 */
export interface SandboxJob {
  id: string
  tenant_id: string
  request_id?: string
  language: string
  status: string
  source_bytes: number
  result?: unknown
  error?: string
  attempts: number
  created_at: string
  started_at?: string
  finished_at?: string
}

/** 模型能力解析结果（GET /models/{id}/capabilities）。 */
export interface ModelCapabilities {
  model_id: string
  source_tags: string[]
  capabilities: {
    chat_completion: boolean
    system_role: boolean
    developer_role: boolean
    tool_calling: boolean
    parallel_tool_calling: boolean
    json_mode: boolean
    json_schema: boolean
    image_input: boolean
    audio_input: boolean
    audio_output: boolean
    video_input: boolean
    streaming: boolean
    reasoning: boolean
    prompt_caching: boolean
    max_context_tokens: number
    max_output_tokens: number
    supported_parameters?: string[]
    supported_content_types?: string[]
    states?: Record<string, string>
    metadata?: { source?: string; confidence?: string; version?: string }
  }
}

/** Prompt 校验结果（POST /prompts/validate）。 */
export interface PromptValidation {
  passed: boolean
  checks: Array<{ name: string; passed: boolean; detail?: string }>
  errors?: string[]
  warnings?: string[]
  original_tokens: number
  optimized_tokens: number
  token_saved: number
  size_ratio: number
  checked_at: string
}

/** 上下文压缩结果（POST /prompts/context/compress）。 */
export interface ContextCompression {
  compression_id?: string
  request_id?: string
  status: string
  original_tokens: number
  compressed_tokens: number
  saved_tokens: number
  saving_ratio: number
  original_messages: ChatMessage[]
  compressed_messages?: ChatMessage[]
  warnings?: string[]
  rollback_reason?: string
  summarized?: boolean
  duration_ms?: number
}

/** 告警规则类型。 */
export type AlertRuleKind = 'budget_threshold' | 'cost_spike' | 'provider_health' | 'cache_hit_anomaly' | 'routing_misjudgement'

/** 成本/质量告警规则。 */
export interface AlertRule {
  id: string
  tenant_id?: string
  name: string
  kind: AlertRuleKind
  threshold: number
  window_minutes: number
  cooldown_minutes: number
  webhooks: string[]
  enabled: boolean
  provider_id?: string
  model_id?: string
  note?: string
  created_at: string
  updated_at: string
}

/** 告警触发事件。 */
export interface AlertEvent {
  id: string
  rule_id: string
  tenant_id?: string
  kind: AlertRuleKind
  severity: 'warning' | 'critical'
  observed: number
  threshold: number
  dimensions?: Record<string, string>
  message: string
  fired_at: string
}
