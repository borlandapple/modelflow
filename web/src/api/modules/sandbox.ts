import { get } from '../client'
import type { SandboxJob } from '@/types/api'

export interface JobFilter {
  tenant_id?: string
  status?: string
  limit?: number
  offset?: number
}

/** P1-2：列出代码沙箱作业（只读）。 */
export function listSandboxJobs(filter: JobFilter = {}): Promise<SandboxJob[]> {
  return get<SandboxJob[]>('/sandbox/jobs', filter as Record<string, unknown>)
}

/** P1-2：查看单个沙箱作业详情（源码字段后端不外泄）。 */
export function getSandboxJob(id: string): Promise<SandboxJob> {
  return get<SandboxJob>(`/sandbox/jobs/${id}`)
}
