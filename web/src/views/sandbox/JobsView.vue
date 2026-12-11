<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import dayjs from 'dayjs'
import PageHeader from '@/components/common/PageHeader.vue'
import JsonViewer from '@/components/common/JsonViewer.vue'
import * as api from '@/api/modules/sandbox'
import type { SandboxJob } from '@/types/api'

const loading = ref(false)
const jobs = ref<SandboxJob[]>([])
const filter = reactive({ tenant_id: '', status: '', limit: 100 })

const drawerVisible = ref(false)
const current = ref<SandboxJob | null>(null)

function statusTag(s: string): 'success' | 'danger' | 'warning' | 'info' {
  if (s === 'succeeded' || s === 'completed') return 'success'
  if (s === 'failed' || s === 'dead') return 'danger'
  if (s === 'running') return 'warning'
  return 'info'
}

function fmt(t?: string): string {
  return t ? dayjs(t).format('YYYY-MM-DD HH:mm:ss') : '—'
}

async function load(): Promise<void> {
  loading.value = true
  try {
    jobs.value = await api.listSandboxJobs({
      tenant_id: filter.tenant_id || undefined,
      status: filter.status || undefined,
      limit: filter.limit
    })
  } catch (e) {
    ElMessage.error('加载沙箱作业失败：' + (e as Error).message)
  } finally {
    loading.value = false
  }
}

async function openDetail(row: SandboxJob): Promise<void> {
  try {
    current.value = await api.getSandboxJob(row.id)
    drawerVisible.value = true
  } catch (e) {
    ElMessage.error('加载作业详情失败：' + (e as Error).message)
  }
}

onMounted(load)
</script>

<template>
  <div class="mf-page">
    <PageHeader title="代码沙箱作业" description="在独立 Worker 中执行的不可信代码作业（P1-2；只读）">
      <template #actions>
        <el-button @click="load">刷新</el-button>
      </template>
    </PageHeader>

    <el-alert
      title="作业由质量评估在检测到代码输出时异步入队，执行器仅在 Worker 进程中运行。源码字段不对外展示。"
      type="info"
      :closable="false"
      show-icon
      style="margin-bottom: 16px"
    />

    <el-card style="margin-bottom: 16px">
      <el-form :inline="true" :model="filter">
        <el-form-item label="租户 ID"><el-input v-model="filter.tenant_id" placeholder="UUID" clearable /></el-form-item>
        <el-form-item label="状态"><el-input v-model="filter.status" placeholder="pending/running/succeeded..." clearable /></el-form-item>
        <el-form-item><el-button type="primary" @click="load">查询</el-button></el-form-item>
      </el-form>
    </el-card>

    <el-card v-loading="loading">
      <el-table :data="jobs" stripe size="small" style="width: 100%">
        <el-table-column prop="id" label="作业 ID" min-width="150" show-overflow-tooltip />
        <el-table-column prop="language" label="语言" width="90" />
        <el-table-column prop="status" label="状态" width="110">
          <template #default="{ row }"><el-tag size="small" :type="statusTag(row.status)">{{ row.status }}</el-tag></template>
        </el-table-column>
        <el-table-column prop="source_bytes" label="源码字节" width="90" />
        <el-table-column prop="attempts" label="尝试次数" width="90" />
        <el-table-column prop="created_at" label="创建时间" min-width="160">
          <template #default="{ row }">{{ fmt(row.created_at) }}</template>
        </el-table-column>
        <el-table-column label="操作" width="90" fixed="right">
          <template #default="{ row }"><el-button link type="primary" @click="openDetail(row)">详情</el-button></template>
        </el-table-column>
      </el-table>
      <el-empty v-if="!loading && jobs.length === 0" description="暂无沙箱作业" />
    </el-card>

    <el-drawer v-model="drawerVisible" title="沙箱作业详情" size="45%">
      <JsonViewer v-if="current" :data="current" />
    </el-drawer>
  </div>
</template>
