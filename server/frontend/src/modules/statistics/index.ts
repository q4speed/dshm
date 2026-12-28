import { ChartNoAxesCombined } from 'lucide-vue-next'
import type { Feature } from '@/shared/navigation'
export default {
  items: [{ id: 'stats', icon: ChartNoAxesCombined, label: 'stats', group: 'analysis', order: 10 }],
  messages: { stats: '统计分析' },
} satisfies Feature
