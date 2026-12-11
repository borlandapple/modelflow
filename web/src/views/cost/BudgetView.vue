<script setup lang="ts">
import { useAuthStore } from '@/stores/auth'
import { computed, onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import dayjs from 'dayjs'
import PageHeader from '@/components/common/PageHeader.vue'
import CostAmount from '@/components/common/CostAmount.vue'
import * as budgetApi from '@/api/modules/budget'
import * as costApi from '@/api/modules/cost'
import type { BudgetAccount, TrendBucket } from '@/types/api'

const auth = useAuthStore()
const canWrite = auth.can('budget:write')

const loading = ref(false)
const notConfigured = ref(false)
const account = ref<BudgetAccount | null>(null)
const buckets = ref<TrendBucket[]>([])
const editLimit = ref<number | null>(null)
const saving = ref(false)

const usagePct = computed(() => {
  if (!account.value || !account.value.monthly_limit) return 0
  const used = account.value.monthly_limit - account.value.available
  return Math.min(100, Math.max(0, (used / account.value.monthly_limit) * 100))
})

async function load(): Promise<void> {
  loading.value = true
  notConfigured.value = false
  try {
    const [acct, trend] = await Promise.all([
      budgetApi.fetchBudget(),
      costApi.costTrend('day', { start_time: dayjs().subtract(30, 'day').toISOString() })
    ])
    account.value = acct
    buckets.value = trend
    editLimit.value = acct.monthly_limit
  } catch (e: unknown) {
    if ((e as { code?: string }).code === 'NOT_FOUND') {
      notConfigured.value = true
      account.value = null
    }
  } finally {
    loading.value = false
  }
}

async function saveLimit(): Promise<void> {
  if (editLimit.value === null || editLimit.value <= 0) {
    ElMessage.warning('月度限额必须为正数')
    return
  }
  saving.value = true
  try {
    account.value = await budgetApi.updateBudgetLimit(editLimit.value)
    ElMessage.success('限额已更新')
  } finally {
    saving.value = false
  }
}

onMounted(load)
</script>

<template>
  <div class="mf-page" v-loading="loading">
    <PageHeader title="预算管理" description="两阶段扣减模型：预留 → 结算 / 释放；月度周期" />

    <el-alert
      v-if="notConfigured"
      type="warning"
      show-icon
      :closable="false"
      title="该租户尚未配置预算账户（404 NOT_FOUND）。创建账户的 API 属后续 Auth/Budget 管理范围，当前预算检查按「不阻断」降级运行。"
    />

    <template v-if="account">
      <div class="mf-stat-cards">
        <el-card class="mf-stat-card">
          <div class="value"><CostAmount :value="account.monthly_limit" /></div>
          <div class="label">月度限额</div>
        </el-card>
        <el-card class="mf-stat-card">
          <div class="value"><CostAmount :value="account.available" /></div>
          <div class="label">可用余额</div>
        </el-card>
        <el-card class="mf-stat-card">
          <div class="value"><CostAmount :value="account.reserved_amount" /></div>
          <div class="label">进行中预留</div>
        </el-card>
        <el-card class="mf-stat-card">
          <div class="value"><CostAmount :value="account.current_balance" /></div>
          <div class="label">已结算支出</div>
        </el-card>
      </div>

      <el-row :gutter="16">
        <el-col :span="10">
          <el-card>
            <template #header>本周期使用率（{{ dayjs(account.period_start).format('MM-DD') }} 起）</template>
            <el-progress
              :percentage="Number(usagePct.toFixed(1))"
              :stroke-width="20"
              :color="usagePct > 80 ? '#f56c6c' : usagePct > 50 ? '#e6a23c' : '#67c23a'"
            />
            <el-form style="margin-top: 20px" label-width="110px">
              <el-form-item label="月度限额 $">
                <el-input-number v-model="editLimit" :min="0.01" :step="50" :precision="2" />
              </el-form-item>
              <el-button v-if="canWrite" type="primary" :loading="saving" @click="saveLimit">保存限额</el-button>
            </el-form>
            <div style="margin-top: 12px">
              <el-tag size="small" type="info">状态：{{ account.status }}</el-tag>
            </div>
          </el-card>
        </el-col>
        <el-col :span="14">
          <el-card>
            <template #header>近 30 天每日支出</template>
            <el-table :data="buckets" size="small" max-height="300">
              <el-table-column label="日期" width="120">
                <template #default="{ row }">{{ dayjs(row.bucket).format('MM-DD') }}</template>
              </el-table-column>
              <el-table-column prop="requests" label="调用" width="80" align="right" />
              <el-table-column label="支出" width="140" align="right">
                <template #default="{ row }"><CostAmount :value="row.total_cost" /></template>
              </el-table-column>
              <el-table-column label="占比">
                <template #default="{ row }">
                  <el-progress
                    :percentage="account!.monthly_limit ? Number(((row.total_cost / account!.monthly_limit) * 100).toFixed(2)) : 0"
                    :stroke-width="10"
                    :show-text="false"
                  />
                </template>
              </el-table-column>
            </el-table>
          </el-card>
        </el-col>
      </el-row>
    </template>
  </div>
</template>
