import { Activity, ScrollText, DatabaseBackup } from 'lucide-vue-next'
import type { Feature } from '@/shared/navigation'
export default {
  items: [
    { id: 'status', icon: Activity, label: 'status', group: 'operations', order: 10 },
    { id: 'logs', icon: ScrollText, label: 'logs', group: 'operations', order: 20 },
    { id: 'backups', icon: DatabaseBackup, label: 'backups', group: 'operations', order: 30 },
  ],
  messages: { status: '系统状态', logs: '运行日志', backups: '备份恢复' },
} satisfies Feature
