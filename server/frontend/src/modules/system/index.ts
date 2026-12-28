import { Settings } from 'lucide-vue-next'
import type { Feature } from '@/shared/navigation'
export default {
  items: [
    {
      id: 'system-settings',
      icon: Settings,
      label: 'system-settings',
      group: 'system',
      order: 30,
      view: () => import('./SystemSettings.vue'),
    },
  ],
  messages: { 'system-settings': '系统设置' },
} satisfies Feature
