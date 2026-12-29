import { Boxes } from 'lucide-vue-next'
import type { Feature } from '@/shared/navigation'
export default {
  items: [
    {
      id: 'market',
      icon: Boxes,
      label: 'market',
      group: 'resources',
      order: 10,
      view: () => import('./Extensions.vue'),
    },
  ],
  messages: { market: '扩展管理' },
} satisfies Feature
