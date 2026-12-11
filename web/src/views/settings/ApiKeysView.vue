<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import dayjs from 'dayjs'
import PageHeader from '@/components/common/PageHeader.vue'
import StatusBadge from '@/components/common/StatusBadge.vue'
import * as admin from '@/api/modules/admin'
import { useAuthStore } from '@/stores/auth'

const auth = useAuthStore()
const loading = ref(false)
const keys = ref<admin.ApiKeyRecord[]>([])
const users = ref<admin.AdminUser[]>([])

const dialogVisible = ref(false)
const form = reactive({ name: '', owner_user_id: '' })

const createdKey = ref('')
const createdVisible = ref(false)

const canWrite = auth.can('system:apikey:write')
const canSwitchTenant = auth.can('tenant:switch')

// 配额展示：owner 名下 active+disabled 数量 / 上限
const usableCountByOwner = computed(() => {
  const m: Record<string, number> = {}
  for (const k of keys.value) {
    if (k.status === 'active' || k.status === 'disabled') m[k.user_id] = (m[k.user_id] || 0) + 1
  }
  return m
})

async function load(): Promise<void> {
  loading.value = true
  try {
    keys.value = await admin.listApiKeys()
    if (canSwitchTenant) users.value = await admin.listUsers()
  } catch {
    ElMessage.error('加载失败')
  } finally {
    loading.value = false
  }
}

function openCreate(): void {
  Object.assign(form, { name: '', owner_user_id: auth.user?.id || '' })
  dialogVisible.value = true
}

async function submit(): Promise<void> {
  if (!form.name) {
    ElMessage.warning('名称必填')
    return
  }
  try {
    const res = await admin.createApiKey({
      name: form.name,
      owner_user_id: canSwitchTenant && form.owner_user_id ? form.owner_user_id : undefined
    })
    createdKey.value = res.api_key
    createdVisible.value = true
    dialogVisible.value = false
    await load()
  } catch {
    /* 拦截器已提示（含配额已满） */
  }
}

function copyKey(): void {
  navigator.clipboard?.writeText(createdKey.value).then(
    () => ElMessage.success('已复制'),
    () => ElMessage.warning('请手动选择复制')
  )
}

async function toggle(k: admin.ApiKeyRecord): Promise<void> {
  const next = k.status === 'active' ? 'disabled' : 'active'
  try {
    await admin.setApiKeyStatus(k.id, next)
    ElMessage.success(next === 'disabled' ? '已禁用（调用即刻 401）' : '已启用')
    await load()
  } catch {
    /* 拦截器已提示 */
  }
}

async function revoke(k: admin.ApiKeyRecord): Promise<void> {
  try {
    await ElMessageBox.confirm(
      `吊销 API Key「${k.name}」？吊销为终态不可恢复，使用该 key 的调用立即失效。`,
      '确认吊销',
      { type: 'warning' }
    )
  } catch {
    return
  }
  try {
    await admin.revokeApiKey(k.id)
    ElMessage.success('已吊销')
    await load()
  } catch {
    /* 拦截器已提示 */
  }
}

async function remove(k: admin.ApiKeyRecord): Promise<void> {
  try {
    await ElMessageBox.confirm(
      `永久删除 API Key「${k.name}」？记录将从列表移除，历史请求日志保留。此操作不可恢复。`,
      '确认删除',
      { type: 'warning' }
    )
  } catch {
    return
  }
  try {
    await admin.deleteApiKey(k.id)
    ElMessage.success('已删除')
    await load()
  } catch {
    /* 拦截器已提示 */
  }
}

onMounted(load)
</script>

