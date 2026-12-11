<script setup lang="ts">
import { onMounted, ref } from 'vue'
import dayjs from 'dayjs'
import PageHeader from '@/components/common/PageHeader.vue'
import StatusBadge from '@/components/common/StatusBadge.vue'
import CostAmount from '@/components/common/CostAmount.vue'
import TokenNumber from '@/components/common/TokenNumber.vue'
import RequestLink from '@/components/common/RequestLink.vue'
import * as costApi from '@/api/modules/cost'
import * as providerApi from '@/api/modules/providers'
import * as routingApi from '@/api/modules/routing'
import * as systemApi from '@/api/modules/system'
import { useChart } from '@/composables/useChart'
import type { HealthResult, Provider, RoutingDecision, TrendBucket, UsageSummary } from '@/types/api'

const loading = ref(true)
const summary = ref<UsageSummary | null>(null)
const buckets = ref<TrendBucket[]>([])
const providers = ref<Provider[]>([])
const decisions = ref<RoutingDecision[]>([])
const health = ref<HealthResult | null>(null)
const ready = ref<HealthResult | null>(null)
const granularity = ref<'hour' | 'day'>('hour')

const usageEl = ref<HTMLElement | null>(null)
const costEl = ref<HTMLElement | null>(null)
const usageChart = useChart(usageEl)
const costChart = useChart(costEl)

function renderCharts(): void {
  const labels = buckets.value.map((b) =>
    granularity.value === 'hour' ? dayjs(b.bucket).format('MM-DD HH时') : dayjs(b.bucket).format('MM-DD')
  )
  usageChart.mount({
    title: { text: '调用量趋势', left: 8, top: 4, textStyle: { fontSize: 13 } },
    grid: { left: 50, right: 20, top: 40, bottom: 28 },
    tooltip: { trigger: 'axis' },
    xAxis: { type: 'category', data: labels },
    yAxis: { type: 'value', minInterval: 1 },
    series: [
      {
        name: '请求数',
        type: 'line',
        smooth: true,
        areaStyle: { opacity: 0.12 },
        data: buckets.value.map((b) => b.requests)
      },
      { name: 'Token', type: 'line', smooth: true, data: buckets.value.map((b) => b.total_tokens) }
    ]
  })
  costChart.mount({
    title: { text: '费用趋势 (USD)', left: 8, top: 4, textStyle: { fontSize: 13 } },
    grid: { left: 60, right: 20, top: 40, bottom: 28 },
    tooltip: { trigger: 'axis' },
    xAxis: { type: 'category', data: labels },
    yAxis: { type: 'value' },
    series: [
      {
        name: '费用',
        type: 'bar',
        barMaxWidth: 18,
        itemStyle: { color: '#409eff' },
        data: buckets.value.map((b) => Number(b.total_cost.toFixed(6)))
      }
    ]
  })
}

async function load(): Promise<void> {
  loading.value = true
  try {
    const days = granularity.value === 'hour' ? 3 : 14
    const start = dayjs().subtract(days, 'day').startOf('hour').toISOString()
    const [sum, trend, provs, decs, h, r] = await Promise.all([
      costApi.summarizeCost({ start_time: start }),
      costApi.costTrend(granularity.value, { start_time: start }),
      providerApi.listProviders(),
      routingApi.listDecisions({ limit: 10 }),
      systemApi.fetchHealth(),
      systemApi.fetchReady()
    ])
    summary.value = sum
    buckets.value = trend
    providers.value = provs
    decisions.value = decs
    health.value = h
    ready.value = r
    renderCharts()
  } finally {
    loading.value = false
  }
}

async function switchGranularity(g: 'hour' | 'day'): Promise<void> {
  granularity.value = g
  await load()
}

onMounted(load)
</script>

<template>
  <div class="mf-page" v-loading="loading">
    <PageHeader title="Dashboard" description="近 3 天（小时粒度）/ 14 天（天粒度）运营概览">
      <template #actions>
        <el-radio-group :model-value="granularity" size="small" @change="switchGranularity($event as 'hour' | 'day')">
          <el-radio-button value="hour">按小时</el-radio-button>
          <el-radio-button value="day">按天</el-radio-button>
        </el-radio-group>
        <el-button size="small" @click="load">刷新</el-button>
      </template>
    </PageHeader>

    <div class="mf-stat-cards" v-if="summary">
      <el-card class="mf-stat-card"><div class="value">{{ summary.records }}</div><div class="label">总调用量</div></el-card>
      <el-card class="mf-stat-card"><div class="value"><CostAmount :value="summary.total_cost" /></div><div class="label">总成本</div></el-card>
      <el-card class="mf-stat-card"><div class="value"><TokenNumber :value="summary.total_tokens" /></div><div class="label">总 Token</div></el-card>
      <el-card class="mf-stat-card"><div class="value"><TokenNumber :value="summary.input_tokens" /></div><div class="label">输入 Token</div></el-card>
      <el-card class="mf-stat-card"><div class="value"><TokenNumber :value="summary.output_tokens" /></div><div class="label">输出 Token</div></el-card>
      <el-card class="mf-stat-card">
        <div class="value">
          <el-tag :type="ready?.status === 'ready' || ready?.status === 'ok' ? 'success' : 'warning'" size="large">
            {{ health?.status || '-' }}
          </el-tag>
        </div>
        <div class="label">系统状态（DB: {{ ready?.checks?.database || '-' }}）</div>
      </el-card>
    </div>

    <el-row :gutter="16">
      <el-col :span="12">
        <el-card><div ref="usageEl" class="mf-chart" /></el-card>
      </el-col>
      <el-col :span="12">
        <el-card><div ref="costEl" class="mf-chart" /></el-card>
      </el-col>
    </el-row>

    <el-row :gutter="16" style="margin-top: 16px">
      <el-col :span="10">
        <el-card>
          <template #header>Provider 健康</template>
          <el-table :data="providers" size="small">
            <el-table-column prop="name" label="名称" min-width="120" />
            <el-table-column label="状态" width="100">
              <template #default="{ row }"><StatusBadge :status="row.health_status" /></template>
            </el-table-column>
            <el-table-column label="启用" width="80">
              <template #default="{ row }">
                <el-tag :type="row.enabled ? 'success' : 'info'" size="small">
                  {{ row.enabled ? '是' : '否' }}
                </el-tag>
              </template>
            </el-table-column>
          </el-table>
        </el-card>
      </el-col>
      <el-col :span="14">
        <el-card>
          <template #header>最近路由决策 Top 10</template>
          <el-table :data="decisions" size="small">
            <el-table-column label="决策" width="110">
              <template #default="{ row }"><RequestLink :decision-id="row.id" /></template>
            </el-table-column>
            <el-table-column prop="complexity" label="复杂度" width="90" />
            <el-table-column label="得分" width="80">
              <template #default="{ row }">{{ row.final_score?.toFixed(1) }}</template>
            </el-table-column>
            <el-table-column label="预估成本" width="110">
              <template #default="{ row }"><CostAmount :value="row.estimated_cost" /></template>
            </el-table-column>
            <el-table-column prop="decision_reason" label="依据" min-width="200" show-overflow-tooltip />
            <el-table-column label="时间" width="150">
              <template #default="{ row }">{{ dayjs(row.decided_at).format('MM-DD HH:mm:ss') }}</template>
            </el-table-column>
          </el-table>
        </el-card>
      </el-col>
    </el-row>
  </div>
</template>
