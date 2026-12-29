import { ApiError, request, record, success } from '../http'
import type { components } from './schema'
export type Item = components['schemas']['Extension']
const base = '/api/v1/admin/extensions' as const
function valid(v: unknown): v is Item {
  return (
    record(v) &&
    typeof v.extensionId === 'string' &&
    typeof v.versionId === 'string' &&
    Number.isSafeInteger(v.revision) &&
    ['connector', 'skill', 'plugin'].includes(String(v.kind)) &&
    typeof v.nativeKey === 'string' &&
    typeof v.displayName === 'string' &&
    typeof v.enabled === 'boolean' &&
    typeof v.version === 'string' &&
    record(v.config)
  )
}
function page(v: unknown): v is { items: Item[] } {
  return record(v) && Array.isArray(v.items) && v.items.every(valid)
}
function saved(v: unknown): v is { extensionId: string } {
  return record(v) && typeof v.extensionId === 'string'
}
function tested(v: unknown): v is { tools: string[]; authorizationRequired?: boolean } {
  return record(v) && Array.isArray(v.tools) && v.tools.every((t) => typeof t === 'string')
}
export const api = {
  list: (signal?: AbortSignal) => request('GET', `${base}/items`, page, { signal }),
  detail: (id: string) => request('GET', `${base}/items/${id}`, valid),
  change: (id: string, revision: number, enabled?: boolean) =>
    request(enabled === undefined ? 'DELETE' : 'PATCH', `${base}/items/${id}`, success, {
      revision,
      data: enabled === undefined ? undefined : { enabled },
    }),
  save: (id: string, revision: number, data: unknown) =>
    request(id ? 'PUT' : 'POST', id ? `${base}/connectors/${id}` : `${base}/connectors`, saved, {
      revision,
      data,
    }),
  test: (id: string, revision: number, data: unknown, signal: AbortSignal) =>
    request('POST', `${base}/tests`, tested, {
      revision,
      data,
      params: id ? { extensionId: id } : undefined,
      signal,
    }),
  upload: (
    id: string,
    revision: number,
    kind: string,
    nativeKey: string,
    version: string,
    folder: boolean,
    data: FormData,
  ) =>
    request('POST', `${base}/imports`, saved, {
      revision,
      data,
      params: { ...(id && { extensionId: id }), kind, nativeKey, version, folder },
    }),
}
const messages: Record<string, string> = {
  revision_conflict: '扩展已发生变化，请刷新列表后重新操作',
  not_found: '扩展已被删除，请刷新列表',
  extension_exists: '标识已被占用，请检查扩展列表',
  extension_protected: '系统内置扩展不允许此操作',
  extension_invalid: '连接器配置有误，请检查名称、地址、凭据引用和高级参数',
  endpoint_required: '请先将内置连接器的 URL 改为企业 MCP 服务地址',
  credential_required: '请重新填写管理员凭据，变更目标或密钥字段后不能沿用原值',
  credential_unavailable: '无法读取管理员凭据，请检查服务端密钥',
  package_invalid: '文件格式或包内路径不符合要求，请检查后重试',
  dependency_missing: '缺少离线依赖或版本不匹配，请将所需依赖打包后重新导入',
  higher_version_required: '请导入版本更高的插件包',
  asset_unavailable: '无法读取扩展文件，请检查服务端存储',
  https_required: '携带凭据测试时，请使用 HTTPS 地址',
  probe_auth: '认证失败，请检查凭据和服务权限',
  probe_failed: '无法连接 MCP 服务，请检查地址、网络、证书和访问权限',
  probe_invalid: '服务未返回有效的 MCP 响应',
  client_test_required: '请在客户端完成授权并测试连接',
  network_error: '网络请求失败，请检查网络后重试',
}
export function message(error: unknown) {
  if (
    error instanceof ApiError &&
    error.code === 'dependency_missing' &&
    error.field?.startsWith('/dependencies/')
  ) {
    const dep = error.field
      .slice('/dependencies/'.length)
      .replaceAll('~1', '/')
      .replaceAll('~0', '~')
    return '离线依赖缺失或版本不符，请随包提供 ' + dep
  }
  if (error instanceof ApiError)
    return messages[error.code] ?? '操作失败，请求标识 ' + (error.requestId ?? error.code)
  return '扩展配置无法读取，请检查文件或刷新列表'
}
