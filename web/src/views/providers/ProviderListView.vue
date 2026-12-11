<script setup lang="ts">
import { useAuthStore } from '@/stores/auth'
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox, type FormInstance, type FormRules } from 'element-plus'
import dayjs from 'dayjs'
import PageHeader from '@/components/common/PageHeader.vue'
import StatusBadge from '@/components/common/StatusBadge.vue'
import ProviderTag from '@/components/common/ProviderTag.vue'
import * as api from '@/api/modules/providers'
import type { HealthCheckResult, Provider } from '@/types/api'

const auth = useAuthStore()
const canWrite = auth.can('provider:write')
const canDelete = auth.can('provider:delete')

const loading = ref(false)
const providers = ref<Provider[]>([])

const dialogVisible = ref(false)
const editingId = ref<string | null>(null)
const formRef = ref<FormInstance>()
const form = reactive<api.ProviderPayload>({
  name: '',
  provider_type: 'openai_compatible',
  base_url: '',
  description: '',
  enabled: true,
  api_key: ''
})

const needsApiKey = computed(() => form.provider_type !== 'ollama')

// 火山订阅套餐：官方 OpenAI 兼容端点，选类型即带出；使用套餐专属 API Key。
const planPresets: Record<string, { url: string; name: string; keyHint: string; notice: string }> = {
  volc_agent_plan: {
    url: 'https://ark.cn-beijing.volces.com/api/plan/v3',
    name: '火山 Agent Plan',
    keyHint: '请输入 Agent Plan 套餐专属 API Key（不是方舟平台 Key）',
    notice: '需先订阅对应套餐；模型名可用 ark-code-latest（控制台切换）或套餐支持的模型名。'
  },
  volc_coding_plan: {
    url: 'https://ark.cn-beijing.volces.com/api/coding/v3',
    name: '火山 Coding Plan',
    keyHint: '请输入 Coding Plan 套餐专属 API Key（不是方舟平台 Key）',
    notice: '需先订阅对应套餐；模型名可用 ark-code-latest（控制台切换）或套餐支持的模型名。'
  },
  aliyun_token_plan: {
    url: 'https://token-plan.cn-beijing.maas.aliyuncs.com/compatible-mode/v1',
    name: '阿里云百炼 Token Plan',
    keyHint: '请输入 Token Plan 专属 API Key（sk-sp- 开头；不能混用百炼按量或 Coding Plan Key）',
    notice: 'Key 与 Base URL 必须配套；模型 ID 需在个人版/团队版支持列表内。个人版禁止生产自动化/批量/后台调用，团队版有并发限制，使用前请确认订阅条款。'
  },
  aliyun_coding_plan: {
    url: 'https://coding.dashscope.aliyuncs.com/v1',
    name: '阿里云百炼 Coding Plan',
    keyHint: '请输入 Coding Plan 套餐专属 API Key（sk-sp- 开头；不能混用 Token Plan 或按量 Key）',
    notice: '固定月费订阅，按调用次数抵扣额度。套餐网关通常不提供 /models 列表，请到模型管理页手工新建官方支持的模型 ID（如 qwen3-coder-plus）。'
  },
  aliyun_payg: {
    url: 'https://dashscope.aliyuncs.com/compatible-mode/v1',
    name: '阿里云百炼按量付费',
    keyHint: '请输入百炼 API Key（sk- 开头，需与 Key 所属地域一致）',
    notice: '默认端点为华北2（北京）；新加坡用 dashscope-intl.aliyuncs.com，弗吉尼亚用 dashscope-us.aliyuncs.com，请按 Key 地域填写并按实际用量付费。'
  },
  glm_payg: {
    url: 'https://open.bigmodel.cn/api/paas/v4',
    name: 'GLM 按量付费',
    keyHint: '请输入智谱开放平台标准 API Key',
    notice: '标准 API 按 token 后付费，不消耗 Coding Plan 套餐额度。模型 ID 可用 glm-4.6 / glm-5.3-flash 等（GLM-5.4 标准 API 未全面开放）。'
  },
  glm_coding_plan: {
    url: 'https://open.bigmodel.cn/api/coding/paas/v4',
    name: 'GLM Coding Plan',
    keyHint: '请输入 GLM Coding Plan 套餐专属 API Key（不要混用标准 API Key）',
    notice: '订阅套餐，消耗套餐额度；必须用 /api/coding/paas/v4 端点，不能与标准 API 的 /api/paas/v4 混用。模型 ID 可用 glm-5.4 / glm-5.3 / glm-5.3-flash。Anthropic 客户端走网关 /v1/messages 入口。'
  },
  kimi_payg: {
    url: 'https://api.moonshot.cn/v1',
    name: 'Kimi 按量付费',
    keyHint: '请输入 Kimi API 开放平台标准 API Key',
    notice: '按量计费（账户余额），模型 ID 带 kimi- 前缀，如 kimi-k3.1-pro / kimi-k3。K3 系列 temperature/top_p 固定为 1/0.95，系统会自动移除这些参数。国际站 Key 请把 Base URL 改为 api.moonshot.ai/v1。'
  },
  kimi_coding_plan: {
    url: 'https://api.kimi.com/coding/v1',
    name: 'Kimi Code 会员',
    keyHint: '请输入 Kimi Code 会员订阅发放的专属 API Key（不要混用开放平台按量 Key）',
    notice: '走 Kimi Code 会员订阅额度，与按量 API 相互独立。模型 ID 无 kimi- 前缀，如 k3.1-pro。订阅 Key 与按量 Key 不可互换。'
  },
  minimax_payg: {
    url: 'https://api.minimax.cn/v1',
    name: 'MiniMax 按量付费',
    keyHint: '请输入 MiniMax 开放平台标准 API Key（sk-api- 开头）',
    notice: '按量计费（账户余额），模型 ID 如 MiniMax-M3.1-Flash / MiniMax-M3。M3.1-Flash 强制开启思考，系统会把 thinking:disabled 改写为 adaptive，并使用 max_completion_tokens。国际站 Key 请把 Base URL 改为 api.minimax.io/v1。'
  },
  minimax_m_plan: {
    url: 'https://api.minimax.cn/v1',
    name: 'MiniMax M Plan',
    keyHint: '请输入 M Plan 订阅专属 API Key（sk-cp- 开头，不要混用按量 Key）',
    notice: 'M Plan 订阅（旧 Coding Plan / Token Plan），走订阅额度与积分包；端点主机与按量相同，但 Key 的计费身份不同，不可混用。模型 ID 如 MiniMax-M3.1-Flash。'
  },
  baidu_payg: {
    url: 'https://qianfan.baidubce.com/v2',
    name: '百度千帆按量付费',
    keyHint: '请输入千帆通用 API Key（按量账户余额计费，不要混用订阅 Key）',
    notice: '标准 /v2 端点，按 Token 后付费；模型 ID 如 ernie-5.5-flash-preview / deepseek-v3.2。ERNIE 旗舰与 GLM 系列仅支持开启思考，系统会自动移除不兼容的关闭思考参数。'
  },
  baidu_token_plan: {
    url: 'https://qianfan.baidubce.com/v2/tokenplan/team',
    name: '百度千帆 Token Plan',
    keyHint: '请输入 Token Plan 订阅专属 API Key（不要混用千帆按量 Key）',
    notice: '默认端点为 Token Plan 企业版；个人版 / Token 福利包请把 Base URL 改为 https://qianfan.baidubce.com/v2。订阅 Key 仅可用于条款允许的 AI 工具交互式调用，自动化脚本或应用后端调用前请先确认订阅条款。'
  },
  hunyuan_payg: {
    url: 'https://tokenhub.tencentmaas.com/v1',
    name: '腾讯混元按量付费',
    keyHint: '请输入 TokenHub API Key（按量账户余额计费，不要混用订阅 Key）',
    notice: '广州站按量端点，模型 ID 如 hy4-flash / hy4 / hy3；新加坡站请把 Base URL 改为 https://tokenhub-intl.tencentmaas.com/v1，Key 与站点必须匹配。混元模型支持 thinking:disabled，可避免小 token 预算下空输出。'
  },
  hunyuan_token_plan: {
    url: 'https://tokenhub.tencentmaas.com/plan/v3',
    name: '腾讯混元 Token Plan',
    keyHint: '请输入 Token Plan 订阅专属 Key（sk-tp- 开头；通用与 Hy 套餐共用，不要混用按量 Key）',
    notice: '通用 Token Plan 与 Hy Token Plan 共用同一个 sk-tp- Key，走订阅额度。订阅 Key 仅限条款允许的 AI 工具交互式使用，禁止用于自动化脚本或应用后端批量调用，使用前请确认订阅条款。'
  },
  anthropic_payg: {
    url: 'https://api.anthropic.com/v1',
    name: 'Anthropic 官方 API',
    keyHint: '请输入 Anthropic Console API Key（sk-ant- 开头，按 Token 后付费）',
    notice: '出站使用 Anthropic 原生 Messages 协议（POST /v1/messages + x-api-key + anthropic-version），不是 OpenAI 兼容端点；模型同步走 GET /v1/models，失败时回退到内置 Claude 目录。Anthropic 按美元计费，模型价格请按控制台换算为人民币后录入（可用每 1M 价格单位）。'
  },
  volc_payg: {
    url: 'https://ark.cn-beijing.volces.com/api/v3',
    name: '火山方舟按量付费',
    keyHint: '请输入方舟平台按量 API Key（与 Agent/Coding Plan 订阅 Key 不通用）',
    notice: '标准 /api/v3 端点，按 Token 后付费。默认华北（北京）；其他地域请按控制台提示手填 Base URL。模型 ID 如 doubao-seed-2-1-pro-260915 / doubao-seed-2-0-flash；同步失败时回退到内置豆包目录。'
  },
  siliconflow_payg: {
    url: 'https://api.siliconflow.cn/v1',
    name: '硅基流动按量付费',
    keyHint: '请输入硅基流动平台 API Key（按量账户余额计费）',
    notice: '国产开源模型聚合平台，OpenAI 兼容 /v1 端点。模型 ID 带厂商前缀，如 Qwen/Qwen3-32B / deepseek-ai/DeepSeek-V3 / deepseek-ai/DeepSeek-R1。平台模型众多，模型同步以线上 GET /v1/models 为准，内置目录仅作回退。'
  },
  gemini_payg: {
    url: 'https://generativelanguage.googleapis.com/v1beta/openai',
    name: 'Gemini 按量付费',
    keyHint: '请输入 Google AI Studio API Key（按 Token 后付费）',
    notice: '使用 Gemini 官方 OpenAI 兼容端点（/v1beta/openai），不是原生 generateContent 协议。模型 ID 如 gemini-2.5-pro / gemini-2.5-flash；按美元计费，价格请换算后录入（可用每 1M 单位）。'
  },
  xai_payg: {
    url: 'https://api.x.ai/v1',
    name: 'xAI 按量付费',
    keyHint: '请输入 xAI Console API Key（按 Token 后付费）',
    notice: 'xAI Grok 开放平台 OpenAI 兼容 /v1 端点，模型 ID 如 grok-4 / grok-4-fast-reasoning / grok-3-mini。按美元计费，价格请换算后录入。'
  },
  openrouter_payg: {
    url: 'https://openrouter.ai/api/v1',
    name: 'OpenRouter 按量付费',
    keyHint: '请输入 OpenRouter API Key（按量账户余额计费）',
    notice: '聚合网关，一个 Key 调用数百款模型，模型 ID 带厂商前缀（如 openai/gpt-5 / anthropic/claude-sonnet-5 / deepseek/deepseek-chat）。线上 GET /v1/models 为准，内置目录仅保证离线可用；按美元计费。'
  },
  xiaomi_mimo_payg: {
    url: 'https://api.xiaomimimo.com/v1',
    name: '小米 MiMo 按量付费',
    keyHint: '请输入小米 MiMo 开放平台按量 API Key（sk- 开头；不要混用 Token Plan 的 tp-/ttp- Key）',
    notice: 'OpenAI 兼容 /v1 端点，模型 ID 如 mimo-v2.5-pro / mimo-v2-flash。Token Plan 订阅请把 Base URL 改为 https://token-plan-cn.xiaomimimo.com/v1 并使用订阅专属 Key（额度与按量账户不通用）。'
  }
}
const isPlan = computed(() => !!planPresets[form.provider_type])
const apiKeyHint = computed(() =>
  planPresets[form.provider_type]?.keyHint ||
  (editingId.value ? '留空表示不修改已存密钥' : '仅传输与加密存储，不回显')
)

