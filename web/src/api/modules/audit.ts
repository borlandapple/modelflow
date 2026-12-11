import { ElMessage } from 'element-plus'
import { get, http, ApiError } from '../client'
import type { AuditDetail, AuditEvent, AuditListResult, AuditStats } from '@/types/api'

export interface AuditFilter {
  event_code?: string
  category?: string
  severity?: string
  result?: string
  actor_id?: string
  request_id?: string
  trace_id?: string
  resource_id?: string
  search?: string
  from?: string
  to?: string
  limit?: number
  offset?: number
  /** 平台管理员查看全局审计（需 platform admin）。 */
  all?: boolean
}

export function listAuditLogs(filter: AuditFilter = {}): Promise<AuditListResult> {
  return get<AuditListResult>('/audit/logs', filter as Record<string, unknown>)
}

export function getAuditLog(id: string): Promise<AuditDetail> {
  return get<AuditDetail>(`/audit/logs/${encodeURIComponent(id)}`)
}

export function auditStats(): Promise<AuditStats> {
  return get<AuditStats>('/audit/stats')
}

/** 导出 CSV（最多 2000 行）。返回 blob 供前端触发下载。 */
export async function exportAuditLogs(filter: AuditFilter = {}): Promise<Blob> {
  const resp = await http.post('/audit/export', undefined, {
    params: filter as Record<string, unknown>,
    responseType: 'blob'
  })
  // 后端返回错误时 content-type 为 application/json，响应体虽被读成 blob，
  // 但并非 CSV。此时解析错误 envelope 并提示，避免下载损坏的 .csv 文件。
  const contentType = String(resp.headers?.['content-type'] || '')
  if (contentType.includes('application/json')) {
    let message = '导出失败'
    try {
      const body = JSON.parse(await (resp.data as Blob).text()) as { code?: string; message?: string }
      if (body?.message) message = `[${body.code || 'ERROR'}] ${body.message}`
    } catch {
      // 解析失败时保留默认文案
    }
    ElMessage.error(message)
    throw new ApiError('EXPORT_FAILED', message)
  }
  return resp.data as Blob
}
