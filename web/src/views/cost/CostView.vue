<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import dayjs from 'dayjs'
import PageHeader from '@/components/common/PageHeader.vue'
import CostAmount from '@/components/common/CostAmount.vue'
import * as costApi from '@/api/modules/cost'
import * as providerApi from '@/api/modules/providers'
import type { Provider, TrendBucket, UsageRecord, UsageSummary } from '@/types/api'

const loading = ref(false)
const summary = ref<UsageSummary | null>(null)
const buckets = ref<TrendBucket[]>([])
const perModel = ref<Record<string, { cost: number; records: number; tokens: number }>>({})
const perProvider = ref<Record<string, { cost: number; records: number; tokens: number }>>({})
const providers = ref<Provider[]>([])
const filter = reactive({
  range: null as [string, string] | null,
  granularity: 'day' as 'hour' | 'day',
  providerId: '' as string
})

const providerName = (id: string): string => providers.value.find(p => p.id === id)?.name ?? id

const chartEl = ref<HTMLElement | null>(null)
let chart: echartsChart | null = null

type echartsChart = { setOption: (o: unknown, b?: boolean) => void; dispose: () => void; resize: () => void }

async function load(): Promise<void> {
  loading.value = true
  try {
    // provider_id 由后端 parseFilter 校验为 UUID；空串表示不过滤。
    const f: costApi.UsageFilter = {
      start_time: filter.range?.[0],
      end_time: filter.range?.[1],
      ...(filter.providerId ? { provider_id: filter.providerId } : {})
    }
    const [sum, trend, usage] = await Promise.all([
      costApi.summarizeCost(f),
      costApi.costTrend(filter.granularity, f),
      costApi.listUsage({ ...f, limit: 500 })
    ])
    summary.value = sum
    buckets.value = trend
    const byModel: Record<string, { cost: number; records: number; tokens: number }> = {}
    const byProvider: Record<string, { cost: number; records: number; tokens: number }> = {}
    for (const r of usage as UsageRecord[]) {
      const mk = r.model_id
      byModel[mk] ??= { cost: 0, records: 0, tokens: 0 }
      byModel[mk].cost += r.total_cost
      byModel[mk].records += 1
      byModel[mk].tokens += r.total_tokens
      if (r.provider_id) {
        const pk = r.provider_id
        byProvider[pk] ??= { cost: 0, records: 0, tokens: 0 }
        byProvider[pk].cost += r.total_cost
        byProvider[pk].records += 1
        byProvider[pk].tokens += r.total_tokens
      }
    }
    perModel.value = byModel
    perProvider.value = byProvider
    renderChart()
  } finally {
    loading.value = false
  }
}

async function loadProviders(): Promise<void> {
  try {
    providers.value = await providerApi.listProviders()
  } catch {
    providers.value = []
  }
}

onMounted(() => {
  loadProviders()
  load()
})

async function renderChart(): Promise<void> {
  const echarts = await import('echarts')
  if (!chartEl.value) return
  if (!chart) chart = echarts.init(chartEl.value) as unknown as echartsChart
  chart.setOption(
    {
      tooltip: { trigger: 'axis' },
      legend: { data: ['费用 (USD)', '请求数'] },
      grid: { left: 60, right: 60, top: 40, bottom: 30 },
      xAxis: {
        type: 'category',
        data: buckets.value.map((b) =>
          filter.granularity === 'hour' ? dayjs(b.bucket).format('MM-DD HH时') : dayjs(b.bucket).format('MM-DD')
        )
      },
      yAxis: [
        { type: 'value', name: 'USD' },
        { type: 'value', name: '请求', minInterval: 1 }
      ],
      series: [
        {
          name: '费用 (USD)',
          type: 'bar',
          barMaxWidth: 22,
          itemStyle: { color: '#409eff' },
          data: buckets.value.map((b) => Number(b.total_cost.toFixed(6)))
        },
        {
          name: '请求数',
          type: 'line',
          yAxisIndex: 1,
          smooth: true,
          itemStyle: { color: '#67c23a' },
          data: buckets.value.map((b) => b.requests)
        }
      ]
    },
    true
  )
}

</script>