function onTypeChange(): void {
  const preset = planPresets[form.provider_type]
  if (!preset) {
    form.base_url = ''
    return
  }
  form.base_url = preset.url
  if (!form.name || form.name.startsWith('火山 ') || form.name.startsWith('阿里云 ') || form.name.startsWith('GLM ') || form.name.startsWith('Kimi ') || form.name.startsWith('MiniMax ') || form.name.startsWith('百度千帆 ') || form.name.startsWith('腾讯混元 ') || form.name.startsWith('Anthropic ') || form.name.startsWith('硅基流动 ') || form.name.startsWith('Gemini ') || form.name.startsWith('xAI ') || form.name.startsWith('OpenRouter ') || form.name.startsWith('小米 MiMo ')) {
    form.name = preset.name
  }
}

const rules: FormRules = {
  name: [{ required: true, message: '请输入名称', trigger: 'blur' }],
  base_url: [{ required: true, message: '请输入 Base URL', trigger: 'blur' }]
}

const testResult = ref<HealthCheckResult | null>(null)
const testDialogVisible = ref(false)
const testTarget = ref('')

async function load(): Promise<void> {
  loading.value = true
  try {
    providers.value = await api.listProviders()
  } finally {
    loading.value = false
  }
}

function openCreate(): void {
  editingId.value = null
  Object.assign(form, {
    name: '', provider_type: 'openai_compatible', base_url: '', description: '', enabled: true, api_key: ''
  })
  dialogVisible.value = true
}

