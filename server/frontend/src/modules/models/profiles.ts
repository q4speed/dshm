import type { Catalog, ProviderData } from '@/api/models/providers'
type Protocol = ProviderData['config']['api']
export const protocols: Record<Protocol, string> = {
  'openai-completions': 'OpenAI Chat Completions',
  'openai-responses': 'OpenAI Responses',
}
export type Row = {
  uuid?: string
  id: string
  name?: string
  contextWindow?: number | string
  maxTokens?: number | string
  input?: string[]
  reasoningEfforts?: Record<string, string | null>
  systemPromptUpdate?: string
  toolUpdate?: string
  description?: string
  disabled?: boolean
}
export type Retry = {
  mode: 'normal' | 'always'
  maxRetries?: number
  retryableCodes?: string[]
  backoff?: { initialDelayMs?: number; maxDelayMs?: number; jitterRatio?: number }
}
export type Provider = {
  providerId?: string
  revision?: number
  id: string
  kind: 'catalog' | 'custom'
  displayName: string
  api: Protocol
  baseURL: string
  hasKey: boolean
  enabled: boolean
  updated: number
  models: Row[]
  retryPolicy?: Retry
}

export const directory: Catalog['catalog'] = []
export const reservedIds = new Set<string>()
export function loadCatalog(data: Catalog) {
  directory.splice(0, directory.length, ...data.catalog)
  reservedIds.clear()
  for (const id of data.reservedIds) reservedIds.add(id)
}
export const catalog = (id: string) => directory.find((x) => x.id === id)
export const title = (p: Provider) => p.displayName.trim() || catalog(p.id)?.name || p.id
export const address = (p: Provider) => p.baseURL.trim() || catalog(p.id)?.baseURL || ''
const keyRef = (id: string) =>
  // DSH also ships a pi-ai route named deepseek. Keep its credential distinct from the native one.
  id === 'deepseek'
    ? 'DSH__DEEPSEEK_API_KEY'
    : id.toUpperCase().replace(/[^A-Z0-9]+/g, '_') + '_API_KEY'
export const keyHint = (p: Provider) => catalog(p.id)?.env[0] || keyRef(p.id)
export const enabledModels = (p: Provider) => p.models.filter((m) => !m.disabled)
export const inputs = (m: Row) => m.input ?? ['text']
export const clone = <T>(value: T): T => JSON.parse(JSON.stringify(value))
export const levels = ['off', 'minimal', 'low', 'medium', 'high', 'xhigh', 'max']
function capacity(v?: string | number) {
  const s = String(v ?? '').trim()
  if (!s) return undefined
  const parts = /^(\d+(?:\.\d+)?)([km])?$/i.exec(s)
  if (!parts) return NaN
  const n = Number(parts[1]) * (parts[2]?.toUpperCase() === 'K' ? 1000 : parts[2] ? 1000000 : 1)
  return Math.abs(n - Math.round(n)) < 1e-6 ? Math.round(n) : n
}
export function capacityText(v?: string | number) {
  return typeof v !== 'number'
    ? v
    : v % 1000000 === 0
      ? v / 1000000 + 'M'
      : v % 1000 === 0
        ? v / 1000 + 'K'
        : String(v)
}
export function duplicateModelIds(rows: Row[]) {
  const seen = new Set<string>()
  const duplicates = new Set<string>()
  for (const row of rows) {
    const id = row.id.trim()
    if (seen.has(id)) duplicates.add(id)
    seen.add(id)
  }
  return duplicates
}
export function rowError(m: Row, duplicates: ReadonlySet<string>) {
  const id = m.id.trim()
  if (!id) return '请填写模型 ID'
  const chars = Array.from(id)
  if (chars.length > 512 || chars.some((c) => c.charCodeAt(0) < 32 || c.charCodeAt(0) === 127))
    return '模型 ID 最多 512 个字符，不能包含控制字符'
  if (duplicates.has(id)) return '同一提供商内的模型 ID 不能重复'
  for (const field of ['contextWindow', 'maxTokens'] as const) {
    const n = capacity(m[field])
    if (n !== undefined && (!Number.isSafeInteger(n) || n < 1))
      return (
        (field === 'contextWindow' ? '上下文窗口' : '最大输出 token 数') +
        '须为正整数，可用 256K 或 1M'
      )
  }
  const efforts = Object.entries(m.reasoningEfforts ?? {})
  if (m.reasoningEfforts && !efforts.some(([level]) => level !== 'off'))
    return '请添加至少一个 Off 以外的档位'
  if (efforts.some(([l]) => !levels.includes(l))) return '请选择有效的推理等级'
  if (efforts.some(([l, v]) => l !== 'off' && !v?.trim())) return '请填写推理等级对应的 API 参数值'
  return ''
}
export function newProvider(id = '', custom = false): Provider {
  const preset = custom ? undefined : catalog(id)
  return {
    id,
    kind: custom ? 'custom' : 'catalog',
    displayName: preset?.name ?? '',
    api: preset?.api ?? 'openai-completions',
    baseURL: '',
    enabled: true,
    hasKey: false,
    updated: Date.now(),
    models: [],
  }
}
export function normalize(m: Row) {
  const fields = { ...m }
  delete fields.disabled
  delete fields.uuid
  return {
    ...fields,
    id: m.id.trim(),
    name: m.name?.trim() || undefined,
    contextWindow: capacity(m.contextWindow),
    maxTokens: capacity(m.maxTokens),
  }
}
// This projection is only a preview of DSH settings. Credentials travel separately.
export function settings(list: Provider[]) {
  const result: Record<string, unknown> = {}
  const providers: Record<string, unknown> = Object.create(null)
  for (const p of list) {
    if (!p.enabled || !Object.hasOwn(protocols, p.api)) continue
    const models = enabledModels(p)
    if (!models.length) continue
    const entry = catalog(p.id)
    if (p.kind === 'catalog' ? entry?.api !== p.api : reservedIds.has(p.id)) continue
    // Built-ins can inherit the address and protocol. Always list the selected models explicitly.
    const inherit = entry?.builtin
    providers[p.id] = {
      ...(inherit
        ? {}
        : { displayName: entry?.name || p.displayName.trim() || undefined, api: p.api }),
      ...(p.hasKey ? { apiKeyEnv: keyRef(p.id) } : {}),
      baseURL: inherit ? p.baseURL.trim() || undefined : address(p),
      models: models.map(normalize),
      retryPolicy: p.retryPolicy,
    }
  }
  if (Object.keys(providers).length) result['llm-pi-ai'] = { providers }
  return result
}
