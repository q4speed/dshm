import { request, ApiError, record, success } from '../http'
import type { components } from './schema'

type Schema = components['schemas']
export type Catalog = Schema['Catalog']
export type ProviderData = Schema['Provider']
export type ModelData = Schema['Model']
export type Change = Schema['Change']
export type Probe = Schema['Probe']
const base = '/api/v1/admin/models' as const
const root = `${base}/providers` as const
function model(x: unknown): x is ModelData {
  return (
    record(x) &&
    typeof x.id === 'string' &&
    typeof x.uuid === 'string' &&
    Array.isArray(x.input) &&
    typeof x.enabled === 'boolean'
  )
}
function provider(x: unknown): x is ProviderData {
  return (
    record(x) &&
    typeof x.providerId === 'string' &&
    typeof x.providerKey === 'string' &&
    typeof x.displayName === 'string' &&
    (x.kind === 'custom' || x.kind === 'catalog') &&
    typeof x.hasKey === 'boolean' &&
    typeof x.enabled === 'boolean' &&
    typeof x.updatedAt === 'string' &&
    typeof x.createdAt === 'string' &&
    Number.isSafeInteger(x.revision) &&
    !('apiKey' in x) &&
    record(x.config) &&
    typeof x.config.baseURL === 'string' &&
    typeof x.config.api === 'string' &&
    Array.isArray(x.config.models) &&
    x.config.models.every(model)
  )
}
function page(x: unknown): x is Schema['Page'] {
  return (
    record(x) &&
    Array.isArray(x.items) &&
    x.items.every(provider) &&
    Number.isSafeInteger(x.total) &&
    Number.isSafeInteger(x.providerCount) &&
    Number.isSafeInteger(x.enabledCount) &&
    Array.isArray(x.providerKeys)
  )
}
function catalog(x: unknown): x is Catalog {
  return (
    record(x) &&
    Array.isArray(x.catalog) &&
    x.catalog.every(
      (item) => record(item) && typeof item.id === 'string' && Array.isArray(item.models),
    ) &&
    Array.isArray(x.reservedIds) &&
    record(x.protocols)
  )
}
function report(x: unknown): x is Schema['Report'] {
  return (
    record(x) &&
    Number.isSafeInteger(x.elapsedMs) &&
    (x.items === undefined ||
      (Array.isArray(x.items) && x.items.every((id) => typeof id === 'string')))
  )
}
export const api = {
  catalog: (signal?: AbortSignal) => request('GET', `${base}/catalog`, catalog, { signal }),
  list: (params: Record<string, string | number>, signal?: AbortSignal) =>
    request('GET', root, page, { params, signal }),
  get: (id: string, signal?: AbortSignal) =>
    request('GET', `${root}/${encodeURIComponent(id)}`, provider, { signal }),
  save: (data: Change, id?: string, revision?: number) =>
    id
      ? request('PUT', `${root}/${id}`, provider, { data, revision })
      : request('POST', root, provider, { data }),
  toggle: (id: string, revision: number, enabled: boolean) =>
    request('PATCH', `${root}/${id}`, provider, { data: { enabled }, revision }),
  remove: (id: string, revision: number) =>
    request('DELETE', `${root}/${id}`, success, {
      revision,
    }),
  probe: (data: Probe, revision?: number, signal?: AbortSignal) =>
    request('POST', data.modelKey ? `${base}/tests` : `${base}/discoveries`, report, {
      revision,
      data,
      signal,
    }),
}
const messages: Record<string, string> = {
  provider_key_taken: '此 Provider ID 已被占用',
  provider_not_ready: '请先配置密钥并启用至少一个模型',
  new_key_required: '地址或协议已更改，请重新填写或清除原密钥',
  api_key_required: '请先填写 API 密钥',
  credential_unavailable: '无法访问已保存的密钥，请检查实例密钥文件',
  revision_conflict: '配置已被其他管理员修改，请刷新后重试',
  not_found: '提供商已删除，请刷新列表',
  validation_failed: '请检查提供商、模型参数及重复的模型 ID',
  body_too_large: '配置过大，请减少模型数量',
  endpoint_blocked: '服务端无法访问此地址，请使用可访问的内网或公网地址',
  upstream_timeout: '请求超时，请检查 API 地址和网络',
  upstream_auth: '认证失败，请检查密钥和模型权限',
  upstream_not_found: '未找到模型或接口，请检查 API 地址和协议',
  upstream_rate_limit: '提供商请求限流，请稍后重试',
  upstream_invalid: '返回格式与所选 API 协议不符',
  upstream_unavailable: '无法连接提供商，请检查地址、网络和证书',
  upstream_rejected: '提供商拒绝请求，请检查模型、协议和账号额度',
  no_models: '未获取到可用模型，可手动添加',
  network_error: '网络异常，请稍后重试',
}
export function failure(e: unknown) {
  return (e instanceof ApiError && messages[e.code]) || '操作失败，请稍后重试'
}
