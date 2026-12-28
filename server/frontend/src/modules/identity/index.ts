import { UsersRound } from 'lucide-vue-next'
import type { Feature } from '@/shared/navigation'
export default {
  items: [
    {
      id: 'accounts',
      icon: UsersRound,
      label: 'accounts',
      group: 'system',
      order: 10,
      view: () => import('./Accounts.vue'),
    },
  ],
  messages: { accounts: '账号管理' },
} satisfies Feature
