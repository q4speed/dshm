import { expect, it, vi } from 'vitest'
import { api } from '@/api/identity/accounts'
import { request } from '@/api/http'

vi.mock(import('@/api/http'), async (importOriginal) => ({
  ...(await importOriginal()),
  request: vi.fn(),
}))
const get = vi.mocked(request)
const signal = new AbortController().signal
const admin = {
  id: 'first',
  role: 'admin',
  enabled: true,
  passwordKind: 'regular',
}
const initial = { ...admin, id: 'second', passwordKind: 'initial' }
const user = { ...admin, id: 'user', role: 'user' }

it('protects the sole effective admin on a pre-soleAdminId server with new users', async () => {
  get.mockResolvedValueOnce({
    items: [user, initial, admin],
    stats: { total: 3 },
  })
  const data = await api.list({}, signal)
  expect(data.stats.soleAdminId).toBe(admin.id)
  expect(get).toHaveBeenCalledTimes(1)
})
it('checks all enabled administrators when the view is filtered on an older server', async () => {
  get.mockClear()
  get.mockResolvedValueOnce({ items: [user], stats: { total: 3 } })
  get.mockResolvedValueOnce({ items: [admin], pageSize: 1, total: 2 })
  get.mockResolvedValueOnce({
    items: [{ ...admin, id: 'other' }],
    pageSize: 1,
    total: 2,
  })
  const data = await api.list({ role: 'user' }, signal)
  expect(data.stats.soleAdminId).toBeNull()
  expect(get).toHaveBeenLastCalledWith(
    'GET',
    '/api/v1/admin/identity/accounts',
    expect.any(Function),
    {
      params: { role: 'admin', enabled: true, page: 2, pageSize: 100 },
      signal,
    },
  )
})
it('takes an explicit null from a new server without any extra calls', async () => {
  get.mockClear()
  get.mockResolvedValueOnce({
    items: [admin],
    stats: { total: 2, soleAdminId: null },
  })
  expect((await api.list({}, signal)).stats.soleAdminId).toBeNull()
  expect(get).toHaveBeenCalledTimes(1)
})
