<script setup lang="ts">
import { useAuthStore } from '@/stores/auth'
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { ElMessage, ElMessageBox, type FormInstance } from 'element-plus'
import PageHeader from '@/components/common/PageHeader.vue'
import StatusBadge from '@/components/common/StatusBadge.vue'
import ModelTag from '@/components/common/ModelTag.vue'
import CostAmount from '@/components/common/CostAmount.vue'
import * as modelsApi from '@/api/modules/models'
import * as providersApi from '@/api/modules/providers'
import { usePager } from '@/composables/usePager'
import type { AdminModel, ModelPrice, Provider } from '@/types/api'

const auth = useAuthStore()
const canWrite = auth.can('model:write')
const canDelete = auth.can('model:delete')

const loading = ref(false)
const models = ref<AdminModel[]>([])
const providers = ref<Provider[]>([])

const dialogVisible = ref(false)
const editingId = ref<string | null>(null)
const formRef = ref<FormInstance>()
const form = reactive({
  provider_id: '',
  external_model_id: '',
  display_name: '',
  context_window: 4096,
  capabilities: [] as string[],
  model_type: 'chat',
  enabled: true
})

const capOptions = [
  'supports_code',
  'supports_json_output',
  'supports_tools',
  'supports_images',
  'supports_reasoning'
]

// 价格抽屉
const priceDrawer = ref(false)
const priceModel = ref<AdminModel | null>(null)
const prices = ref<ModelPrice[]>([])
type PriceUnit = '1k' | '1m'
const priceUnit = ref<PriceUnit>('1m')
const newPrice = reactive({ input: 0, output: 0, cached: 0 })
const cachedEnabled = ref(false)

// 内部价格始终按每 1K 存储；界面按所选单位展示/录入。
const unitFactor = (u: PriceUnit): number => (u === '1m' ? 1000 : 1)
const priceDigits = computed(() => (priceUnit.value === '1m' ? 3 : 6))

function displayPrice(per1k?: number): number | undefined {
  if (per1k === undefined || per1k === null) return undefined
  return Number((per1k * unitFactor(priceUnit.value)).toFixed(priceDigits.value + 2))
}

// 单位切换时保持实际价格不变，只换算显示数值。
watch(priceUnit, (next, prev) => {
  const ratio = unitFactor(next) / unitFactor(prev)
  newPrice.input = Number((newPrice.input * ratio).toFixed(priceDigits.value + 2))
  newPrice.output = Number((newPrice.output * ratio).toFixed(priceDigits.value + 2))
  newPrice.cached = Number((newPrice.cached * ratio).toFixed(priceDigits.value + 2))
}, { flush: 'sync' })

// 同步对话框
const syncVisible = ref(false)
const syncProviderId = ref('')

async function loadProviders(): Promise<void> {
  providers.value = await providersApi.listProviders()
}

// 筛选与多选
const filter = reactive({ provider_id: '', keyword: '', showDeleted: false })
const selected = ref<AdminModel[]>([])
const batchDeleting = ref(false)

const { page, size, total, reload, load } = usePager(async (limit, offset) => {
  loading.value = true
  try {
    const f = {
      providerId: filter.provider_id || undefined,
      keyword: filter.keyword.trim() || undefined,
      includeDeleted: filter.showDeleted
    }
    // P2-3: 一次请求同时拿到当前页数据与总数。
    const paged = await modelsApi.listModelsPaged({ ...f, limit, offset })
    models.value = paged.items
    return paged.total
  } finally {
    loading.value = false
  }
})

function search(): void {
  reload()
}

function onSelectionChange(rows: AdminModel[]): void {
  selected.value = rows
}

async function batchDelete(): Promise<void> {
  const ids = selected.value.map((m) => m.id)
  if (!ids.length) return
  const names = selected.value.slice(0, 5).map((m) => m.display_name).join('、')
  try {
    await ElMessageBox.confirm(
      `删除选中的 ${ids.length} 个模型（${names}${ids.length > 5 ? '…' : ''}）？有历史用量的模型会被归档（保留记录、停止调用），可在列表中恢复。`,
      '批量删除模型',
      { type: 'warning', confirmButtonText: '删除', confirmButtonClass: 'el-button--danger' }
    )
  } catch {
    return
  }
  batchDeleting.value = true
  try {
    const res = await modelsApi.batchDeleteModels(ids)
    const parts = [`硬删除 ${res.deleted}`, `归档 ${res.archived}`]
    if (res.failed.length) {
      ElMessage.warning(`${parts.join('，')}，${res.failed.length} 个失败：${res.failed[0].reason}`)
    } else {
      ElMessage.success(`已处理 ${ids.length} 个模型（${parts.join('，')}）`)
    }
    selected.value = []
    await load()
  } catch {
    /* 拦截器已提示 */
  } finally {
    batchDeleting.value = false
  }
}

