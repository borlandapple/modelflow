<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import PageHeader from '@/components/common/PageHeader.vue'
import * as auditApi from '@/api/modules/audit'
import type { AuditEvent, AuditDetail, AuditStats } from '@/types/api'

const loading = ref(false)
const events = ref<AuditEvent[]>([])
const total = ref(0)
const page = ref(1)
const size = ref(20)
const stats = ref<AuditStats>({})
const detailVisible = ref(false)
const detail = ref<AuditDetail | null>(null)

const filter = reactive({
  event_code: '',
  category: '',
  severity: '',
  result: '',
  search: '',
  range: null as [string, string] | null
})

async function load(): Promise<void> {
  loading.value = true
  try {
    const f: auditApi.AuditFilter = {
      limit: size.value,
      offset: (page.value - 1) * size.value,
      ...(filter.event_code ? { event_code: filter.event_code } : {}),
      ...(filter.category ? { category: filter.category } : {}),
      ...(filter.severity ? { severity: filter.severity } : {}),
      ...(filter.result ? { result: filter.result } : {}),
      ...(filter.search ? { search: filter.search } : {}),
      ...(filter.range?.[0] ? { from: filter.range[0] } : {}),
      ...(filter.range?.[1] ? { to: filter.range[1] } : {})
    }
    const [res, s] = await Promise.all([auditApi.listAuditLogs(f), auditApi.auditStats()])
    events.value = res.items ?? []
    total.value = res.total ?? 0
    stats.value = s ?? {}
  } finally {
    loading.value = false
  }
}

function reload(): void {
  page.value = 1
  void load()
}

async function openDetail(id: string): Promise<void> {
  detailVisible.value = true
  detail.value = null
  try {
    detail.value = await auditApi.getAuditLog(id)
  } catch {
    detail.value = null
  }
}

async function exportCsv(): Promise<void> {
  try {
    const blob = await auditApi.exportAuditLogs({
      ...(filter.range?.[0] ? { from: filter.range[0] } : {}),
      ...(filter.range?.[1] ? { to: filter.range[1] } : {})
    })
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = `modelflow-audit-${new Date().toISOString().slice(0, 10)}.csv`
    a.click()
    URL.revokeObjectURL(url)
  } catch {
    // 导出失败已由 API 层 ElMessage.error 提示，不下载损坏文件
  }
}

const severityColor = (s: string): string =>
  ({ CRITICAL: 'danger', HIGH: 'danger', MEDIUM: 'warning', INFO: 'info', LOW: 'success' } as Record<string, string>)[s] ?? 'info'
const resultColor = (r: string): string =>
  ({ SUCCESS: 'success', FAILED: 'danger', DENIED: 'warning' } as Record<string, string>)[r] ?? 'info'

onMounted(load)
</script>

