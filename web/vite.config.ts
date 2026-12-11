import { fileURLToPath, URL } from 'node:url'
import { defineConfig } from 'vitest/config'
import vue from '@vitejs/plugin-vue'

// dev 代理指向本地后端实例（MOMELFLOW_SERVER_ADDR=:18080）。
// 生产由 nginx 统一反代 /api 与 /health、/ready（见 deployments/nginx.conf）。
export default defineConfig({
  plugins: [vue()],
  resolve: {
    alias: {
      '@': fileURLToPath(new URL('./src', import.meta.url))
    }
  },
  server: {
    port: 5173,
    proxy: {
      '/api': { target: 'http://localhost:18080', changeOrigin: true },
      '/v1': { target: 'http://localhost:18080', changeOrigin: true },
      '/health': { target: 'http://localhost:18080', changeOrigin: true },
      '/ready': { target: 'http://localhost:18080', changeOrigin: true }
    }
  },
  build: {
    outDir: 'dist',
    chunkSizeWarningLimit: 1200
  },
  test: {
    environment: 'node',
    include: ['tests/**/*.spec.ts'],
    setupFiles: ['./tests/setup.ts'],
    poolOptions: { threads: { maxThreads: 2 } }
  }
})