function openCreate(): void {
  editingId.value = null
  Object.assign(form, {
    provider_id: providers.value[0]?.id || '',
    external_model_id: '',
    display_name: '',
    context_window: 4096,
    capabilities: [],
    model_type: 'chat',
    enabled: true
  })
  dialogVisible.value = true
}

function openEdit(m: AdminModel): void {
  editingId.value = m.id
  Object.assign(form, {
    provider_id: m.provider_id,
    external_model_id: m.external_model_id,
    display_name: m.display_name,
    context_window: m.context_window,
    capabilities: [...m.capabilities],
    model_type: m.model_type,
    enabled: m.enabled
  })
  dialogVisible.value = true
}

async function save(): Promise<void> {
  if (!form.provider_id || !form.external_model_id || !form.display_name) {
    ElMessage.warning('Provider、外部模型 ID 与展示名为必填')
    return
  }
  if (editingId.value) {
    await modelsApi.updateModel(editingId.value, {
      display_name: form.display_name,
      context_window: form.context_window,
      capabilities: form.capabilities,
      enabled: form.enabled
    })
    ElMessage.success('已更新')
  } else {
    await modelsApi.createModel({
      provider_id: form.provider_id,
      external_model_id: form.external_model_id,
      display_name: form.display_name,
      context_window: form.context_window,
      capabilities: form.capabilities,
      model_type: form.model_type,
      enabled: form.enabled
    })
    ElMessage.success('已创建')
  }
  dialogVisible.value = false
  await load()
}

async function onDelete(m: AdminModel): Promise<void> {
  try {
    await ElMessageBox.confirm(
      `删除模型「${m.display_name}」？若已有用量/决策记录，会自动归档（保留历史、停止调用），之后可恢复。`,
      '确认删除',
      { type: 'warning' }
    )
  } catch {
    return
  }
  try {
    const res = await modelsApi.deleteModel(m.id)
    if (res.status === 'archived') {
      ElMessage.info('模型已归档：历史记录保留，数据面不再调用；勾选“显示已归档”可恢复')
    } else {
      ElMessage.success('已删除')
    }
  } catch {
    /* 拦截器已提示 */
  }
  await load()
}

async function onRestore(m: AdminModel): Promise<void> {
  try {
    await ElMessageBox.confirm(`恢复模型「${m.display_name}」并重新启用？`, '恢复归档模型', { type: 'info' })
  } catch {
    return
  }
  try {
    await modelsApi.restoreModel(m.id)
    ElMessage.success('已恢复并启用')
  } catch {
    /* 拦截器已提示 */
  }
  await load()
}

async function openPrices(m: AdminModel): Promise<void> {
  priceModel.value = m
  priceUnit.value = '1m'
  newPrice.input = displayPrice(m.input_price_per_1k) ?? 0
  newPrice.output = displayPrice(m.output_price_per_1k) ?? 0
  newPrice.cached = displayPrice(m.cached_price_per_1k) ?? 0
  cachedEnabled.value = m.cached_price_per_1k !== undefined
  prices.value = await modelsApi.listPrices(m.id)
  priceDrawer.value = true
}

async function addPrice(): Promise<void> {
  if (!priceModel.value) return
  const payload: modelsApi.PricePayload = {
    price_unit: priceUnit.value,
    input_price_per_1k: newPrice.input,
    output_price_per_1k: newPrice.output
  }
  if (cachedEnabled.value) payload.cached_price_per_1k = newPrice.cached
  await modelsApi.createPrice(priceModel.value.id, payload)
  ElMessage.success('新价格版本已生效')
  prices.value = await modelsApi.listPrices(priceModel.value.id)
  await load()
}

async function doSync(): Promise<void> {
  if (!syncProviderId.value) {
    ElMessage.warning('请选择 Provider')
    return
  }
  const res = await modelsApi.syncModels(syncProviderId.value)
  ElMessage.success(`同步完成：新增 ${res.created}，已存在 ${res.existed}`)
  syncVisible.value = false
  await load()
}

onMounted(async () => {
  await loadProviders()
  await load()
})
</script>

