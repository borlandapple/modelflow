<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import PageHeader from '@/components/common/PageHeader.vue'
import * as admin from '@/api/modules/admin'
import { useAuthStore } from '@/stores/auth'

const auth = useAuthStore()
const loading = ref(false)
const roles = ref<admin.Role[]>([])
const catalog = ref<string[]>([])

const dialogVisible = ref(false)
const editingId = ref<string | null>(null)
const form = reactive({ name: '', description: '', permissions: [] as string[] })

const canWrite = auth.can('system:role:write')

async function load(): Promise<void> {
  loading.value = true
  try {
    const [rs, cs] = await Promise.all([admin.listRoles(), admin.listPermissions()])
    roles.value = rs
    catalog.value = cs
  } catch {
    ElMessage.error('加载失败')
  } finally {
    loading.value = false
  }
}

function openCreate(): void {
  editingId.value = null
  Object.assign(form, { name: '', description: '', permissions: [] })
  dialogVisible.value = true
}

function openEdit(r: admin.Role): void {
  editingId.value = r.id
  Object.assign(form, { name: r.name, description: r.description, permissions: [...r.permissions] })
  dialogVisible.value = true
}

async function submit(): Promise<void> {
  if (!form.name) {
    ElMessage.warning('角色名必填')
    return
  }
  try {
    if (editingId.value) {
      await admin.updateRole(editingId.value, { description: form.description, permissions: form.permissions })
      ElMessage.success('角色已更新')
    } else {
      await admin.createRole({ name: form.name, description: form.description, permissions: form.permissions })
      ElMessage.success('角色已创建')
    }
    dialogVisible.value = false
    await load()
  } catch {
    /* 拦截器已提示 */
  }
}

async function remove(r: admin.Role): Promise<void> {
  try {
    await ElMessageBox.confirm(`删除角色「${r.name}」？仍被用户引用时会被拒绝。`, '确认删除', { type: 'warning' })
  } catch {
    return
  }
  try {
    await admin.deleteRole(r.id)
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
    <PageHeader title="角色管理" description="自定义角色与权限授权；内置角色权限不可改">
      <template #actions>
        <el-button v-if="canWrite" type="primary" @click="openCreate">新建角色</el-button>
        <el-button @click="load">刷新</el-button>
      </template>
    </PageHeader>

    <el-card>
      <el-table v-loading="loading" :data="roles">
        <el-table-column prop="name" label="角色" min-width="140">
          <template #default="{ row }">
            {{ row.name }}
            <el-tag v-if="row.is_builtin" size="small" type="info" effect="plain">内置</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="description" label="描述" min-width="160" show-overflow-tooltip />
        <el-table-column label="权限" min-width="320">
          <template #default="{ row }">
            <el-tag v-for="p in row.permissions" :key="p" size="small" effect="plain" style="margin: 2px">
              {{ p }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column v-if="canWrite" label="操作" width="150" fixed="right">
          <template #default="{ row }">
            <el-button size="small" text type="primary" :disabled="row.is_builtin" @click="openEdit(row)">编辑</el-button>
            <el-button size="small" text type="danger" :disabled="row.is_builtin" @click="remove(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <el-dialog v-model="dialogVisible" :title="editingId ? '编辑角色' : '新建角色'" width="560px">
      <el-form :model="form" label-width="70px">
        <el-form-item label="名称">
          <el-input v-model="form.name" :disabled="!!editingId" />
        </el-form-item>
        <el-form-item label="描述">
          <el-input v-model="form.description" />
        </el-form-item>
        <el-form-item label="权限">
          <el-checkbox-group v-model="form.permissions">
            <el-checkbox v-for="p in catalog" :key="p" :value="p" :label="p" style="margin-right: 12px" />
          </el-checkbox-group>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" @click="submit">保存</el-button>
      </template>
    </el-dialog>
  </div>
</template>
