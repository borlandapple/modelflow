<script setup lang="ts">
import { useAuthStore } from '@/stores/auth'
import { computed, onMounted, reactive, ref } from 'vue'
import dayjs from 'dayjs'
import { ElMessage } from 'element-plus'
import PageHeader from '@/components/common/PageHeader.vue'
import DiffView from '@/components/common/DiffView.vue'
import TokenNumber from '@/components/common/TokenNumber.vue'
import CostAmount from '@/components/common/CostAmount.vue'
import * as api from '@/api/modules/prompts'
import { listModels } from '@/api/modules/models'
import type { AdminModel, OptimizedPrompt } from '@/types/api'

const auth = useAuthStore()
const canWrite = auth.can('prompt:write')

const inputText = ref(`你是一位资深技术文档工程师。请阅读以下 API 文档并输出一份总结报告。

接口说明：POST /v1/chat/completions 接收 messages 数组……
接口说明：GET /v1/models 返回可用模型……

要求：报告必须使用 Markdown 格式，包含「概述」「接口清单」「注意事项」三个章节。` + '示例长文本 '.repeat(80))

const form = reactive({
  model_id: '',
  optimizeSystem: true,
  compressHistory: false,
  keepRecent: 6,
  intelligent: false,
  minRatio: 0.2
})

const models = ref<AdminModel[]>([])
const running = ref(false)
const result = ref<OptimizedPrompt | null>(null)

const savingsPct = computed(() =>
  result.value ? (result.value.stats.savings_ratio * 100).toFixed(1) + '%' : '-'
)

async function run(): Promise<void> {
  if (!inputText.value.trim()) {
    ElMessage.warning('请输入待优化的 Prompt')
    return
  }
  running.value = true
  result.value = null
  try {
    result.value = await api.optimize({
      request_id: `playground-${dayjs().format('YYYYMMDDHHmmss')}`,
      model_id: form.model_id || undefined,
      messages: [{ role: 'user', content: inputText.value }],
      options: {
        optimize_system: form.optimizeSystem,
        compress_history: form.compressHistory,
        keep_recent_messages: form.keepRecent,
        intelligent_optimize: form.intelligent,
        min_size_ratio: form.minRatio
      }
    })
    ElMessage.success('优化完成')
  } catch {
    /* 拦截器已提示 */
  } finally {
    running.value = false
  }
}

onMounted(async () => {
  try {
    models.value = (await listModels()).filter((m) => m.enabled)
  } catch {
    /* ignore */
  }
})
</script>

<template>
  <div class="mf-page">
    <PageHeader title="Prompt 优化演练" description="调用 POST /prompts/optimize，真实观察规则引擎（可选智能优化）的输出与节省效果" />

    <el-row :gutter="16">
      <el-col :span="9">
        <el-card>
          <template #header>输入</template>
          <el-input v-model="inputText" type="textarea" :rows="12" />
          <el-form label-width="120px" style="margin-top: 12px">
            <el-form-item label="目标模型">
              <el-select v-model="form.model_id" clearable placeholder="省略则用默认策略" style="width: 100%">
                <el-option v-for="m in models" :key="m.id" :label="m.display_name" :value="m.id" />
              </el-select>
            </el-form-item>
            <el-form-item label="优化 System">
              <el-switch v-model="form.optimizeSystem" />
            </el-form-item>
            <el-form-item label="压缩历史">
              <el-switch v-model="form.compressHistory" />
            </el-form-item>
            <el-form-item label="智能优化">
              <el-switch v-model="form.intelligent" />
            </el-form-item>
            <el-form-item label="最小压缩比">
              <el-input-number v-model="form.minRatio" :min="0" :max="0.9" :step="0.05" size="small" />
            </el-form-item>
          </el-form>
          <el-button v-if="canWrite" type="primary" style="width: 100%" :loading="running" @click="run">
            执行优化
          </el-button>
        </el-card>
      </el-col>

      <el-col :span="15">
        <el-card v-if="!result" style="height: 100%">
          <el-empty description="尚未执行优化" />
        </el-card>
        <template v-else>
          <el-card style="margin-bottom: 12px">
            <el-descriptions :column="4" border size="small">
              <el-descriptions-item label="状态">
                <el-tag :type="result.status === 'succeeded' || result.status === 'applied' ? 'success' : 'warning'" size="small">
                  {{ result.status }}
                </el-tag>
              </el-descriptions-item>
              <el-descriptions-item label="原始 Token"><TokenNumber :value="result.stats.original_tokens" /></el-descriptions-item>
              <el-descriptions-item label="优化后 Token"><TokenNumber :value="result.stats.optimized_tokens" /></el-descriptions-item>
              <el-descriptions-item label="节省">
                <strong style="color: #67c23a">{{ savingsPct }}</strong>
                （<TokenNumber :value="result.stats.tokens_saved" />）
              </el-descriptions-item>
              <el-descriptions-item label="规则版本">{{ result.rule_version }}</el-descriptions-item>
              <el-descriptions-item label="保护片段">{{ result.stats.protected_fragments }}</el-descriptions-item>
              <el-descriptions-item label="耗时">{{ result.duration_ms }} ms</el-descriptions-item>
              <el-descriptions-item label="验证">
                <el-tag size="small" :type="result.validation?.passed ? 'success' : 'info'">
                  {{ result.validation?.passed ? '通过' : (result.rollback_reason ? '回滚' : '未验证') }}
                </el-tag>
              </el-descriptions-item>
            </el-descriptions>
            <el-alert
              v-if="result.rollback_reason"
              type="warning"
              :closable="false"
              :title="`回滚原因：${result.rollback_reason}`"
              style="margin-top: 8px"
            />
          </el-card>

          <el-card>
            <template #header>
              对比视图
              <el-tag size="small" style="margin-left: 8px" type="info">
                毛节省 <CostAmount :value="result.stats.gross_saving ?? 0" />
                · 优化成本 <CostAmount :value="result.stats.optimization_cost ?? 0" />
                · 净收益 <CostAmount :value="result.stats.net_saving ?? 0" />
                <span v-if="result.stats.price_source === 'unpriced'" style="color:#e6a23c">（未定价模型）</span>
              </el-tag>
            </template>
            <DiffView
              :original="result.original_messages"
              :optimized="result.optimized_messages"
              :original-tokens="result.stats.original_tokens"
              :optimized-tokens="result.stats.optimized_tokens"
            />
            <h4 style="margin: 16px 0 8px">规则变更明细</h4>
            <el-table :data="result.changes" size="small">
              <el-table-column prop="rule_id" label="规则" width="160" />
              <el-table-column prop="message_index" label="消息 #" width="80" />
              <el-table-column prop="description" label="说明" min-width="240" />
              <el-table-column label="字符变化" width="160">
                <template #default="{ row }">{{ row.before_chars }} → {{ row.after_chars }}</template>
              </el-table-column>
            </el-table>
          </el-card>
        </template>
      </el-col>
    </el-row>
  </div>
</template>
