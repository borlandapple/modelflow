<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import PageHeader from '@/components/common/PageHeader.vue'
import * as api from '@/api/modules/prompts'
import { useAuthStore } from '@/stores/auth'
import type { PromptRuleConfig } from '@/types/api'

const auth = useAuthStore()
const canWrite = auth.can('prompt:write')

const loading = ref(false)
const saving = ref(false)
const rules = ref<PromptRuleConfig | null>(null)
const errorMsg = ref('')
const savedVersion = ref('')

// 分组表单：布尔开关 + 数值 + 关键词列表 + 智能优化参数
const form = reactive<Required<
  Pick<
    PromptRuleConfig,
    | 'optimize_system'
    | 'remove_system_examples'
    | 'compress_history'
    | 'keep_recent_messages'
    | 'history_max_runes'
    | 'history_max_line_runes'
    | 'min_size_ratio'
    | 'min_savings_tokens'
    | 'intelligent_optimize'
    | 'intelligent_mode'
    | 'intelligent_trigger_tokens'
    | 'intelligent_max_input_tokens'
    | 'intelligent_max_output_tokens'
    | 'intelligent_timeout_ms'
    | 'intelligent_temp'
  >
> & {
  enabled_rules: string[]
  protected_keywords: string[]
  system_whitelist_keywords: string[]
  system_blacklist_keywords: string[]
  intelligent_model_hint: string
}>({
  enabled_rules: [], // 空=全部开启
  optimize_system: false,
  remove_system_examples: false,
  compress_history: false,
  keep_recent_messages: 6,
  history_max_runes: 400,
  history_max_line_runes: 160,
  protected_keywords: [],
  system_whitelist_keywords: [],
  system_blacklist_keywords: [],
  min_size_ratio: 0.6,
  min_savings_tokens: 0,
  intelligent_optimize: false,
  intelligent_mode: 'balanced',
  intelligent_trigger_tokens: 500,
  intelligent_max_input_tokens: 12000,
  intelligent_max_output_tokens: 6000,
  intelligent_timeout_ms: 15000,
  intelligent_temp: 0.1,
  intelligent_model_hint: ''
})

const builtinRules: { id: string; label: string; desc: string }[] = [
  { id: 'rule-whitespace', label: '空白压缩', desc: '删除多余空格/换行' },
  { id: 'rule-deduplicate', label: '去重', desc: '合并重复句子' },
  { id: 'rule-system-trim', label: 'System 裁剪', desc: '裁减 System Prompt 长度' },
  { id: 'rule-history-compress', label: '历史压缩', desc: '截断较早对话历史' }
]

const modeOptions = [
  { value: 'conservative', label: '保守（改动最小）' },
  { value: 'balanced', label: '均衡（推荐）' },
  { value: 'aggressive', label: '激进（最大压缩）' }
]

// 从服务器配置回填表单（后端可能省略了零值字段）
function applyServerConfig(cfg: PromptRuleConfig): void {
  Object.assign(form, {
    enabled_rules: cfg.enabled_rules ?? [],
    optimize_system: cfg.optimize_system ?? false,
    remove_system_examples: cfg.remove_system_examples ?? false,
    compress_history: cfg.compress_history ?? false,
    keep_recent_messages: cfg.keep_recent_messages ?? 6,
    history_max_runes: cfg.history_max_runes ?? 400,
    history_max_line_runes: cfg.history_max_line_runes ?? 160,
    protected_keywords: cfg.protected_keywords ?? [],
    system_whitelist_keywords: cfg.system_whitelist_keywords ?? [],
    system_blacklist_keywords: cfg.system_blacklist_keywords ?? [],
    min_size_ratio: cfg.min_size_ratio ?? 0.6,
    min_savings_tokens: cfg.min_savings_tokens ?? 0,
    intelligent_optimize: cfg.intelligent_optimize ?? false,
    intelligent_mode: cfg.intelligent_mode ?? 'balanced',
    intelligent_trigger_tokens: cfg.intelligent_trigger_tokens ?? 500,
    intelligent_max_input_tokens: cfg.intelligent_max_input_tokens ?? 12000,
    intelligent_max_output_tokens: cfg.intelligent_max_output_tokens ?? 6000,
    intelligent_timeout_ms: cfg.intelligent_timeout_ms ?? 15000,
    intelligent_temp: cfg.intelligent_temp ?? 0.1,
    intelligent_model_hint: cfg.intelligent_model_hint ?? ''
  })
}

// 收集要提交的后端结构（零值不省略；后端会校验并补齐）
function collectPayload(): PromptRuleConfig {
  return {
    ...form,
    version: rules.value?.version || '',
    min_size_ratio: Number(form.min_size_ratio),
    intelligent_temp: Number(form.intelligent_temp),
    enabled_rules: form.enabled_rules.length ? form.enabled_rules : []
  }
}

