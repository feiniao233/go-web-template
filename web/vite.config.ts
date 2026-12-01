import vue from '@vitejs/plugin-vue'
import { defineConfig } from 'vite'

export default defineConfig({
  plugins: [vue()],
  server: {
    proxy: {
      '/__backend/': {
        target: process.env.WEB_BACKEND_URL ?? 'http://127.0.0.1:8080',
        changeOrigin: true,
        rewrite: (path) => path.slice('/__backend'.length),
      },
    },
  },
  build: {
    outDir: '../internal/httpapi/frontend/dist/app',
    emptyOutDir: true,
  },
})
