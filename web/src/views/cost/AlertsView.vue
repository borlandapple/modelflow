<script setup lang="ts">
import { useAuthStore } from '@/stores/auth'
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Bell, Plus, Refresh } from '@element-plus/icons-vue'
import PageHeader from '@/components/common/PageHeader.vue'
import * as api from '@/api/modules/alerts'
import type { AlertEvent, AlertRule, AlertRuleKind } from '@/types/api'

const auth = useAuthStore()
const canWrite = auth.can('alert:write')

const loading = ref(false)
const rules = ref<AlertRule[]>([])
const events = ref<AlertEvent[]>([])
const saving = ref(false)
const dialogOpen = ref(false)
const editing = ref(false)

const kindLabel: Record<AlertRuleKind, string> = {
  budget_threshold: '预算阈值',
  cost_spike: '成本突增',
  provider_health: 'Provider 健康',
  cache_hit_anomaly: '缓存命中异常',
  routing_misjudgement: '路由误判率'
}
const kindOptions = Object.entries(kindLabel).map(([value, label]) => ({ value, label }))

const form = reactive({
  id: '', name: '', kind: 'budget_threshold' as AlertRuleKind, threshold: 0.9,
  window_minutes: 60, cooldown_minutes: 60, enabled: true,
  webhooksText: '', note: '', provider_id: '', model_id: ''
})

async function load(): Promise<void> {
  loading.value = true
  try {
    const [r, e] = await Promise.all([
      api.fetchAlertRules(),
      api.fetchAlertEvents({ limit: 50 })
    ])
    rules.value = r.items
    events.value = e.items
  } catch {
    ElMessage.warning('告警数据加载失败（迁移 0048 未应用时属正常）')
  } finally {
    loading.value = false
  }
}

function openCreate(): void {
  editing.value = false
  Object.assign(form, {
    id: '', name: '', kind: 'budget_threshold', threshold: 0.9,
    window_minutes: 60, cooldown_minutes: 60, enabled: true,
    webhooksText: '', note: '', provider_id: '', model_id: ''
  })
  dialogOpen.value = true
}

function openEdit(rule: AlertRule): void {
  editing.value = true
  Object.assign(form, {
    id: rule.id, name: rule.name, kind: rule.kind, threshold: rule.threshold,
    window_minutes: rule.window_minutes, cooldown_minutes: rule.cooldown_minutes,
    enabled: rule.enabled, webhooksText: (rule.webhooks || []).join('\n'),
    note: rule.note || '', provider_id: rule.provider_id || '', model_id: rule.model_id || ''
  })
  dialogOpen.value = true
}

async function save(): Promise<void> {
  if (!form.name) {
    ElMessage.warning('请填写规则名称')
    return
  }
  saving.value = true
  try {
    await api.saveAlertRule({
      id: editing.value ? form.id : undefined,
      name: form.name, kind: form.kind, threshold: form.threshold,
      window_minutes: form.window_minutes, cooldown_minutes: form.cooldown_minutes,
      enabled: form.enabled,
      webhooks: form.webhooksText.split('\n').map((s) => s.trim()).filter(Boolean),
      note: form.note, provider_id: form.provider_id || undefined,
      model_id: form.model_id || undefined
    })
    ElMessage.success('规则已保存')
    dialogOpen.value = false
    await load()
  } catch {
    ElMessage.error('保存失败')
  } finally {
    saving.value = false
  }
}

async function remove(rule: AlertRule): Promise<void> {
  try {
    await ElMessageBox.confirm(`删除规则「${rule.name}」？`, '确认', { type: 'warning' })
    await api.deleteAlertRule(rule.id)
    ElMessage.success('已删除')
    await load()
  } catch { /* 取消 */ }
}

async function evaluateNow(): Promise<void> {
  try {
    const res = await api.evaluateAlertsNow()
    ElMessage.success(`评估完成，触发 ${res.fired} 条告警`)
    await load()
  } catch {
    ElMessage.error('评估失败')
  }
}

function fmtTime(v: string): string {
  return v ? new Date(v).toLocaleString('zh-CN') : '-'
}

function pct(v: number): string {
  return (v * 100).toFixed(1) + '%'
}

onMounted(load)
</script>

