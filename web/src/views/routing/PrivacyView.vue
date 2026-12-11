<script setup lang="ts">
import { useAuthStore } from '@/stores/auth'
import { onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import PageHeader from '@/components/common/PageHeader.vue'
import * as api from '@/api/modules/routing'
import type { PrivacySettings } from '@/types/api'

const auth = useAuthStore()
const canWrite = auth.can('router:write')

const loading = ref(false)
const saving = ref(false)
const settings = ref<PrivacySettings | null>(null)
const form = reactive({
  tenant_id: '',
  allow_cloud: true
})

async function load(): Promise<void> {
  loading.value = true
  try {
    const s = await api.getPrivacy()
    settings.value = s
    form.tenant_id = s.tenant_id
    form.allow_cloud = s.allow_cloud
  } catch (e) {
    ElMessage.error('加载隐私设置失败：' + (e as Error).message)
  } finally {
    loading.value = false
  }
}

async function save(): Promise<void> {
  if (!form.tenant_id) {
    ElMessage.warning('未获取到租户 ID')
    return
  }
  saving.value = true
  try {
    const updated = await api.updatePrivacy({ tenant_id: form.tenant_id, allow_cloud: form.allow_cloud })
    settings.value = updated
    ElMessage.success('隐私设置已保存')
  } catch (e) {
    ElMessage.error('保存失败：' + (e as Error).message)
  } finally {
    saving.value = false
  }
}

onMounted(load)
</script>

<template>
  <div class="mf-page" v-loading="loading">
    <PageHeader title="路由隐私设置" description="控制当前租户的 AUTO 路由是否允许选择云端模型（P1-4）" />
    <el-card style="max-width: 720px">
      <el-alert
        title="说明"
        type="info"
        :closable="false"
        show-icon
        style="margin-bottom: 18px"
      >
        关闭「允许云端」后，含敏感信息的请求将被硬过滤，只走本地候选；决策日志记录 filtered_by=privacy。
        该约束由 MOMELFLOW_FEATURE_PRIVACY_ENFORCED 开关控制是否生效。
      </el-alert>
      <el-form label-width="160px">
        <el-form-item label="租户 ID">
          <el-input v-model="form.tenant_id" readonly />
        </el-form-item>
        <el-form-item label="允许云端候选">
          <el-switch v-model="form.allow_cloud" active-text="允许" inactive-text="禁止" />
        </el-form-item>
        <el-form-item label="更新时间" v-if="settings?.updated_at">
          <span class="muted">{{ settings.updated_at }}</span>
        </el-form-item>
        <el-form-item>
          <el-button v-if="canWrite" type="primary" :loading="saving" @click="save">保存设置</el-button>
        </el-form-item>
      </el-form>
    </el-card>
  </div>
</template>

<style scoped>
.muted { color: #909399; font-size: 13px; }
</style>
