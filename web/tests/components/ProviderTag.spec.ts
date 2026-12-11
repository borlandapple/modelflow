// @vitest-environment jsdom
import { describe, it, expect } from 'vitest'
import { mount } from '@vue/test-utils'
import ProviderTag from '../../src/components/common/ProviderTag.vue'

const providerTypes = [
  'ollama', 'openai', 'deepseek', 'openai_compatible',
  'volc_agent_plan', 'volc_coding_plan', 'volc_payg',
  'aliyun_token_plan', 'aliyun_coding_plan', 'aliyun_payg',
  'glm_payg', 'glm_coding_plan', 'kimi_payg', 'kimi_coding_plan',
  'minimax_payg', 'minimax_m_plan', 'baidu_payg', 'baidu_token_plan',
  'hunyuan_payg', 'hunyuan_token_plan', 'anthropic_payg',
  'siliconflow_payg', 'gemini_payg', 'xai_payg', 'openrouter_payg',
  'xiaomi_mimo_payg'
]

const tagStub = {
  name: 'ElTag',
  props: ['size', 'effect'],
  template: '<span class="el-tag-stub"><slot /></span>'
}

function render(type: string) {
  return mount(ProviderTag, {
    props: { type },
    global: { stubs: { 'el-tag': tagStub } }
  })
}

describe('ProviderTag 标签与颜色', () => {
  it.each(providerTypes)('%s 显示友好标签而非英文 type 码', (type) => {
    const wrapper = render(type)
    const text = wrapper.text()
    expect(text).toBeTruthy()
    expect(text).not.toBe(type)
  })

  it.each(['ollama', 'openai', 'deepseek', 'openai_compatible'])(
    '%s 使用中文标签（本轮补齐的四项）',
    (type) => {
      expect(/[\u4e00-\u9fa5]/.test(render(type).text())).toBe(true)
    }
  )

  it.each(providerTypes)('%s 有明确的边框颜色', (type) => {
    const wrapper = render(type)
    const el = wrapper.find('.el-tag-stub')
    const style = el.attributes('style') || ''
    expect(style).toContain('border-color')
  })

  it('未知 type 回退为原始字符串与默认灰色', () => {
    const wrapper = render('totally_unknown_provider')
    expect(wrapper.text()).toBe('totally_unknown_provider')
    expect(wrapper.find('.el-tag-stub').attributes('style') || '').toMatch(/#909399|rgb\(144,\s*147,\s*153\)/)
  })
})