<template>
  <div class="alerts-page">
    <PageHeader title="告警中心" subtitle="成本、预算、Provider 健康与路由质量的阈值告警">
      <template #actions>
        <el-button :icon="Refresh" @click="load">刷新</el-button>
        <el-button v-if="canWrite" :icon="Bell" @click="evaluateNow">立即评估</el-button>
        <el-button v-if="canWrite" type="primary" :icon="Plus" @click="openCreate">新建规则</el-button>
      </template>
    </PageHeader>

    <el-alert type="info" :closable="false" show-icon class="tips">
      规则默认由运维播种（预算 90%、Provider 健康、路由误判 15%），可在此修改阈值与 Webhook。
      告警评估器默认关闭，需设置 <code>MOMELFLOW_ALERT_ENABLED=true</code> 并重启 API；
      Webhook 通过 Outbox 交给 Worker 异步投递，失败自动退避重试。
    </el-alert>

    <el-card class="section">
      <template #header>告警规则（{{ rules.length }}）</template>
      <el-table v-loading="loading" :data="rules" stripe size="small">
        <el-table-column label="名称" min-width="160" prop="name" />
        <el-table-column label="类型" width="130">
          <template #default="{ row }">{{ kindLabel[row.kind as AlertRuleKind] || row.kind }}</template>
        </el-table-column>
        <el-table-column label="阈值" width="100">
          <template #default="{ row }">{{ row.threshold }}</template>
        </el-table-column>
        <el-table-column label="窗口/冷却" width="120">
          <template #default="{ row }">{{ row.window_minutes }}/{{ row.cooldown_minutes }} 分</template>
        </el-table-column>
        <el-table-column label="Webhook" width="90">
          <template #default="{ row }">{{ row.webhooks?.length || 0 }} 个</template>
        </el-table-column>
        <el-table-column label="状态" width="80">
          <template #default="{ row }">
            <el-tag :type="row.enabled ? 'success' : 'info'" size="small">{{ row.enabled ? '启用' : '停用' }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="140" fixed="right">
          <template #default="{ row }">
            <el-button v-if="canWrite" link type="primary" size="small" @click="openEdit(row)">编辑</el-button>
            <el-button v-if="canWrite" link type="danger" size="small" @click="remove(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <el-card class="section">
      <template #header>最近告警事件（{{ events.length }}）</template>
      <el-table :data="events" stripe size="small">
        <el-table-column label="级别" width="90">
          <template #default="{ row }">
            <el-tag :type="row.severity === 'critical' ? 'danger' : 'warning'" size="small">
              {{ row.severity === 'critical' ? '严重' : '警告' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="类型" width="130">
          <template #default="{ row }">{{ kindLabel[row.kind as AlertRuleKind] || row.kind }}</template>
        </el-table-column>
        <el-table-column label="说明" min-width="280" prop="message" />
        <el-table-column label="观测值" width="100">
          <template #default="{ row }">{{ pct(row.observed) }}</template>
        </el-table-column>
        <el-table-column label="租户" width="120" prop="tenant_id">
          <template #default="{ row }">{{ row.tenant_id || '系统级' }}</template>
        </el-table-column>
        <el-table-column label="时间" width="170">
          <template #default="{ row }">{{ fmtTime(row.fired_at) }}</template>
        </el-table-column>
      </el-table>
    </el-card>

    <el-dialog v-model="dialogOpen" :title="editing ? '编辑告警规则' : '新建告警规则'" width="560px">
      <el-form label-width="100px">
        <el-form-item label="名称"><el-input v-model="form.name" placeholder="如：预算使用率 95%" /></el-form-item>
        <el-form-item label="类型">
          <el-select v-model="form.kind" style="width: 100%">
            <el-option v-for="o in kindOptions" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item label="阈值">
          <el-input-number v-model="form.threshold" :min="0" :max="1000000" :step="0.05" :precision="4" style="width: 100%" />
          <div class="hint">预算/命中率/误判率为 0-1 小数（如 0.9 = 90%）；成本突增为金额</div>
        </el-form-item>
        <el-form-item label="窗口(分钟)"><el-input-number v-model="form.window_minutes" :min="1" :max="10080" /></el-form-item>
        <el-form-item label="冷却(分钟)"><el-input-number v-model="form.cooldown_minutes" :min="1" :max="10080" /></el-form-item>
        <el-form-item label="Webhook">
          <el-input v-model="form.webhooksText" type="textarea" :rows="3" placeholder="每行一个 URL，留空则只记录不通知" />
        </el-form-item>
        <el-form-item label="Provider ID"><el-input v-model="form.provider_id" placeholder="可选，限定某 Provider" /></el-form-item>
        <el-form-item label="模型 ID"><el-input v-model="form.model_id" placeholder="可选，限定某模型" /></el-form-item>
        <el-form-item label="备注"><el-input v-model="form.note" /></el-form-item>
        <el-form-item label="启用"><el-switch v-model="form.enabled" /></el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialogOpen = false">取消</el-button>
        <el-button v-if="canWrite" type="primary" :loading="saving" @click="save">保存</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<style scoped>
.alerts-page { padding: 0; }
.section { margin-top: 16px; }
.tips { margin-top: 8px; }
.hint { color: #909399; font-size: 12px; margin-top: 4px; }
code { background: #f4f4f5; padding: 1px 4px; border-radius: 3px; }
</style>
