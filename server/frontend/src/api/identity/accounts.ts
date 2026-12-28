import type { components, operations } from './schema'
import { request, record, success } from '../http'
type Schema = components['schemas']
export type Profile = Schema['Profile']
export type ProfilePatch = Schema['ProfilePatch']
export type Account = Schema['Account']
export type ManagedAccount = Schema['ManagedAccount']
export type List = Schema['Accounts']
export type Session = Schema['Session']
export type Issued = Schema['Issued']
export type Patch = Schema['Patch']
export type Create = Schema['Create']
type Query = NonNullable<operations['listAccounts']['parameters']['query']>
const base = '/api/v1/admin/identity' as const
function availability(x: unknown): x is Schema['EmailAvailability'] {
  return record(x) && typeof x.available === 'boolean'
}
function profile(x: unknown): x is Profile {
  return (
    record(x) &&
    typeof x.displayName === 'string' &&
    typeof x.email === 'string' &&
    typeof x.pendingEmail === 'string' &&
    typeof x.revision === 'number' &&
    Number.isSafeInteger(x.revision) &&
    x.revision > 0
  )
}
function account(x: unknown): x is Account {
  return (
    record(x) &&
    typeof x.id === 'string' &&
    /^[a-f0-9-]{36}$/.test(x.id) &&
    typeof x.displayName === 'string' &&
    typeof x.loginName === 'string' &&
    typeof x.revision === 'number' &&
    typeof x.enabled === 'boolean' &&
    typeof x.clientAccess === 'boolean' &&
    typeof x.online === 'boolean' &&
    (x.role === 'admin' || x.role === 'user')
  )
}
function managedAccount(x: unknown): x is ManagedAccount {
  return (
    account(x) &&
    (!('email' in x) || typeof x.email === 'string') &&
    (!('pendingEmail' in x) || typeof x.pendingEmail === 'string')
  )
}
function list(x: unknown): x is List {
  return (
    record(x) &&
    Array.isArray(x.items) &&
    x.items.every(managedAccount) &&
    typeof x.total === 'number' &&
    record(x.stats) &&
    (x.stats.soleAdminId == null || typeof x.stats.soleAdminId === 'string') &&
    ['total', 'enabled', 'disabled', 'online'].every(
      (k) => record(x.stats) && typeof x.stats[k] === 'number',
    )
  )
}
function session(x: unknown): x is Session {
  return (
    record(x) &&
    ((x.state === 'active' && account(x.account)) ||
      (x.state === 'setup' && typeof x.expiresAt === 'string'))
  )
}
function issued(x: unknown): x is Issued {
  return (
    record(x) &&
    typeof x.password === 'string' &&
    typeof x.id === 'string' &&
    /^[a-f0-9-]{36}$/.test(x.id) &&
    (x.deliveryId === undefined ||
      (typeof x.deliveryId === 'string' && /^[a-f0-9-]{36}$/.test(x.deliveryId))) &&
    typeof x.loginName === 'string' &&
    typeof x.expiresAt === 'string' &&
    (x.uses === 3 || x.uses === 1)
  )
}
function delivery(x: unknown): x is Schema['ResetDelivery'] {
  return record(x) && (x.status === 'pending' || x.status === 'sent' || x.status === 'failed')
}
const path = (r: Account) => `${base}/accounts/${r.id}` as const
function fetchPage(params: Query, signal: AbortSignal) {
  return request('GET', `${base}/accounts`, list, { params, signal })
}

// Older v1 servers do not identify the sole administrator. If this page
// isn't the full account list, look up enabled admins across all pages.
async function legacySoleAdmin(data: List, signal: AbortSignal) {
  const all = data.items.length === data.stats.total
  let sole: string | null = null
  for (let page = 1; ; page++) {
    const result = all
      ? data
      : await fetchPage({ role: 'admin', enabled: true, page, pageSize: 100 }, signal)
    for (const item of result.items) {
      if (item.role !== 'admin' || !item.enabled || item.passwordKind !== 'regular') continue
      if (sole && item.id !== sole) return null
      sole = item.id
    }
    if (all || !result.items.length || page * result.pageSize >= result.total) return sole
  }
}

export const api = {
  async list(params: Query, signal: AbortSignal) {
    const data = await fetchPage(params, signal)
    if (data.stats.soleAdminId === undefined) {
      data.stats.soleAdminId = await legacySoleAdmin(data, signal)
    }
    return data
  },
  detail: (r: Account) => request('GET', path(r), managedAccount),
  create: (data: Create) => request('POST', `${base}/accounts`, issued, { data }),
  update: (r: Account, data: Patch) =>
    request('PATCH', path(r), success, { revision: r.revision, data }),
  reset: (r: Account) =>
    request('POST', `${path(r)}/password-resets`, issued, { revision: r.revision }),
  resetDelivery: (id: string, deliveryId: string, signal: AbortSignal) =>
    request('GET', `${base}/accounts/${id}/password-resets/${deliveryId}`, delivery, { signal }),
  revoke: (r: Account) =>
    request('DELETE', `${path(r)}/client-sessions`, success, { revision: r.revision }),
  remove: (r: Account) => request('DELETE', path(r), success, { revision: r.revision }),
  current: () => request('GET', `${base}/sessions/current`, session),
  logout: () => request('DELETE', `${base}/sessions/current`, success),
  login: (data: Schema['Login']) => request('POST', `${base}/sessions`, session, { data }),
  setup: (data: Schema['Setup']) => request('POST', `${base}/setup`, success, { data }),
  password: (data: Schema['ChangePassword']) =>
    request('PUT', `${base}/password`, success, { data }),
  emailAvailability: (data: Schema['EmailAvailabilityRequest'], signal: AbortSignal) =>
    request('POST', `${base}/email-availability`, availability, { data, signal }),
  profile: () => request('GET', `${base}/profile`, profile),
  updateProfile: (revision: number, data: ProfilePatch) =>
    request('PATCH', `${base}/profile`, profile, { revision, data }),
  profileCode: (data: Schema['ProfileCodeRequest']) =>
    request('POST', `${base}/profile/email-codes`, success, { data }),
}

// Use the generated OpenAPI types for the public actions supplied by the console.
export type PublicPasswordActions = {
  sendCode: (data: Schema['CodeRequest']) => Promise<Schema['CodeRequestResult']>
  savePassword: (data: Schema['PasswordConfirmation']) => Promise<unknown>
}
