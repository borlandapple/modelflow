<script setup lang="ts">
import { computed } from 'vue'

const props = defineProps<{ type: string }>()

const colorMap: Record<string, string> = {
  ollama: '#67c23a',
  openai: '#409eff',
  deepseek: '#e6a23c',
  openai_compatible: '#909399',
  volc_agent_plan: '#9b59b6',
  volc_coding_plan: '#e67e22',
  aliyun_token_plan: '#409eff',
  aliyun_coding_plan: '#f56c6c',
  aliyun_payg: '#67c23a',
  glm_payg: '#1abc9c',
  glm_coding_plan: '#8e44ad',
  kimi_payg: '#2c3e50',
  kimi_coding_plan: '#34495e',
  minimax_payg: '#16a085',
  minimax_m_plan: '#7f8c8d',
  baidu_payg: '#2980b9',
  baidu_token_plan: '#8e44ad',
  hunyuan_payg: '#c0392b',
  hunyuan_token_plan: '#d35400',
  anthropic_payg: '#b8860b',
  volc_payg: '#e74c3c',
  siliconflow_payg: '#3498db',
  gemini_payg: '#4285f4',
  xai_payg: '#2c3e50',
  openrouter_payg: '#9b59b6',
  xiaomi_mimo_payg: '#ff6900'
}

const labelMap: Record<string, string> = {
  ollama: 'Ollama 本地',
  openai: 'OpenAI 官方',
  deepseek: 'DeepSeek 官方',
  openai_compatible: 'OpenAI 兼容',
  volc_agent_plan: '火山 Agent Plan',
  volc_coding_plan: '火山 Coding Plan',
  aliyun_token_plan: '百炼 Token Plan',
  aliyun_coding_plan: '百炼 Coding Plan',
  aliyun_payg: '百炼按量付费',
  glm_payg: 'GLM 按量付费',
  glm_coding_plan: 'GLM Coding Plan',
  kimi_payg: 'Kimi 按量付费',
  kimi_coding_plan: 'Kimi Code 会员',
  minimax_payg: 'MiniMax 按量付费',
  minimax_m_plan: 'MiniMax M Plan',
  baidu_payg: '千帆按量付费',
  baidu_token_plan: '千帆 Token Plan',
  hunyuan_payg: '混元按量付费',
  hunyuan_token_plan: '混元 Token Plan',
  anthropic_payg: 'Anthropic 官方',
  volc_payg: '火山方舟按量付费',
  siliconflow_payg: '硅基流动按量付费',
  gemini_payg: 'Gemini 按量付费',
  xai_payg: 'xAI 按量付费',
  openrouter_payg: 'OpenRouter 按量付费',
  xiaomi_mimo_payg: '小米 MiMo 按量付费'
}

const label = computed(() => labelMap[props.type] || props.type)
const color = computed(() => colorMap[props.type] || '#909399')
</script>

<template>
  <el-tag size="small" effect="plain" :style="{ borderColor: color, color }">{{ label }}</el-tag>
</template>
