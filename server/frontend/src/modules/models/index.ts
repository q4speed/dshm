import { Box } from 'lucide-vue-next'
import type { Feature } from '@/shared/navigation'
export default {
  items: [
    {
      id: 'models',
      icon: Box,
      label: 'models',
      group: 'resources',
      order: 20,
      view: () => import('./Models.vue'),
    },
  ],
  messages: { models: '模型管理' },
} satisfies Feature
