import { Boxes } from 'lucide-vue-next'
import type { Feature } from '@/shared/navigation'
export default {
  items: [{ id: 'market', icon: Boxes, label: 'market', group: 'resources', order: 10 }],
  messages: { market: '私有市场' },
} satisfies Feature
