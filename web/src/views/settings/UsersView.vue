<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox, type FormInstance, type FormRules } from 'element-plus'
import dayjs from 'dayjs'
import PageHeader from '@/components/common/PageHeader.vue'
import StatusBadge from '@/components/common/StatusBadge.vue'
import * as admin from '@/api/modules/admin'
import { useAuthStore } from '@/stores/auth'

const auth = useAuthStore()
const loading = ref(false)
const users = ref<admin.AdminUser[]>([])
const roles = ref<admin.Role[]>([])
const tenants = ref<admin.Tenant[]>([])

const dialogVisible = ref(false)
const editingId = ref<string | null>(null)
const submitting = ref(false)
const formRef = ref<FormInstance>()
const form = reactive({ email: '', full_name: '', role_id: '', password: '', confirm: '', tenant_id: '' })

const canWrite = auth.can('system:user:write')
const canSwitchTenant = auth.can('tenant:switch')

const rules: FormRules = {
  email: [
    { required: true, message: '请输入邮箱', trigger: 'blur' },
    { type: 'email', message: '邮箱格式不正确', trigger: 'blur' }
  ],
  role_id: [{ required: true, message: '请选择角色', trigger: 'change' }],
  password: [
    { required: true, message: '请设置初始密码', trigger: 'blur' },
    { min: 8, message: '密码至少 8 位', trigger: 'blur' }
  ],
  confirm: [
    { required: true, message: '请再次输入密码', trigger: 'blur' },
    {
      validator: (_r, v: string, cb: (e?: Error) => void) =>
        v === form.password ? cb() : cb(new Error('两次输入的密码不一致')),
      trigger: 'blur'
    }
  ]
}

const pwdStrength = ref(0)
function onPwdInput(v: string): void {
  let s = 0
  if (v.length >= 8) s++
  if (v.length >= 12) s++
  if (/[A-Z]/.test(v) && /[a-z]/.test(v)) s++
  if (/\d/.test(v)) s++
  if (/[^A-Za-z0-9]/.test(v)) s++
  pwdStrength.value = Math.min(s, 5)
}

async function load(): Promise<void> {
  loading.value = true
  try {
    const [us, rs] = await Promise.all([admin.listUsers(), admin.listRoles()])
    users.value = us
    roles.value = rs
    if (canSwitchTenant) tenants.value = await admin.listTenants()
  } catch {
    ElMessage.error('加载失败')
  } finally {
    loading.value = false
  }
}

function openCreate(): void {
  editingId.value = null
  Object.assign(form, {
    email: '', full_name: '', role_id: roles.value[0]?.id || '',
    password: '', confirm: '', tenant_id: auth.user?.tenant_id || ''
  })
  pwdStrength.value = 0
  dialogVisible.value = true
}

async function submit(): Promise<void> {
  const valid = await formRef.value?.validate().catch(() => false)
  if (!valid) return
  submitting.value = true
  try {
    if (editingId.value) {
      await admin.updateUser(editingId.value, { full_name: form.full_name })
      ElMessage.success('已更新')
    } else {
      await admin.createUser({
        email: form.email, full_name: form.full_name, role_id: form.role_id,
        password: form.password, tenant_id: canSwitchTenant ? form.tenant_id : undefined
      })
      ElMessage.success('用户已创建')
    }
    dialogVisible.value = false
    await load()
  } catch {
    /* 拦截器已提示 */
  } finally {
    submitting.value = false
  }
}

async function selectRole(u: admin.AdminUser, roleId: string): Promise<void> {
  if (!roleId || roleId === u.role_id) return
  try {
    await admin.assignRole(u.id, roleId)
    ElMessage.success('角色已更新（该用户旧会话已下线）')
    await load()
  } catch {
    await load()
  }
}

async function toggleStatus(u: admin.AdminUser): Promise<void> {
  const next = u.status === 'active' ? 'disabled' : 'active'
  try {
    await admin.setUserStatus(u.id, next)
    ElMessage.success(next === 'disabled' ? '已禁用并下线' : '已启用')
    await load()
  } catch {
    await load()
  }
}

async function resetPwd(u: admin.AdminUser): Promise<void> {
  try {
    const { value } = await ElMessageBox.prompt(`为 ${u.email} 设置新密码（≥8位）`, '重置密码', {
      inputType: 'password',
      inputValidator: (v) => (v && v.length >= 8 ? true : '密码至少 8 位')
    })
    if (!value) return
    await admin.resetPassword(u.id, value)
    ElMessage.success('密码已重置（该用户全部会话已下线）')
  } catch {
    /* 用户取消输入，或重置请求失败（失败提示由拦截器统一处理） */
  }
}

