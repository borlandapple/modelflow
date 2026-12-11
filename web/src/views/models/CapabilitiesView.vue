<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import PageHeader from '@/components/common/PageHeader.vue'
import JsonViewer from '@/components/common/JsonViewer.vue'
import * as api from '@/api/modules/models'
import type { AdminModel, ModelCapabilities } from '@/types/api'

const models = ref<AdminModel[]>([])
const selectedId = ref('')
const result = ref<ModelCapabilities | null>(null)
const loading = ref(false)
const resolving = ref(false)

const CAP_KEYS = [
  'chat_completion', 'system_role', 'developer_role', 'tool_calling', 'parallel_tool_calling',
  'json_mode', 'json_schema', 'image_input', 'audio_input', 'audio_output', 'video_input',
  'streaming', 'reasoning', 'prompt_caching'
] as const

async function loadModels(): Promise<void> {
  loading.value = true
  try {
    models.value = await api.listModels({ limit: 200 })
  } catch (e) {
    ElMessage.error('加载模型列表失败：' + (e as Error).message)
  } finally {
    loading.value = false
  }
}

async function resolve(): Promise<void> {
  if (!selectedId.value) {
    ElMessage.warning('请先选择模型')
    return
  }
  resolving.value = true
  result.value = null
  try {
    result.value = await api.getModelCapabilities(selectedId.value)
  } catch (e) {
    ElMessage.error('解析能力失败：' + (e as Error).message)
  } finally {
    resolving.value = false
  }
}

function enabled(k: string): boolean {
  if (!result.value) return false
  const caps = result.value.capabilities as unknown as Record<string, unknown>
  return Boolean(caps[k])
}

onMounted(loadModels)
</script>

<template>
  <div class="mf-page">
    <PageHeader title="模型能力解析" description="从注册表能力标签解析出结构化能力集（只读）" />
    <el-card style="margin-bottom: 16px">
      <el-form :inline="true">
        <el-form-item label="选择模型">
          <el-select
            v-model="selectedId"
            filterable
            clearable
            placeholder="输入模型名搜索"
            style="width: 360px"
            :loading="loading"
          >
            <el-option
              v-for="m in models"
              :key="m.id"
              :label="m.display_name || m.external_model_id || m.id"
              :value="m.id"
            />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :loading="resolving" @click="resolve">解析能力</el-button>
        </el-form-item>
      </el-form>
    </el-card>

    <el-card v-if="result" v-loading="resolving">
      <template #header>能力矩阵 · {{ result.capabilities?.metadata?.source || 'model_registry' }}</template>
      <div class="cap-grid">
        <div v-for="k in CAP_KEYS" :key="k" class="cap-item">
          <span class="cap-name">{{ k }}</span>
          <el-tag size="small" :type="enabled(k) ? 'success' : 'info'">{{ enabled(k) ? '支持' : '不支持' }}</el-tag>
        </div>
      </div>
      <el-descriptions :column="2" border size="small" style="margin-top: 16px">
        <el-descriptions-item label="最大上下文 Token">{{ result.capabilities?.max_context_tokens }}</el-descriptions-item>
        <el-descriptions-item label="最大输出 Token">{{ result.capabilities?.max_output_tokens }}</el-descriptions-item>
        <el-descriptions-item label="置信度">{{ result.capabilities?.metadata?.confidence || '—' }}</el-descriptions-item>
      </el-descriptions>
      <div style="margin-top: 16px">
        <h4>来源标签</h4>
        <el-tag v-for="t in result.source_tags" :key="t" size="small" style="margin-right: 6px">{{ t }}</el-tag>
        <span v-if="!result.source_tags?.length" class="muted">无</span>
      </div>
      <div style="margin-top: 16px">
        <h4>原始响应</h4>
        <JsonViewer :data="result" />
      </div>
    </el-card>
    <el-empty v-else-if="!resolving" description="选择模型并点击「解析能力」" />
  </div>
</template>

<style scoped>
.cap-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(210px, 1fr)); gap: 10px; }
.cap-item { display: flex; align-items: center; justify-content: space-between; padding: 6px 10px; background: #fafafa; border-radius: 4px; }
.cap-name { font-family: monospace; font-size: 12px; color: #606266; }
.muted { color: #909399; font-size: 13px; }
</style>