<template>
  <div class="mf-page" v-loading="loading">
    <PageHeader title="审计日志" description="安全与合规事件查询、完整性校验与导出">
      <template #actions>
        <el-button @click="exportCsv">导出 CSV</el-button>
        <el-button type="primary" @click="reload">刷新</el-button>
      </template>
    </PageHeader>

    <el-card v-if="Object.keys(stats).length" style="margin-bottom: 16px">
      <template #header>近 24 小时事件分布</template>
      <div class="audit-stats">
        <el-tag v-for="(count, code) in stats" :key="code" type="info" style="margin: 0 8px 8px 0">
          {{ code }} · {{ count }}
        </el-tag>
      </div>
    </el-card>

    <el-card>
      <template #header>筛选</template>
      <el-form :inline="true" size="small">
        <el-form-item label="事件码">
          <el-input v-model="filter.event_code" placeholder="如 AUTH_LOGIN_SUCCESS" clearable style="width: 200px" />
        </el-form-item>
        <el-form-item label="分类">
          <el-select v-model="filter.category" clearable placeholder="全部" style="width: 120px">
            <el-option v-for="c in ['AUTH','RBAC','PROVIDER','MODEL','ROUTER','PROMPT','BUDGET','COST','QUALITY','DATA','AUDIT','SYSTEM']" :key="c" :label="c" :value="c" />
          </el-select>
        </el-form-item>
        <el-form-item label="严重度">
          <el-select v-model="filter.severity" clearable placeholder="全部" style="width: 110px">
            <el-option v-for="s in ['CRITICAL','HIGH','MEDIUM','INFO','LOW']" :key="s" :label="s" :value="s" />
          </el-select>
        </el-form-item>
        <el-form-item label="结果">
          <el-select v-model="filter.result" clearable placeholder="全部" style="width: 110px">
            <el-option v-for="r in ['SUCCESS','FAILED','DENIED']" :key="r" :label="r" :value="r" />
          </el-select>
        </el-form-item>
        <el-form-item label="关键字">
          <el-input v-model="filter.search" placeholder="描述/资源" clearable style="width: 160px" />
        </el-form-item>
        <el-form-item label="时间">
          <el-date-picker
            v-model="filter.range"
            type="datetimerange"
            value-format="YYYY-MM-DDTHH:mm:ssZ"
            start-placeholder="开始"
            end-placeholder="结束"
          />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" @click="reload">查询</el-button>
        </el-form-item>
      </el-form>
    </el-card>

    <el-card style="margin-top: 16px">
      <el-table :data="events" size="small" border>
        <el-table-column prop="occurred_at" label="时间" width="170">
          <template #default="{ row }">{{ row.occurred_at?.replace('T', ' ').slice(0, 19) }}</template>
        </el-table-column>
        <el-table-column prop="event_code" label="事件码" min-width="200">
          <template #default="{ row }"><span class="mf-mono">{{ row.event_code }}</span></template>
        </el-table-column>
        <el-table-column prop="category" label="分类" width="100" />
        <el-table-column label="严重度" width="100">
          <template #default="{ row }"><el-tag :type="severityColor(row.severity)" size="small">{{ row.severity }}</el-tag></template>
        </el-table-column>
        <el-table-column label="结果" width="90">
          <template #default="{ row }"><el-tag :type="resultColor(row.result)" size="small">{{ row.result }}</el-tag></template>
        </el-table-column>
        <el-table-column prop="actor_type" label="主体" width="100" />
        <el-table-column prop="actor_email" label="操作者" min-width="150">
          <template #default="{ row }">{{ row.actor_email || row.actor_user_id || row.actor_api_key_id || '-' }}</template>
        </el-table-column>
        <el-table-column prop="description" label="描述" min-width="220" show-overflow-tooltip />
        <el-table-column label="操作" width="80" fixed="right">
          <template #default="{ row }">
            <el-button link type="primary" @click="openDetail(row.id)">详情</el-button>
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

    <el-dialog v-model="detailVisible" title="审计事件详情" width="760px">
      <div v-if="detail">
        <el-descriptions :column="2" border size="small">
          <el-descriptions-item label="事件码">{{ detail.item.event_code }}</el-descriptions-item>
          <el-descriptions-item label="完整性校验">
            <el-tag :type="detail.integrity_valid ? 'success' : 'danger'" size="small">
              {{ detail.integrity_valid ? '有效' : '校验失败' }}
            </el-tag>
          </el-descriptions-item>
          <el-descriptions-item label="分类">{{ detail.item.category }}</el-descriptions-item>
          <el-descriptions-item label="严重度">{{ detail.item.severity }}</el-descriptions-item>
          <el-descriptions-item label="结果">{{ detail.item.result }}</el-descriptions-item>
          <el-descriptions-item label="状态码">{{ detail.item.status_code || '-' }}</el-descriptions-item>
          <el-descriptions-item label="主体类型">{{ detail.item.actor_type }}</el-descriptions-item>
          <el-descriptions-item label="操作者">{{ detail.item.actor_email || detail.item.actor_user_id || '-' }}</el-descriptions-item>
          <el-descriptions-item label="请求 ID">{{ detail.item.request_id || '-' }}</el-descriptions-item>
          <el-descriptions-item label="链路 ID">{{ detail.item.trace_id || '-' }}</el-descriptions-item>
          <el-descriptions-item label="来源 IP">{{ detail.item.source_ip || '-' }}</el-descriptions-item>
          <el-descriptions-item label="发生时间">{{ detail.item.occurred_at }}</el-descriptions-item>
          <el-descriptions-item label="描述" :span="2">{{ detail.item.description || '-' }}</el-descriptions-item>
        </el-descriptions>
        <div style="margin-top: 16px">
          <h4>变更前</h4>
          <pre class="audit-json">{{ detail.item.before_data ? JSON.stringify(detail.item.before_data, null, 2) : '-' }}</pre>
          <h4>变更后</h4>
          <pre class="audit-json">{{ detail.item.after_data ? JSON.stringify(detail.item.after_data, null, 2) : '-' }}</pre>
        </div>
      </div>
      <el-empty v-else description="加载失败" :image-size="60" />
    </el-dialog>
  </div>
</template>

<style scoped>
.audit-stats { line-height: 2; }
.audit-json {
  background: var(--el-fill-color-light);
  padding: 8px;
  border-radius: 4px;
  font-size: 12px;
  max-height: 180px;
  overflow: auto;
  white-space: pre-wrap;
  word-break: break-all;
}
</style>
