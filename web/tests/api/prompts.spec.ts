// @vitest-environment node
import { describe, it, expect, vi, beforeEach } from 'vitest'

const { get, post, put } = vi.hoisted(() => ({
  get: vi.fn(),
  post: vi.fn(),
  put: vi.fn()
}))

vi.mock('../../src/api/client', () => ({ get, post, put }))

import {
  listTemplates,
  getTemplate,
  createTemplate,
  updateTemplate,
  renderTemplate
} from '../../src/api/modules/prompts'

describe('prompts API - 模板 CRUD', () => {
  beforeEach(() => {
    get.mockReset()
    post.mockReset()
    put.mockReset()
    get.mockResolvedValue({})
    post.mockResolvedValue({})
    put.mockResolvedValue({})
  })

  it('listTemplates 走 GET /prompts/templates', async () => {
    await listTemplates()
    expect(get).toHaveBeenCalledTimes(1)
    expect(get).toHaveBeenCalledWith('/prompts/templates')
  })

  it('getTemplate 原样透传内置模板 ID', async () => {
    await getTemplate('builtin-system-refine')
    expect(get).toHaveBeenCalledWith('/prompts/templates/builtin-system-refine')
  })

  it('createTemplate 走 POST 并透传 payload', async () => {
    const payload = { name: '测试模板', type: 'custom', content: '任务：{{task}}', variables: ['task'] }
    await createTemplate(payload)
    expect(post).toHaveBeenCalledWith('/prompts/templates', payload)
  })

  it('updateTemplate 走 PUT 且 URL 含模板 ID', async () => {
    const payload = { name: '更新后', type: 'custom', content: '任务：{{task}}' }
    await updateTemplate('11111111-1111-4111-8111-111111111111', payload)
    expect(put).toHaveBeenCalledWith('/prompts/templates/11111111-1111-4111-8111-111111111111', payload)
  })

  it('renderTemplate 走 POST 且 URL 以 /render 结尾', async () => {
    await renderTemplate('builtin-history-compress', { history: 'x' })
    expect(post).toHaveBeenCalledWith('/prompts/templates/builtin-history-compress/render', {
      variables: { history: 'x' }
    })
  })
})