<template>
  <div class="mf-page">
    <PageHeader title="API Key 管理" description="数据面（/v1）调用凭证：归属用户，权限实时继承该用户的角色；每人最多 2 把可用 key">
      <template #actions>
        <el-button v-if="canWrite" type="primary" @click="openCreate">新建 API Key</el-button>
        <el-button @click="load">刷新</el-button>
      </template>
    </PageHeader>

    <el-alert
      type="info"
      :closable="false"
      show-icon
      title="治理模型：API Key 是其 owner 用户的凭据——owner 改角色，key 权限随之变化；owner 被禁用/删除，key 即刻失效。key 本身可独立启用/禁用；吊销为终态，已吊销的 key 可永久删除（历史请求记录保留）。创建时明文仅显示一次，库中只存 sha256。"
      style="margin-bottom: 16px"
    />

    <el-card>
      <el-table v-loading="loading" :data="keys">
        <el-table-column prop="name" label="名称" min-width="140" />
        <el-table-column label="Owner" min-width="200">
          <template #default="{ row }">
            <div>{{ row.owner_email || '（用户已删除）' }}</div>
            <el-text size="small" type="info">
              可用 key：{{ usableCountByOwner[row.user_id] || 0 }} / 2
            </el-text>
          </template>
        </el-table-column>
        <el-table-column label="前缀" width="150">
          <template #default="{ row }"><span class="mf-mono">{{ row.key_prefix }}…</span></template>
        </el-table-column>
        <el-table-column label="状态" width="110">
          <template #default="{ row }">
            <el-tag v-if="row.status === 'disabled'" size="small" type="warning">已禁用</el-tag>
            <StatusBadge v-else :status="row.status" />
          </template>
        </el-table-column>
        <el-table-column label="最后使用" width="160">
          <template #default="{ row }">{{ row.last_used_at ? dayjs(row.last_used_at).format('MM-DD HH:mm') : '-' }}</template>
        </el-table-column>
        <el-table-column label="创建时间" width="150">
          <template #default="{ row }">{{ dayjs(row.created_at).format('YYYY-MM-DD HH:mm') }}</template>
        </el-table-column>
        <el-table-column v-if="canWrite" label="操作" width="170" fixed="right">
          <template #default="{ row }">
            <el-button
              v-if="row.status === 'active' || row.status === 'disabled'"
              size="small"
              text
              :type="row.status === 'active' ? 'warning' : 'success'"
              @click="toggle(row)"
            >
              {{ row.status === 'active' ? '禁用' : '启用' }}
            </el-button>
            <el-button v-if="row.status !== 'revoked'" size="small" text type="danger" @click="revoke(row)">吊销</el-button>
            <el-button v-if="row.status === 'revoked'" size="small" text type="danger" @click="remove(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <el-dialog v-model="dialogVisible" title="新建 API Key" width="480px">
      <el-form :model="form" label-width="90px">
        <el-form-item label="名称">
          <el-input v-model="form.name" placeholder="例如 生产应用 A" />
        </el-form-item>
        <el-form-item v-if="canSwitchTenant" label="归属用户">
          <el-select v-model="form.owner_user_id" filterable style="width: 100%">
            <el-option v-for="u in users" :key="u.id" :label="`${u.email}（${u.role}）`" :value="u.id" />
          </el-select>
          <div style="font-size: 12px; color: #909399; margin-top: 4px">
            key 权限 = 该用户角色的权限，实时继承；该用户已用 {{ usableCountByOwner[form.owner_user_id] || 0 }} / 2 把
          </div>
        </el-form-item>
      </el-form>
      <el-alert v-if="!canSwitchTenant" type="info" :closable="false"
                title="新 key 将归属于你本人，权限继承你的角色。" style="margin-top: 4px" />
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" @click="submit">创建</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="createdVisible" title="API Key 已创建" width="520px">
      <el-alert type="warning" :closable="false" show-icon
               title="明文仅此一次可见，请立即妥善保存；关闭后无法再次查看。" style="margin-bottom: 12px" />
      <el-input :model-value="createdKey" readonly>
        <template #append><el-button @click="copyKey">复制</el-button></template>
      </el-input>
    </el-dialog>
  </div>
</template>