<template>
  <div class="mf-page">
    <PageHeader title="模型管理" description="model_registry 注册表；能力标签用于 AUTO 路由硬过滤">
      <template #actions>
        <el-button
          v-if="canDelete && selected.length"
          type="danger"
          plain
          :loading="batchDeleting"
          @click="batchDelete"
        >
          批量删除（{{ selected.length }}）
        </el-button>
        <el-button v-if="canWrite" @click="syncVisible = true">从 Provider 同步</el-button>
        <el-button v-if="canWrite" type="primary" @click="openCreate">新增模型</el-button>
      </template>
    </PageHeader>

    <el-card style="margin-bottom: 16px">
      <el-form inline @submit.prevent>
        <el-form-item label="Provider">
          <el-select v-model="filter.provider_id" clearable placeholder="全部" style="width: 220px" @change="search">
            <el-option v-for="p in providers" :key="p.id" :label="p.name" :value="p.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="名称">
          <el-input
            v-model="filter.keyword"
            clearable
            placeholder="展示名 / 外部 ID 模糊搜索"
            style="width: 260px"
            @keyup.enter="search"
            @clear="search"
          />
        </el-form-item>
        <el-form-item label="已归档">
          <el-checkbox v-model="filter.showDeleted" @change="search">显示</el-checkbox>
        </el-form-item>
        <el-button type="primary" @click="search">查询</el-button>
      </el-form>
    </el-card>

    <el-card>
      <el-table v-loading="loading" :data="models" @selection-change="onSelectionChange">
        <el-table-column type="selection" width="44" />
        <el-table-column label="模型" min-width="220">
          <template #default="{ row }"><ModelTag :name="row.display_name" :capabilities="row.capabilities" /></template>
        </el-table-column>
        <el-table-column label="Provider" min-width="140">
          <template #default="{ row }">{{ row.provider_name }}</template>
        </el-table-column>
        <el-table-column prop="external_model_id" label="外部 ID" min-width="140" show-overflow-tooltip />
        <el-table-column label="上下文" width="100" align="right">
          <template #default="{ row }">{{ row.context_window.toLocaleString() }}</template>
        </el-table-column>
        <el-table-column :label="`价格 in/out (每 ${priceUnit === '1m' ? 'M' : 'K'})`" width="200">
          <template #default="{ row }">
            <span v-if="row.input_price_per_1k !== undefined">
              <CostAmount :value="displayPrice(row.input_price_per_1k)" :digits="3" /> /
              <CostAmount :value="displayPrice(row.output_price_per_1k)" :digits="3" />
              <span v-if="row.cached_price_per_1k !== undefined" class="cache-note">
                · 缓存 <CostAmount :value="displayPrice(row.cached_price_per_1k)" :digits="3" />
              </span>
            </span>
            <el-text v-else type="warning" size="small">未配置</el-text>
          </template>
        </el-table-column>
        <el-table-column label="状态" width="100">
          <template #default="{ row }">
            <el-tag v-if="row.deleted_at" type="info" size="small">已归档</el-tag>
            <StatusBadge v-else :status="row.status" />
          </template>
        </el-table-column>
        <el-table-column label="启用" width="80">
          <template #default="{ row }">
            <el-tag :type="row.enabled ? 'success' : 'info'" size="small">{{ row.enabled ? '是' : '否' }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="260" fixed="right">
          <template #default="{ row }">
            <el-button size="small" @click="openPrices(row)">价格</el-button>
            <el-button v-if="canWrite" size="small" type="primary" plain @click="openEdit(row)">编辑</el-button>
            <el-button v-if="canDelete && row.deleted_at" size="small" type="success" plain @click="onRestore(row)">恢复</el-button>
            <el-button v-else-if="canDelete" size="small" type="danger" plain @click="onDelete(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
      <el-pagination
        style="margin-top: 14px; justify-content: flex-end"
        background
        layout="total, sizes, prev, pager, next, jumper"
        :total="total"
        :page-sizes="[20, 50, 100]"
        v-model:current-page="page"
        v-model:page-size="size"
        @current-change="load"
        @size-change="reload"
      />
    </el-card>

    <el-dialog v-model="dialogVisible" :title="editingId ? '编辑模型' : '新增模型'" width="540px">
      <el-form :model="form" label-width="110px">
        <el-form-item label="Provider" required>
          <el-select v-model="form.provider_id" :disabled="!!editingId" style="width: 100%">
            <el-option v-for="p in providers" :key="p.id" :label="`${p.name} (${p.provider_type})`" :value="p.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="外部模型 ID" required>
          <el-input v-model="form.external_model_id" :disabled="!!editingId" placeholder="例如 gpt-4o-mini 或 qwen3.5:9b" />
        </el-form-item>
        <el-form-item label="展示名" required>
          <el-input v-model="form.display_name" />
        </el-form-item>
        <el-form-item label="上下文窗口">
          <el-input-number v-model="form.context_window" :min="512" :max="4000000" :step="1024" />
        </el-form-item>
        <el-form-item label="能力标签">
          <el-select v-model="form.capabilities" multiple filterable allow-create style="width: 100%"
                     placeholder="用于 AUTO 路由能力过滤">
            <el-option v-for="c in capOptions" :key="c" :label="c" :value="c" />
          </el-select>
        </el-form-item>
        <el-form-item label="类型">
          <el-select v-model="form.model_type" :disabled="!!editingId" style="width: 160px">
            <el-option label="chat" value="chat" />
            <el-option label="embedding" value="embedding" />
            <el-option label="image" value="image" />
          </el-select>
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

    <el-drawer v-model="priceDrawer" :title="`价格版本：${priceModel?.display_name || ''}`" size="520px">
      <el-alert type="info" :closable="false" show-icon style="margin-bottom: 12px">
        <template #title>
          厂商报价多为「每 1M tokens」，选择单位后直接填写即可，系统自动换算为内部每 1K 口径。
          币种沿用供应商结算币种（默认 USD）。
        </template>
      </el-alert>
      <el-form label-width="100px">
        <el-form-item label="报价单位">
          <el-radio-group v-model="priceUnit">
            <el-radio-button value="1m">每 1M tokens</el-radio-button>
            <el-radio-button value="1k">每 1K tokens</el-radio-button>
          </el-radio-group>
        </el-form-item>
        <el-form-item :label="`输入 / 1${priceUnit === '1m' ? 'M' : 'K'}`">
          <el-input-number v-model="newPrice.input" :min="0" :step="priceUnit === '1m' ? 1 : 0.001"
                           :precision="priceDigits" size="small" />
        </el-form-item>
        <el-form-item :label="`输出 / 1${priceUnit === '1m' ? 'M' : 'K'}`">
          <el-input-number v-model="newPrice.output" :min="0" :step="priceUnit === '1m' ? 1 : 0.001"
                           :precision="priceDigits" size="small" />
        </el-form-item>
        <el-form-item label="缓存命中价">
          <el-switch v-model="cachedEnabled" />
          <span class="field-hint">关闭时按普通输入价计费；开启后可填 0 表示缓存命中免费</span>
        </el-form-item>
        <el-form-item v-if="cachedEnabled" :label="`缓存 / 1${priceUnit === '1m' ? 'M' : 'K'}`">
          <el-input-number v-model="newPrice.cached" :min="0" :step="priceUnit === '1m' ? 0.1 : 0.0001"
                           :precision="priceDigits" size="small" />
        </el-form-item>
        <el-form-item>
          <el-button v-if="canWrite" type="primary" size="small" @click="addPrice">新增版本</el-button>
        </el-form-item>
      </el-form>
      <el-table :data="prices" size="small">
        <el-table-column prop="version" label="版本" width="62" />
        <el-table-column :label="`输入 / 1${priceUnit === '1m' ? 'M' : 'K'}`">
          <template #default="{ row }"><CostAmount :value="displayPrice(row.input_price_per_1k)" :digits="priceDigits" /></template>
        </el-table-column>
        <el-table-column :label="`输出 / 1${priceUnit === '1m' ? 'M' : 'K'}`">
          <template #default="{ row }"><CostAmount :value="displayPrice(row.output_price_per_1k)" :digits="priceDigits" /></template>
        </el-table-column>
        <el-table-column :label="`缓存 / 1${priceUnit === '1m' ? 'M' : 'K'}`">
          <template #default="{ row }">
            <CostAmount v-if="row.cached_price_per_1k !== undefined" :value="displayPrice(row.cached_price_per_1k)" :digits="priceDigits" />
            <span v-else class="field-hint">跟随输入价</span>
          </template>
        </el-table-column>
        <el-table-column prop="effective_from" label="生效于" min-width="140" />
      </el-table>
    </el-drawer>

    <el-dialog v-model="syncVisible" title="从 Provider 同步模型" width="420px">
      <el-select v-model="syncProviderId" placeholder="选择 Provider（需可达）" style="width: 100%">
        <el-option v-for="p in providers" :key="p.id" :label="`${p.name} (${p.provider_type})`" :value="p.id" />
      </el-select>
      <p class="hint">同步进来的模型默认停用，请确认能力与价格后再启用。</p>
      <template #footer>
        <el-button @click="syncVisible = false">取消</el-button>
        <el-button type="primary" @click="doSync">开始同步</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<style scoped>
.hint,
.field-hint {
  font-size: 12px;
  color: #909399;
  margin: 8px 0 0;
}

.field-hint {
  margin: 0 0 0 8px;
}

.cache-note {
  font-size: 12px;
  color: #909399;
  white-space: nowrap;
}
</style>