function openEdit(p: Provider): void {
  editingId.value = p.id
  Object.assign(form, {
    name: p.name,
    provider_type: p.provider_type,
    base_url: p.base_url,
    description: p.description || '',
    enabled: p.enabled,
    api_key: ''
  })
  dialogVisible.value = true
}

async function save(): Promise<void> {
  const valid = await formRef.value?.validate().catch(() => false)
  if (!valid) return
  const payload: api.ProviderPayload = { ...form }
  if (!payload.api_key) delete payload.api_key
  if (editingId.value) {
    await api.updateProvider(editingId.value, payload)
    ElMessage.success('已更新')
  } else {
    await api.createProvider(payload)
    ElMessage.success('已创建')
  }
  dialogVisible.value = false
  await load()
}

async function onToggle(p: Provider, enabled: boolean): Promise<void> {
  try {
    await api.toggleProvider(p.id, enabled)
    p.enabled = enabled
    ElMessage.success(enabled ? '已启用' : '已停用')
  } catch {
    await load()
  }
}

async function onTest(p: Provider): Promise<void> {
  testTarget.value = p.name
  testResult.value = null
  try {
    testResult.value = await api.testProvider(p.id)
    testDialogVisible.value = true
    await load()
  } catch {
    /* 拦截器已提示 */
  }
}