async function load(): Promise<void> {
  loading.value = true
  errorMsg.value = ''
  try {
    rules.value = await api.fetchRules()
    applyServerConfig(rules.value)
    savedVersion.value = rules.value.version || ''
  } catch {
    errorMsg.value = '加载失败'
  } finally {
    loading.value = false
  }
}

async function save(): Promise<void> {
  saving.value = true
  errorMsg.value = ''
  try {
    const saved = await api.updateRules(collectPayload())
    rules.value = saved
    savedVersion.value = saved.version || ''
    ElMessage.success('已保存')
  } catch (e: any) {
    errorMsg.value = e?.message || '保存失败'
  } finally {
    saving.value = false
  }
}

// 关键词输入辅助
function pushKeyword(arr: string[], input: string): void {
  const k = input.trim()
  if (k && !arr.includes(k)) arr.push(k)
}
function removeKeyword(arr: string[], k: string): void {
  const i = arr.indexOf(k)
  if (i >= 0) arr.splice(i, 1)
}

// 规则开关：勾选某条规则加入 enabled_rules；空数组=全部开启
function toggleRule(id: string, on: boolean): void {
  if (on) {
    if (!form.enabled_rules.includes(id)) form.enabled_rules.push(id)
  } else {
    form.enabled_rules = form.enabled_rules.filter((x) => x !== id)
  }
}

const allRulesOn = computed(() => form.enabled_rules.length === 0)

onMounted(load)
</script>