async function remove(u: admin.AdminUser): Promise<void> {
  try {
    await ElMessageBox.confirm(
      `永久删除用户「${u.email}」？此操作不可恢复，该用户的会话与关联调用记录会保留，但账号本身消失。`,
      '确认删除用户',
      { type: 'warning', confirmButtonText: '删除', confirmButtonClass: 'el-button--danger' }
    )
  } catch {
    return
  }
  try {
    await admin.deleteUser(u.id)
    ElMessage.success('已删除')
    await load()
  } catch {
    /* 拦截器已提示（如"最后一个管理员"保护） */
  }
}

onMounted(load)
</script>

<template>
  <div class="mf-page">
    <PageHeader title="用户管理" description="创建用户、分配角色、启用/禁用、重置口令、删除；敏感变更即时吊销其令牌，并锁定最后一个管理员">
      <template #actions>
        <el-button v-if="canWrite" type="primary" @click="openCreate">新建用户</el-button>
        <el-button @click="load">刷新</el-button>
      </template>
    </PageHeader>

    <el-card>
      <el-table v-loading="loading" :data="users">
        <el-table-column prop="email" label="邮箱" min-width="200" />
        <el-table-column prop="full_name" label="姓名" min-width="120" />
        <el-table-column label="角色" width="200">
          <template #default="{ row }">
            <el-select
              v-if="canWrite"
              :model-value="row.role_id"
              size="small"
              style="width: 160px"
              @change="(v: string) => selectRole(row, v)"
            >
              <el-option v-for="r in roles" :key="r.id" :label="r.name + (r.is_builtin ? '（内置）' : '')" :value="r.id" />
            </el-select>
            <el-tag v-else size="small">{{ row.role }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="状态" width="90">
          <template #default="{ row }"><StatusBadge :status="row.status" /></template>
        </el-table-column>
        <el-table-column v-if="canSwitchTenant" label="租户" min-width="200">
          <template #default="{ row }"><span class="mf-mono">{{ row.tenant_id }}</span></template>
        </el-table-column>
        <el-table-column v-if="canWrite" label="操作" width="260" fixed="right">
          <template #default="{ row }">
            <el-button size="small" text type="primary" @click="resetPwd(row)">重置密码</el-button>
            <el-button size="small" text :type="row.status === 'active' ? 'warning' : 'success'" @click="toggleStatus(row)">
              {{ row.status === 'active' ? '禁用' : '启用' }}
            </el-button>
            <el-button size="small" text type="danger" @click="remove(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <el-dialog v-model="dialogVisible" title="新建用户" width="480px">
      <el-form ref="formRef" :model="form" :rules="rules" label-width="90px">
        <el-form-item label="邮箱" prop="email">
          <el-input v-model="form.email" placeholder="user@example.com" />
        </el-form-item>
        <el-form-item label="姓名">
          <el-input v-model="form.full_name" />
        </el-form-item>
        <el-form-item label="角色" prop="role_id">
          <el-select v-model="form.role_id" style="width: 100%">
            <el-option v-for="r in roles" :key="r.id" :label="r.name + (r.is_builtin ? '（内置）' : '')" :value="r.id" />
          </el-select>
        </el-form-item>
        <el-form-item v-if="canSwitchTenant" label="所属租户" prop="tenant_id">
          <el-select v-model="form.tenant_id" filterable style="width: 100%">
            <el-option v-for="t in tenants" :key="t.id" :label="`${t.name}（${t.slug}）`" :value="t.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="初始密码" prop="password">
          <el-input v-model="form.password" type="password" show-password placeholder="至少 8 位" @input="onPwdInput" />
          <div class="strength">
            强度：<span :class="'lvl' + pwdStrength">{{ ['很弱','弱','一般','较强','强','很强'][pwdStrength] }}</span>
          </div>
        </el-form-item>
        <el-form-item label="确认密码" prop="confirm">
          <el-input v-model="form.confirm" type="password" show-password />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="submitting" @click="submit">创建</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<style scoped>
.strength {
  font-size: 12px;
  color: #909399;
  margin-top: 4px;
}
.lvl0, .lvl1 { color: #f56c6c; }
.lvl2 { color: #e6a23c; }
.lvl3 { color: #409eff; }
.lvl4, .lvl5 { color: #67c23a; }
</style>
