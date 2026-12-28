import { fileURLToPath } from 'node:url'
import vue from '@vitejs/plugin-vue'
import { defineConfig } from 'vitest/config'

const local = (name: string) => fileURLToPath(new URL(name, import.meta.url))
export default defineConfig(({ mode }) => {
  const consoleBuild = mode === 'console'
  return {
    base: './',
    plugins: [vue()],
    resolve: {
      alias: { '@': local('./src') },
      dedupe: ['vue', 'vitest', 'element-plus', '@vue/test-utils', 'lucide-vue-next', 'vue-i18n'],
    },
    server: {
      host: '127.0.0.1',
      port: 5189,
      strictPort: true,
      fs: mode === 'test' ? { allow: [local('.'), local('../tests/unit')] } : undefined,
      proxy: { '/api': 'http://127.0.0.1:8180' },
    },
    build: {
      outDir: consoleBuild ? 'dist/console' : 'dist/portal',
      rollupOptions: { input: local(consoleBuild ? 'console.html' : 'index.html') },
    },
    test: {
      environment: 'jsdom',
      include: ['../tests/unit/**/*.test.{ts,mjs}'],
      restoreMocks: true,
    },
  }
})