<template>
  <div class="mf-page" v-loading="loading">
    <PageHeader title="Prompt 优化规则" description="按租户隔离的全局规则配置；修改即时生效，作用于后续所有优化请求">
      <template #actions>
        <el-button type="primary" :loading="saving" :disabled="!canWrite" @click="save">保存规则</el-button>
        <el-button :disabled="saving" @click="load">重新加载</el-button>
      </template>
    </PageHeader>

    <el-alert
      v-if="errorMsg"
      type="error"
      :closable="false"
      show-icon
      :title="errorMsg"
      style="margin-bottom: 16px"
    />

    <el-alert
      v-if="rules?.version"
      type="info"
      :closable="false"
      style="margin-bottom: 16px"
    >
      当前版本：
      <el-tag size="small" effect="plain">{{ savedVersion }}</el-tag>
      <span v-if="rules.updated_at" style="margin-left: 12px; color: #909399; font-size: 12px">
        上次保存：{{ rules.updated_at }}
      </span>
    </el-alert>

    <el-row :gutter="16">
      <el-col :span="14">
        <el-card style="margin-bottom: 16px">
          <template #header>规则开关</template>
          <el-checkbox v-model="allRulesOn" :true-label="true" :false-label="false"
                       disabled style="margin-bottom: 12px">
            启用全部内置规则（当前生效）
          </el-checkbox>
          <div>
            <el-checkbox v-for="r in builtinRules" :key="r.id"
                         :model-value="allRulesOn || form.enabled_rules.includes(r.id)"
                         :disabled="allRulesOn"
                         @change="(v: boolean) => toggleRule(r.id, v)"
                         style="display: block; margin: 6px 0">
              <strong>{{ r.label }}</strong>
              <el-text size="small" type="info" style="margin-left: 8px">{{ r.desc }}</el-text>
            </el-checkbox>
          </div>

          <el-divider />

          <div class="form-row">
            <el-form-item label="裁剪 System Prompt">
              <el-switch v-model="form.optimize_system" />
            </el-form-item>
            <el-form-item label="允许删除 System 中的示例代码块">
              <el-switch v-model="form.remove_system_examples" />
            </el-form-item>
            <el-form-item label="压缩较早历史消息">
              <el-switch v-model="form.compress_history" />
            </el-form-item>
          </div>

          <div v-if="form.compress_history" class="form-row">
            <el-form-item label="保留最近消息条数">
              <el-input-number v-model="form.keep_recent_messages" :min="2" :max="100" size="small" />
            </el-form-item>
            <el-form-item label="单条最大字符数">
              <el-input-number v-model="form.history_max_runes" :min="64" :step="32" size="small" />
            </el-form-item>
            <el-form-item label="单行最大字符数">
              <el-input-number v-model="form.history_max_line_runes" :min="16" :step="16" size="small" />
            </el-form-item>
          </div>

          <el-divider />

          <div class="form-row">
            <el-form-item label="最小保留比例（低于此比例视为过度压缩，触发回滚）">
              <el-slider v-model="form.min_size_ratio" :min="0.2" :max="1" :step="0.05"
           :format-tooltip="(v: number) => `${(v * 100).toFixed(0)}%`" style="width: 360px" />
            </el-form-item>
            <el-form-item label="最小节省 Token 数（低于则放弃优化）">
              <el-input-number v-model="form.min_savings_tokens" :min="0" :step="10" size="small" />
            </el-form-item>
          </div>
        </el-card>

        <el-card>
          <template #header>关键词保护与黑白名单</template>
          <el-form-item label="保护关键词（命中则绝不删除或改写）">
            <el-tag v-for="k in form.protected_keywords" :key="k" closable size="small"
                    style="margin: 2px" @close="removeKeyword(form.protected_keywords, k)">
              {{ k }}
            </el-tag>
            <el-input size="small" placeholder="输入后回车添加" style="width: 240px; margin-left: 8px"
                      @keyup.enter="(e: KeyboardEvent) => { pushKeyword(form.protected_keywords, (e.target as HTMLInputElement).value); (e.target as HTMLInputElement).value = '' }" />
          </el-form-item>
          <el-form-item label="System 白名单关键词（命中行永不删除）">
            <el-tag v-for="k in form.system_whitelist_keywords" :key="k" closable size="small"
                    style="margin: 2px" @close="removeKeyword(form.system_whitelist_keywords, k)">
              {{ k }}
            </el-tag>
            <el-input size="small" placeholder="输入后回车添加" style="width: 240px; margin-left: 8px"
                      @keyup.enter="(e: KeyboardEvent) => { pushKeyword(form.system_whitelist_keywords, (e.target as HTMLInputElement).value); (e.target as HTMLInputElement).value = '' }" />
          </el-form-item>
          <el-form-item label="System 黑名单关键词（命中行且不含保护片段则删除）">
            <el-tag v-for="k in form.system_blacklist_keywords" :key="k" closable size="small"
                    style="margin: 2px" @close="removeKeyword(form.system_blacklist_keywords, k)">
              {{ k }}
            </el-tag>
            <el-input size="small" placeholder="输入后回车添加" style="width: 240px; margin-left: 8px"
                      @keyup.enter="(e: KeyboardEvent) => { pushKeyword(form.system_blacklist_keywords, (e.target as HTMLInputElement).value); (e.target as HTMLInputElement).value = '' }" />
          </el-form-item>
        </el-card>
      </el-col>

      <el-col :span="10">
        <el-card style="margin-bottom: 16px">
          <template #header>
            智能优化
            <el-switch v-model="form.intelligent_optimize" size="small" style="float: right; margin-right: 16px" />
            <el-text size="small" type="info" style="float: right">（会调用模型执行改写）</el-text>
          </template>

          <el-form label-width="180px" size="small" :disabled="!form.intelligent_optimize">
            <el-form-item label="模式">
              <el-select v-model="form.intelligent_mode" style="width: 100%">
                <el-option v-for="o in modeOptions" :key="o.value" :label="o.label" :value="o.value" />
              </el-select>
            </el-form-item>
            <el-form-item label="触发 Token 阈值">
              <el-input-number v-model="form.intelligent_trigger_tokens" :min="100" :step="100" style="width: 100%" />
              <div class="hint">Prompt 超过此阈值才启用智能优化，否则纯规则处理</div>
            </el-form-item>
            <el-form-item label="输入上限 Token">
              <el-input-number v-model="form.intelligent_max_input_tokens" :min="256" :step="1000" style="width: 100%" />
            </el-form-item>
            <el-form-item label="输出上限 Token">
              <el-input-number v-model="form.intelligent_max_output_tokens" :min="256" :step="1000" style="width: 100%" />
            </el-form-item>
            <el-form-item label="超时 (ms)">
              <el-input-number v-model="form.intelligent_timeout_ms" :min="1000" :step="1000" style="width: 100%" />
            </el-form-item>
            <el-form-item label="Temperature">
              <el-slider v-model="form.intelligent_temp" :min="0" :max="2" :step="0.05" :show-input="true" />
            </el-form-item>
            <el-form-item label="优化模型（留空则自动选择）">
              <el-input v-model="form.intelligent_model_hint" placeholder="例如 doubao-seed-2-1-pro-260915" />
            </el-form-item>
          </el-form>
        </el-card>

        <el-card>
          <template #header>说明</template>
          <ul class="rule-hints">
            <li>所有配置按租户隔离；平台管理员可通过租户切换管理其他租户的规则</li>
            <li><code>EnabledRules</code> 为空表示全部内置规则开启；取消勾选即为局部禁用</li>
            <li><code>MinSizeRatio</code> 越接近 1 越保守（0.2 允许最大压缩）；过度压缩会触发回滚</li>
            <li>智能优化失败会自动回退到规则结果，不会丢失原始内容</li>
            <li>保存即生效，无需重启；<router-link to="/prompt/playground">优化演练页</router-link>可直接验证效果</li>
          </ul>
        </el-card>
      </el-col>
    </el-row>
  </div>
</template>

<style scoped>
.form-row {
  display: flex;
  gap: 24px;
  flex-wrap: wrap;
  margin-bottom: 12px;
}
.hint {
  font-size: 12px;
  color: #909399;
  margin-top: 4px;
}
.rule-hints {
  padding-left: 18px;
  font-size: 13px;
  color: #606266;
  line-height: 1.8;
}
.rule-hints code {
  font-family: 'JetBrains Mono', Consolas, monospace;
  background: #f5f7fa;
  padding: 1px 4px;
  border-radius: 3px;
}
</style>
