import { createApp } from 'vue'
import { createI18n } from 'vue-i18n'
import { createPinia } from 'pinia'
import 'element-plus/theme-chalk/index.css'
import '@/styles/theme.scss'
import '@/styles/extensions.scss'
import zh from '@/locales/zh-CN'
import { features } from './features'
import { router } from './router'
import ConsoleRoot from './ConsoleRoot.vue'

const i18n = createI18n({
  legacy: false,
  locale: 'zh-CN',
  messages: { 'zh-CN': { ...zh, features: features.messages } },
})
createApp(ConsoleRoot).use(createPinia()).use(i18n).use(router).mount('#app')
