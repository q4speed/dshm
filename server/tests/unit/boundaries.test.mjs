import { it, expect } from 'vitest'
import { violation } from '../../frontend/tools/boundaries.mjs'
it('checks relative and alias imports across ownership boundaries', () => {
  const source = 'modules/models/views/List.vue'
  for (const dep of [
    '../../identity/index',
    '@/modules/tools/secret',
    'axios',
    '@/layouts/TopBar.vue',
    '@/api/identity/users',
  ])
    expect(violation(source, dep)).toBeTruthy()
  for (const dep of [
    '../components/Tile.vue',
    '@/api/models/list',
    '@/components/data/PageHeader.vue',
  ])
    expect(violation(source, dep)).toBeUndefined()
  expect(violation('components/data/Box.vue', '@/modules/tools')).toBeTruthy()
  expect(violation('api/http.ts', '@/components/forms/FilterBar.vue')).toBeTruthy()
})
it('checks directory imports, re-exports and Vite suffixes like explicit files', () => {
  for (const from of ['modules/models/index.ts', 'api/models/list.ts']) {
    for (const dep of ['@/api', '@/api/identity', '@/api/identity/', '@/api/identity?raw']) {
      expect(violation(from, dep)).toBeTruthy()
    }
    expect(violation(from, '@/api/models')).toBeUndefined()
  }
  expect(violation('api/models/list.ts', '../identity')).toBeTruthy()
  expect(violation('api/models/list.ts', '../http')).toBeUndefined()
  expect(violation('api/models/list.ts', '../schema')).toBeUndefined()
  expect(violation('modules/models/index.ts', '@/api/http')).toBeTruthy()
})
