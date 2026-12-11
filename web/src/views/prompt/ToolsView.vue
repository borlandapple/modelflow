<script setup lang="ts">
import { useAuthStore } from '@/stores/auth'
import { onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import PageHeader from '@/components/common/PageHeader.vue'
import * as api from '@/api/modules/prompts'
import type { ContextCompression, PromptTemplate, PromptValidation } from '@/types/api'

const auth = useAuthStore()
const canWrite = auth.can('prompt:write')

type Tab = 'validate' | 'compress' | 'render'
const tab = ref<Tab>('validate')

// ---- 校验 ----
const validateForm = reactive({
  original: '你好，请介绍一下你自己。',
  optimized: '你好，用一句话介绍自己。',
  model_id: ''
})
const validating = ref(false)
const validation = ref<PromptValidation | null>(null)

function toMessages(text: string): Array<{ role: string; content: string }> {
  return [{ role: 'user', content: text }]
}

async function runValidate(): Promise<void> {
  validating.value = true
  validation.value = null
  try {
    validation.value = await api.validatePrompt({
      request_id: 'ui-validate-' + Date.now(),
      messages: toMessages(validateForm.original),
      optimized_messages: toMessages(validateForm.optimized),
      model_id: validateForm.model_id || undefined
    })
  } catch (e) {
    ElMessage.error('校验失败：' + (e as Error).message)
  } finally {
    validating.value = false
  }
}

// ---- 上下文压缩 ----
const compressForm = reactive({
  context_window: 8192,
  max_output_tokens: 1024,
  system_prompt: '你是一个助手。',
  current_user_input: '请总结下面的历史。',
  history: '[{"role":"user","content":"历史消息 1"},{"role":"assistant","content":"收到"}]'
})
const compressing = ref(false)
const compression = ref<ContextCompression | null>(null)

async function runCompress(): Promise<void> {
  let history: Array<{ role: string; content: string }>
  try {
    history = compressForm.history.trim() ? JSON.parse(compressForm.history) : []
  } catch {
    ElMessage.error('历史消息必须是 JSON 数组')
    return
  }
  compressing.value = true
  compression.value = null
  try {
    compression.value = await api.compressContext({
      request_id: 'ui-compress-' + Date.now(),
      context_window: compressForm.context_window,
      max_output_tokens: compressForm.max_output_tokens,
      system_prompt: compressForm.system_prompt,
      current_user_input: compressForm.current_user_input,
      history
    })
  } catch (e) {
    ElMessage.error('压缩失败：' + (e as Error).message)
  } finally {
    compressing.value = false
  }
}

// ---- 模板渲染 ----
const templates = ref<PromptTemplate[]>([])
const selectedTpl = ref('')
const renderVars = ref('{\n  "name": "ModelFlow"\n}')
const rendering = ref(false)
const rendered = ref('')

async function loadTemplates(): Promise<void> {
  try {
    templates.value = await api.listTemplates()
  } catch (e) {
    ElMessage.error('加载模板失败：' + (e as Error).message)
  }
}

async function runRender(): Promise<void> {
  if (!selectedTpl.value) {
    ElMessage.warning('请先选择模板')
    return
  }
  let variables: Record<string, string>
  try {
    variables = JSON.parse(renderVars.value)
  } catch {
    ElMessage.error('变量必须是 JSON 对象')
    return
  }
  rendering.value = true
  rendered.value = ''
  try {
    const r = await api.renderTemplate(selectedTpl.value, variables)
    rendered.value = r.content
  } catch (e) {
    ElMessage.error('渲染失败：' + (e as Error).message)
  } finally {
    rendering.value = false
  }
}

onMounted(loadTemplates)
</script>

<template>
  <div class="mf-page">
    <PageHeader title="Prompt 工具箱" description="校验 / 上下文压缩 / 模板渲染三种演练工具（只读或生成记录，不改变对话主链路）" />
    <el-card>
      <el-tabs v-model="tab">
        <!-- 校验 -->
        <el-tab-pane label="Prompt 校验" name="validate">
          <el-form label-width="110px">
            <el-form-item label="原文"><el-input v-model="validateForm.original" /></el-form-item>
            <el-form-item label="优化后"><el-input v-model="validateForm.optimized" /></el-form-item>
            <el-form-item label="目标模型 ID"><el-input v-model="validateForm.model_id" placeholder="可选" /></el-form-item>
            <el-form-item><el-button type="primary" :loading="validating" @click="runValidate">运行校验</el-button></el-form-item>
          </el-form>
          <div v-if="validation" class="result">
            <el-alert
              :title="validation.passed ? '校验通过' : '校验未通过'"
              :type="validation.passed ? 'success' : 'error'"
              :closable="false"
              show-icon
            />
            <el-descriptions :column="3" border size="small" style="margin-top: 12px">
              <el-descriptions-item label="原 Token">{{ validation.original_tokens }}</el-descriptions-item>
              <el-descriptions-item label="优化 Token">{{ validation.optimized_tokens }}</el-descriptions-item>
              <el-descriptions-item label="节省">{{ validation.token_saved }}</el-descriptions-item>
            </el-descriptions>
            <el-table :data="validation.checks" size="small" style="margin-top: 12px">
              <el-table-column prop="name" label="检查项" />
              <el-table-column prop="passed" label="结果" width="90">
                <template #default="{ row }"><el-tag size="small" :type="row.passed ? 'success' : 'danger'">{{ row.passed ? '通过' : '失败' }}</el-tag></template>
              </el-table-column>
              <el-table-column prop="detail" label="说明" />
            </el-table>
          </div>
        </el-tab-pane>

        <!-- 压缩 -->
        <el-tab-pane label="上下文压缩" name="compress">
          <el-form label-width="120px">
            <el-form-item label="上下文窗口"><el-input-number v-model="compressForm.context_window" :min="1" /></el-form-item>
            <el-form-item label="输出预留"><el-input-number v-model="compressForm.max_output_tokens" :min="0" /></el-form-item>
            <el-form-item label="系统提示"><el-input v-model="compressForm.system_prompt" /></el-form-item>
            <el-form-item label="当前输入"><el-input v-model="compressForm.current_user_input" /></el-form-item>
            <el-form-item label="历史消息 JSON"><el-input v-model="compressForm.history" type="textarea" :rows="4" /></el-form-item>
            <el-form-item><el-button v-if="canWrite" type="primary" :loading="compressing" @click="runCompress">运行压缩</el-button></el-form-item>
          </el-form>
          <div v-if="compression" class="result">
            <el-descriptions :column="3" border size="small">
              <el-descriptions-item label="状态">{{ compression.status }}</el-descriptions-item>
              <el-descriptions-item label="原 Token">{{ compression.original_tokens }}</el-descriptions-item>
              <el-descriptions-item label="压缩后 Token">{{ compression.compressed_tokens }}</el-descriptions-item>
              <el-descriptions-item label="节省">{{ compression.saved_tokens }}</el-descriptions-item>
              <el-descriptions-item label="压缩率">{{ (compression.saving_ratio * 100).toFixed(1) }}%</el-descriptions-item>
              <el-descriptions-item label="是否摘要">{{ compression.summarized ? '是' : '否' }}</el-descriptions-item>
            </el-descriptions>
            <div v-if="compression.compressed_messages?.length" style="margin-top: 12px">
              <div v-for="(m, i) in compression.compressed_messages" :key="i" class="msg">
                <el-tag size="small">{{ m.role }}</el-tag> {{ m.content }}
              </div>
            </div>
            <el-alert v-if="compression.rollback_reason" :title="'回滚原因：' + compression.rollback_reason" type="warning" :closable="false" style="margin-top: 12px" />
          </div>
        </el-tab-pane>

        <!-- 渲染 -->
        <el-tab-pane label="模板渲染" name="render">
          <el-alert
            title="模板的创建、编辑与版本历史在「Prompt 工程 → Prompt 模板」页管理。"
            type="info"
            :closable="false"
            show-icon
            style="margin-bottom: 12px"
          />
          <el-form label-width="110px">
            <el-form-item label="选择模板">
              <el-select v-model="selectedTpl" filterable placeholder="选择模板" style="width: 360px">
                <el-option v-for="t in templates" :key="t.id" :label="t.name" :value="t.id" />
              </el-select>
            </el-form-item>
            <el-form-item label="变量 JSON"><el-input v-model="renderVars" type="textarea" :rows="5" /></el-form-item>
            <el-form-item><el-button type="primary" :loading="rendering" @click="runRender">渲染</el-button></el-form-item>
          </el-form>
          <el-input v-if="rendered" v-model="rendered" type="textarea" :rows="10" readonly />
        </el-tab-pane>
      </el-tabs>
    </el-card>
  </div>
</template>

<style scoped>
.result { margin-top: 16px; padding-top: 16px; border-top: 1px solid #ebeef5; }
.msg { padding: 4px 0; font-size: 13px; }
</style>
