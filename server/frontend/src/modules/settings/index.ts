import { Monitor } from 'lucide-vue-next'
import type { Feature } from '@/shared/navigation'
export default {
  items: [
    { id: 'client-settings', icon: Monitor, label: 'client-settings', group: 'system', order: 20 },
  ],
  messages: { 'client-settings': '客户端管理' },
} satisfies Feature