async function onDelete(p: Provider): Promise<void> {
  try {
    await ElMessageBox.confirm(`删除 Provider「${p.name}」？其下模型引用可能被数据库约束阻止。`, '确认删除', {
      type: 'warning'
    })
  } catch {
    return
  }
  try {
    await api.deleteProvider(p.id)
    ElMessage.success('已删除')
    await load()
  } catch {
    await load()
  }
}

onMounted(load)
</script>

<template>
  <div class="mf-page">
    <PageHeader title="Provider 管理" description="统一模型接入源；API Key 加密存储、只写不回显">
      <template #actions>
        <el-button v-if="canWrite" type="primary" @click="openCreate">新增 Provider</el-button>
      </template>
    </PageHeader>

    <el-card>
      <el-table v-loading="loading" :data="providers" size="default">
        <el-table-column prop="name" label="名称" min-width="150" />
        <el-table-column label="类型" width="170">
          <template #default="{ row }"><ProviderTag :type="row.provider_type" /></template>
        </el-table-column>
        <el-table-column prop="base_url" label="Base URL" min-width="220" show-overflow-tooltip />
        <el-table-column label="健康" width="100">
          <template #default="{ row }"><StatusBadge :status="row.health_status" /></template>
        </el-table-column>
        <el-table-column label="上次检查" width="160">
          <template #default="{ row }">
            {{ row.last_health_check_at ? dayjs(row.last_health_check_at).format('MM-DD HH:mm:ss') : '-' }}
          </template>
        </el-table-column>
        <el-table-column label="启用" width="80">
          <template #default="{ row }">
            <el-switch v-if="canWrite" :model-value="row.enabled" @update:model-value="(v: boolean) => onToggle(row, v)" />
          </template>
        </el-table-column>
        <el-table-column label="操作" width="240" fixed="right">
          <template #default="{ row }">
            <el-button v-if="canWrite" size="small" @click="onTest(row)">连接测试</el-button>
            <el-button v-if="canWrite" size="small" type="primary" plain @click="openEdit(row)">编辑</el-button>
            <el-button v-if="canDelete" size="small" type="danger" plain @click="onDelete(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <el-dialog v-model="dialogVisible" :title="editingId ? '编辑 Provider' : '新增 Provider'" width="520px">
      <el-form ref="formRef" :model="form" :rules="rules" label-width="110px">
        <el-form-item label="名称" prop="name">
          <el-input v-model="form.name" placeholder="例如 DeepSeek 官方" />
        </el-form-item>
        <el-form-item label="类型" prop="provider_type">
          <el-select v-model="form.provider_type" style="width: 100%" @change="onTypeChange">
            <el-option label="OpenAI Compatible" value="openai_compatible" />
            <el-option label="OpenAI" value="openai" />
            <el-option label="DeepSeek" value="deepseek" />
            <el-option label="Ollama（本地）" value="ollama" />
            <el-option label="火山 Agent Plan（订阅套餐）" value="volc_agent_plan" />
            <el-option label="火山 Coding Plan（订阅套餐）" value="volc_coding_plan" />
            <el-option label="阿里云百炼 Token Plan（订阅套餐）" value="aliyun_token_plan" />
            <el-option label="阿里云百炼 Coding Plan（订阅套餐）" value="aliyun_coding_plan" />
            <el-option label="阿里云百炼按量付费" value="aliyun_payg" />
            <el-option label="GLM 按量付费" value="glm_payg" />
            <el-option label="GLM Coding Plan（订阅套餐）" value="glm_coding_plan" />
            <el-option label="Kimi 按量付费" value="kimi_payg" />
            <el-option label="Kimi Code 会员（订阅）" value="kimi_coding_plan" />
            <el-option label="MiniMax 按量付费" value="minimax_payg" />
            <el-option label="MiniMax M Plan（订阅）" value="minimax_m_plan" />
            <el-option label="百度千帆按量付费" value="baidu_payg" />
            <el-option label="百度千帆 Token Plan（订阅）" value="baidu_token_plan" />
            <el-option label="腾讯混元按量付费" value="hunyuan_payg" />
            <el-option label="腾讯混元 Token Plan（订阅）" value="hunyuan_token_plan" />
            <el-option label="Anthropic 官方 API（按量）" value="anthropic_payg" />
            <el-option label="火山方舟按量付费" value="volc_payg" />
            <el-option label="硅基流动按量付费" value="siliconflow_payg" />
            <el-option label="Gemini 按量付费（OpenAI 兼容）" value="gemini_payg" />
            <el-option label="xAI 按量付费" value="xai_payg" />
            <el-option label="OpenRouter 按量付费" value="openrouter_payg" />
            <el-option label="小米 MiMo 按量付费" value="xiaomi_mimo_payg" />
          </el-select>
        </el-form-item>
        <el-form-item label="Base URL" prop="base_url">
          <el-input v-model="form.base_url" :placeholder="isPlan ? planPresets[form.provider_type].url : 'https://api.example.com/v1 或 http://localhost:11434'" />
        </el-form-item>
        <el-form-item v-if="needsApiKey" label="API Key">
          <el-input v-model="form.api_key" type="password" show-password :placeholder="apiKeyHint" />
        </el-form-item>
        <el-form-item v-if="isPlan">
          <el-alert type="info" :closable="false" show-icon
                    :title="planPresets[form.provider_type].notice" />
        </el-form-item>
        <el-form-item label="描述">
          <el-input v-model="form.description" type="textarea" :rows="2" />
        </el-form-item>
        <el-form-item label="启用">
          <el-switch v-model="form.enabled" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" @click="save">保存</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="testDialogVisible" :title="`连接测试：${testTarget}`" width="480px">
      <el-descriptions v-if="testResult" :column="1" border>
        <el-descriptions-item label="状态">
          <StatusBadge :status="testResult.status" />
        </el-descriptions-item>
        <el-descriptions-item label="延迟">{{ testResult.latency_ms }} ms</el-descriptions-item>
        <el-descriptions-item label="时间">{{ dayjs(testResult.checked_at).format('YYYY-MM-DD HH:mm:ss') }}</el-descriptions-item>
        <el-descriptions-item v-if="testResult.error" label="错误">
          <span style="color: #f56c6c">{{ testResult.error }}</span>
        </el-descriptions-item>
        <el-descriptions-item v-if="testResult.available_models?.length" label="可用模型">
          <el-tag v-for="m in testResult.available_models.slice(0, 20)" :key="m" size="small" style="margin: 2px">
            {{ m }}
          </el-tag>
        </el-descriptions-item>
      </el-descriptions>
    </el-dialog>
  </div>
</template>
