<script setup lang="ts">
import { reactive, ref } from 'vue'
import { ElMessage, type FormInstance, type FormRules } from 'element-plus'
import PageHeader from '@/components/common/PageHeader.vue'
import * as authApi from '@/api/modules/auth'
import { useAuthStore } from '@/stores/auth'

const auth = useAuthStore()
const formRef = ref<FormInstance>()
const submitting = ref(false)
const form = reactive({ current: '', next: '', confirm: '' })

const rules: FormRules = {
  current: [{ required: true, message: '请输入当前密码', trigger: 'blur' }],
  next: [
    { required: true, message: '请输入新密码', trigger: 'blur' },
    { min: 8, message: '新密码至少 8 位', trigger: 'blur' }
  ],
  confirm: [
    { required: true, message: '请确认新密码', trigger: 'blur' },
    {
      validator: (_r, v: string, cb: (e?: Error) => void) =>
        v === form.next ? cb() : cb(new Error('两次输入不一致')),
      trigger: 'blur'
    }
  ]
}

const roleLabel = auth.user?.role || '-'

async function submit(): Promise<void> {
  const valid = await formRef.value?.validate().catch(() => false)
  if (!valid) return
  submitting.value = true
  try {
    await authApi.changePassword(form.current, form.next)
    ElMessage.success('密码已修改，其他设备需重新登录')
    // 改密后本设备 JWT 也被吊销，强制重新登录最稳妥
    await auth.logout()
  } catch {
    /* 拦截器已提示 */
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <div class="mf-page">
    <PageHeader title="个人档案" description="查看当前登录身份，修改自己的密码" />

    <el-row :gutter="16">
      <el-col :span="10">
        <el-card>
          <template #header>当前身份</template>
          <el-descriptions :column="1" border size="small">
            <el-descriptions-item label="邮箱">{{ auth.user?.email }}</el-descriptions-item>
            <el-descriptions-item label="姓名">{{ auth.user?.full_name }}</el-descriptions-item>
            <el-descriptions-item label="角色">
              <el-tag size="small" :type="roleLabel === 'admin' ? 'danger' : roleLabel === 'operator' ? 'warning' : 'info'">
                {{ roleLabel }}
              </el-tag>
            </el-descriptions-item>
            <el-descriptions-item label="租户">
              <span class="mf-mono">{{ auth.user?.tenant_id }}</span>
            </el-descriptions-item>
            <el-descriptions-item label="权限">
              <el-tag v-for="p in auth.permissions" :key="p" size="small" effect="plain" style="margin: 2px">
                {{ p }}
              </el-tag>
            </el-descriptions-item>
          </el-descriptions>
        </el-card>
      </el-col>

      <el-col :span="12">
        <el-card>
          <template #header>修改密码</template>
          <el-alert
            type="warning" :closable="false" show-icon style="margin-bottom: 12px"
            title="修改密码会使该账号在所有设备的登录立即失效，保存后需重新登录。"
          />
          <el-form ref="formRef" :model="form" :rules="rules" label-width="90px">
            <el-form-item label="当前密码" prop="current">
              <el-input v-model="form.current" type="password" show-password />
            </el-form-item>
            <el-form-item label="新密码" prop="next">
              <el-input v-model="form.next" type="password" show-password placeholder="至少 8 位" />
            </el-form-item>
            <el-form-item label="确认新密码" prop="confirm">
              <el-input v-model="form.confirm" type="password" show-password />
            </el-form-item>
          </el-form>
          <el-button type="primary" :loading="submitting" @click="submit">修改密码</el-button>
        </el-card>
      </el-col>
    </el-row>
  </div>
</template>
