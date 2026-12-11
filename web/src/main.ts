import { createApp } from 'vue'
import { createPinia } from 'pinia'
import ElementPlus from 'element-plus'
import zhCn from 'element-plus/es/locale/lang/zh-cn'
import * as Icons from '@element-plus/icons-vue'
import 'element-plus/dist/index.css'

import App from './App.vue'
import router from './router'
import { setOnUnauthorized } from './api/client'
import { useAuthStore } from './stores/auth'
import './styles/main.css'

const app = createApp(App)
app.use(createPinia())
app.use(router)
app.use(ElementPlus, { locale: zhCn })
for (const [name, comp] of Object.entries(Icons)) {
  app.component(name, comp as never)
}

// 401 统一清理并跳转登录
setOnUnauthorized(() => {
  useAuthStore().clear()
  void router.replace({ name: 'Login' })
})

// 刷新后恢复用户信息（与路由守卫 ensureMe 共用单飞，避免重复请求）
void useAuthStore().ensureMe()

app.mount('#app')
