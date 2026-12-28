import type { Feature } from '@/shared/navigation'
import { registry } from './registry'
export { default as AccessGate } from '@/modules/identity/AccessGate.vue'
export { default as ProfileMenu } from '@/modules/identity/ProfileMenu.vue'
export const features = registry(
  import.meta.glob<Feature>('../modules/*/index.ts', { eager: true, import: 'default' }),
)
