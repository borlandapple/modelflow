<template>
  <div class="hc-wrap">
    <div class="hc-bar">
      <span class="hc-lang">{{ lang }}</span>
      <button class="hc-copy" type="button" @click="copy">
        <el-icon :size="13"><component :is="copied ? Check : CopyDocument" /></el-icon>
        {{ copied ? '已复制' : '复制' }}
      </button>
    </div>
    <pre><code ref="codeEl"><slot /></code></pre>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { ElMessage } from 'element-plus'
import { Check, CopyDocument } from '@element-plus/icons-vue'

withDefaults(defineProps<{ lang?: string }>(), { lang: 'bash' })

const codeEl = ref<HTMLElement | null>(null)
const copied = ref(false)
let timer: number | undefined

async function copy() {
  const text = codeEl.value?.innerText || ''
  let ok = false
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text)
      ok = true
    }
  } catch {
    // 非安全上下文（远程 HTTP）下 Clipboard API 不可用，走降级方案
  }
  if (!ok) {
    const ta = document.createElement('textarea')
    ta.value = text
    ta.style.position = 'fixed'
    ta.style.opacity = '0'
    document.body.appendChild(ta)
    ta.select()
    ok = document.execCommand('copy')
    document.body.removeChild(ta)
  }
  if (ok) {
    copied.value = true
    window.clearTimeout(timer)
    timer = window.setTimeout(() => (copied.value = false), 1600)
  } else {
    ElMessage.warning('复制失败，请手动选择文本复制')
  }
}
</script>

<style>
.hc-wrap {
  margin: 10px 0 14px;
  border-radius: 8px;
  overflow: hidden;
  background: #0f172a;
  border: 1px solid #1e293b;
}

.hc-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 6px 12px;
  background: #1e293b;
  color: #94a3b8;
  font-size: 11px;
  letter-spacing: 0.5px;
}

.hc-lang {
  text-transform: uppercase;
}

.hc-copy {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  border: none;
  background: transparent;
  color: #cbd5e1;
  font-size: 11px;
  cursor: pointer;
  padding: 2px 4px;
  border-radius: 4px;
}

.hc-copy:hover {
  color: #fff;
  background: rgba(255, 255, 255, 0.1);
}

.hc-wrap pre {
  margin: 0;
  padding: 14px 16px;
  overflow-x: auto;
  color: #e2e8f0;
  font-size: 12px;
  line-height: 1.7;
  tab-size: 2;
}

.hc-wrap code {
  font-family: 'JetBrains Mono', Consolas, Monaco, monospace;
  white-space: pre;
}
</style>