<template>
  <div class="mf-page" v-loading="loading">
    <PageHeader title="成本中心" description="费用趋势、按模型与按 Provider 费用分摊">
      <template #actions>
        <el-select
          v-model="filter.providerId"
          clearable
          filterable
          placeholder="全部 Provider"
          style="width: 180px; margin-right: 8px"
          @change="load"
        >
          <el-option v-for="p in providers" :key="p.id" :label="p.name" :value="p.id" />
        </el-select>
        <el-select v-model="filter.granularity" style="width: 100px; margin-right: 8px" @change="load">
          <el-option label="按小时" value="hour" />
          <el-option label="按天" value="day" />
        </el-select>
        <el-date-picker
          v-model="filter.range"
          type="datetimerange"
          value-format="YYYY-MM-DDTHH:mm:ssZ"
          start-placeholder="开始"
          end-placeholder="结束"
          style="margin-right: 8px"
        />
        <el-button type="primary" @click="load">查询</el-button>
      </template>
    </PageHeader>

    <div class="mf-stat-cards" v-if="summary">
      <el-card class="mf-stat-card">
        <div class="value"><CostAmount :value="summary.total_cost" /></div>
        <div class="label">总成本</div>
      </el-card>
      <el-card class="mf-stat-card">
        <div class="value"><CostAmount :value="summary.input_cost" /></div>
        <div class="label">输入成本</div>
      </el-card>
      <el-card class="mf-stat-card">
        <div class="value"><CostAmount :value="summary.output_cost" /></div>
        <div class="label">输出成本</div>
      </el-card>
      <el-card class="mf-stat-card">
        <div class="value">{{ summary.records }}</div>
        <div class="label">计费调用数</div>
      </el-card>
      <el-card class="mf-stat-card" v-if="summary.optimization_cost">
        <div class="value"><CostAmount :value="summary.optimization_cost" /></div>
        <div class="label">Prompt 优化成本</div>
      </el-card>
    </div>

    <el-card>
      <template #header>
        费用 / 请求趋势
        <span v-if="filter.providerId" style="margin-left: 8px; color: #909399; font-size: 12px">
          Provider：{{ providerName(filter.providerId) }}
        </span>
      </template>
      <div ref="chartEl" class="mf-chart" style="height: 340px" />
    </el-card>

    <el-card style="margin-top: 16px">
      <template #header>按 Provider 费用分摊（取自最近 500 条账本明细聚合）</template>
      <el-table :data="Object.entries(perProvider).map(([id, v]) => ({ id, ...v }))" size="small">
        <el-table-column label="Provider" min-width="200">
          <template #default="{ row }">
            <span>{{ providerName(row.id) }}</span>
            <span class="mf-mono" style="margin-left: 8px; color: #909399; font-size: 12px">{{ row.id }}</span>
          </template>
        </el-table-column>
        <el-table-column prop="records" label="调用数" width="100" align="right" />
        <el-table-column label="Token" width="130" align="right">
          <template #default="{ row }">{{ row.tokens.toLocaleString() }}</template>
        </el-table-column>
        <el-table-column label="费用" width="140" align="right">
          <template #default="{ row }"><CostAmount :value="row.cost" /></template>
        </el-table-column>
      </el-table>
      <el-empty v-if="Object.keys(perProvider).length === 0" description="当前筛选无 Provider 维度数据" :image-size="60" />
    </el-card>

    <el-card style="margin-top: 16px">
      <template #header>按模型费用（取自最近 500 条账本明细聚合）</template>
      <el-table :data="Object.entries(perModel).map(([id, v]) => ({ id, ...v }))" size="small">
        <el-table-column prop="id" label="模型 ID" min-width="240">
          <template #default="{ row }"><span class="mf-mono">{{ row.id }}</span></template>
        </el-table-column>
        <el-table-column prop="records" label="调用数" width="100" align="right" />
        <el-table-column label="Token" width="120" align="right">
          <template #default="{ row }">{{ row.tokens.toLocaleString() }}</template>
        </el-table-column>
        <el-table-column label="费用" width="140" align="right">
          <template #default="{ row }"><CostAmount :value="row.cost" /></template>
        </el-table-column>
      </el-table>
    </el-card>
  </div>
</template>
