import { it, expect } from 'vitest'
import { features } from '@/app/features'
import { registry } from '@/app/registry'
import { isHealthy } from '@/api/health'
import type { Feature } from '@/shared/navigation'
it('rejects collisions before the router is created', () => {
  const feature: Feature = {
    items: [{ id: 'sample', group: 'system', order: 1, label: 'sample', icon: {} }],
    messages: { sample: '示例' },
  }
  expect(() => registry({ './one/index.ts': feature, './two/index.ts': feature })).toThrow(
    /duplicate/,
  )
  expect(features.pages[0]?.id).toBe('accounts')
  expect(features.sections.map((section) => section.key)).toEqual([
    'system',
    'resources',
    'analysis',
    'operations',
  ])
})
it('accepts additional response fields but never assumes unknown status is ok', () => {
  expect(isHealthy({ status: 'ok', extra: 42 })).toBe(true)
  for (const invalid of [null, {}, 'ok', { status: 'down' }]) expect(isHealthy(invalid)).toBe(false)
})
