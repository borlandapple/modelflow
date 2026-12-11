import { get, post, put } from '../client'
import type {
  ContextCompression,
  OptimizationRun,
  OptimizedPrompt,
  PromptRuleConfig,
  PromptTemplate,
  PromptValidation,
  TemplateDetail,
  TemplateInput
} from '@/types/api'

export interface OptimizePayload {
  request_id: string
  tenant_id?: string
  model_id?: string
  messages: Array<{ role: string; content: string }>
  tools?: unknown[]
  options?: Record<string, unknown>
}

export function fetchRules(): Promise<PromptRuleConfig> {
  return get<PromptRuleConfig>('/prompts/rules')
}

export function updateRules(payload: PromptRuleConfig): Promise<PromptRuleConfig> {
  return put<PromptRuleConfig>('/prompts/rules', payload)
}

export function optimize(payload: OptimizePayload): Promise<OptimizedPrompt> {
  return post<OptimizedPrompt>('/prompts/optimize', payload, { timeout: 30000 })
}

export function listOptimizations(limit = 50, offset = 0): Promise<OptimizationRun[]> {
  return get<OptimizationRun[]>('/prompts/optimizations', { limit, offset })
}

export function listTemplates(): Promise<PromptTemplate[]> {
  return get<PromptTemplate[]>('/prompts/templates')
}

/** 模板详情：当前版本 + 全部历史版本。内置模板返回单版本快照。 */
export function getTemplate(id: string): Promise<TemplateDetail> {
  return get<TemplateDetail>(`/prompts/templates/${id}`)
}

/** 创建自定义模板；内置模板不可覆盖。 */
export function createTemplate(payload: TemplateInput): Promise<PromptTemplate> {
  return post<PromptTemplate>('/prompts/templates', payload)
}

/** 更新自定义模板并生成新版本；内置模板只读。 */
export function updateTemplate(id: string, payload: TemplateInput): Promise<PromptTemplate> {
  return put<PromptTemplate>(`/prompts/templates/${id}`, payload)
}

/** 校验一组「原文 → 优化后」消息是否满足保护/风格/窗口约束（只读，不落库）。 */
export function validatePrompt(payload: {
  request_id?: string
  messages: Array<{ role: string; content: string }>
  optimized_messages: Array<{ role: string; content: string }>
  provider_type?: string
  model_id?: string
  target_style?: string
  target_max_context_tokens?: number
  reserved_output_tokens?: number
}): Promise<PromptValidation> {
  return post<PromptValidation>('/prompts/validate', payload)
}

/** 上下文压缩演练：按窗口/策略压缩历史消息（落库为压缩记录）。 */
export function compressContext(payload: {
  request_id?: string
  model_id?: string
  context_window: number
  max_output_tokens?: number
  system_prompt?: string
  developer_prompt?: string
  tools_json?: string
  current_user_input?: string
  history?: Array<{ role: string; content: string }>
}): Promise<ContextCompression> {
  return post<ContextCompression>('/prompts/context/compress', payload, { timeout: 30000 })
}

/** 用给定变量渲染模板（只读）。 */
export function renderTemplate(id: string, variables: Record<string, string>): Promise<{ content: string }> {
  return post<{ content: string }>(`/prompts/templates/${id}/render`, { variables })
}
