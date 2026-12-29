import { parse } from 'yaml'
export const authentication = { none: '无', token: 'Bearer 令牌', oauth: 'OAuth' }
export type Auth = keyof typeof authentication
export const sources = { user: '用户自行填写', admin: '管理员统一配置' }
export type Credential = {
  source: keyof typeof sources
  ref?: string
  configured?: boolean
  input?: string
}
export type Pair = { key: string; value: string; secret?: Credential }
export const newCredential = (): Credential => ({ source: 'user' })
export const newPair = (): Pair => ({ key: '', value: '' })
export type Mcp = {
  mode: 'mcpServer'
  serverName: string
  transport: 'streamable-http' | 'stdio'
  url: string
  auth: Auth
  token: Credential
  scope: string
  clientId: string
  requestTimeoutMs?: number
  authorizationTimeoutMs?: number
  reconnect?: {
    enabled?: boolean
    initialDelayMs?: number
    maxDelayMs?: number
    maxAttempts?: number
  }
  headers: Pair[]
  command: string
  args: string[]
  env: Pair[]
  cwd: string
  toolLoading?: 'eager' | 'on-demand'
  startupTimeoutMs?: number
  toolCallTimeoutMs?: number
  closeTimeoutMs?: number
}
export function blankMcp(): Mcp {
  return {
    mode: 'mcpServer',
    serverName: '',
    transport: 'streamable-http',
    url: '',
    auth: 'none',
    token: newCredential(),
    clientId: '',
    scope: '',
    headers: [],
    command: '',
    args: [],
    env: [],
    cwd: '',
  }
}
export function credentialKey(name: string) {
  return name
    .trim()
    .toUpperCase()
    .replace(/[^A-Z0-9_]/g, '_')
}
function activeRows(rows: Pair[]) {
  return rows.filter((r) => r.key.trim() || r.value || r.secret)
}
const argsOf = (m: Mcp) => m.args.map((a) => a.trim()).filter(Boolean)
const refOf = (m: Mcp, c: Credential, field: string) =>
  c.ref ?? credentialKey('MCP_' + m.serverName.trim() + '_' + field)
const reference = (ref: string) => '$' + '{credential:' + ref + '}'
function pairs(m: Mcp, prefix: 'HEADER' | 'ENV', rows: Pair[]) {
  return Object.fromEntries(
    activeRows(rows).map((r) => {
      const key = r.key.trim()
      return [key, r.secret ? reference(refOf(m, r.secret, prefix + '_' + key)) : r.value]
    }),
  )
}

// Only the active transport contributes credentials to the catalog and the DSH patch.
export function credentials(m: Mcp) {
  const local = m.transport === 'stdio'
  const items: { label: string; ref: string; credential: Credential }[] = []
  if (!local && m.auth === 'token')
    items.push({ label: 'Bearer 令牌', ref: refOf(m, m.token, 'TOKEN'), credential: m.token })
  for (const { key, secret } of local ? m.env : m.headers) {
    if (!secret) continue
    items.push({
      label: (local ? '环境变量 ' : '请求头 ') + key.trim(),
      ref: refOf(m, secret, (local ? 'ENV_' : 'HEADER_') + key.trim()),
      credential: secret,
    })
  }
  return items
}
export function usesSecretHeader(m: Mcp) {
  return m.transport === 'streamable-http' && m.auth === 'none' && m.headers.some((h) => h.secret)
}
// Object key order is immaterial, but local command arguments retain their order.
function normalizedConfig(m: Mcp) {
  return JSON.stringify(mcpConfig(m), (_, value) =>
    value && typeof value === 'object' && !Array.isArray(value)
      ? Object.fromEntries(
          Object.keys(value)
            .sort()
            .map((key) => [key, value[key]]),
        )
      : value,
  )
}

export function connectionChanged(m: Mcp, old: Mcp) {
  if (normalizedConfig(m) !== normalizedConfig(old)) return true
  const previous = new Map(credentials(old).map((c) => [c.ref, c.credential.source]))
  const next = credentials(m)
  return (
    previous.size !== next.length ||
    next.some(
      ({ ref, credential }) =>
        credential.source !== previous.get(ref) || !!credential.input?.trim(),
    )
  )
}

export function mcpConfig(m: Mcp) {
  const serverName = m.serverName.trim()
  const common = {
    serverName,
    transport: m.transport,
    toolLoading: m.toolLoading,
    startupTimeoutMs: m.startupTimeoutMs,
    toolCallTimeoutMs: m.toolCallTimeoutMs,
    closeTimeoutMs: m.closeTimeoutMs,
    reconnect: m.reconnect,
  }
  if (m.transport === 'stdio')
    return {
      ...common,
      command: m.command.trim(),
      args: argsOf(m),
      env: pairs(m, 'ENV', m.env),
      ...(m.cwd.trim() && { cwd: m.cwd.trim() }),
    }
  const headers = pairs(m, 'HEADER', m.headers)
  if (m.auth === 'token') headers.Authorization = 'Bearer ' + reference(refOf(m, m.token, 'TOKEN'))
  return {
    ...common,
    url: m.url.trim(),
    headers,
    ...(m.auth === 'oauth' && {
      oauth: {
        credentialKey: 'mcp-client/' + serverName,
        requestTimeoutMs: m.requestTimeoutMs ?? undefined,
        authorizationTimeoutMs: m.authorizationTimeoutMs ?? undefined,
        ...(m.clientId.trim() && { clientId: m.clientId.trim() }),
        ...(m.scope.trim() && { scope: m.scope.trim() }),
      },
    }),
  }
}
export function mcpPatch(m: Mcp) {
  return [
    {
      insert: [
        {
          id: 'mcp-server-' + m.serverName.trim(),
          name: '@deepseek-ai/dsh-mcp-manager/server',
          config: mcpConfig(m),
        },
      ],
    },
  ]
}
export const timeouts = ['startupTimeoutMs', 'toolCallTimeoutMs', 'closeTimeoutMs'] as const
export const oauthTimeouts = ['requestTimeoutMs', 'authorizationTimeoutMs'] as const
export const reconnectKeys = ['initialDelayMs', 'maxDelayMs', 'maxAttempts'] as const
export function checkMcp(m: Mcp) {
  const issues: Record<string, string> = {}
  const name = m.serverName.trim()
  const local = m.transport === 'stdio'
  if (!/^[a-zA-Z0-9_-]{1,32}$/.test(name))
    issues.key = '使用 1 至 32 位英文字母、数字、下划线或连字符'
  else if (!local && m.auth === 'oauth' && !/^[a-z][a-z0-9-]*$/.test(name))
    issues.key = 'OAuth 名称须以小写字母开头，只用小写字母、数字和连字符'
  if (local) {
    if (!m.command.trim()) issues.command = '请输入本地启动命令'
  } else {
    const url = m.url.trim()
    if (!url) issues.url = '请输入 MCP 服务地址'
    else if (!/^https?:\/\/[^/\s]/i.test(url) || /\s/.test(url) || !URL.canParse(url))
      issues.url = '请输入以 http:// 或 https:// 开头的完整地址'
    else {
      const parsed = new URL(url)
      if (
        parsed.username ||
        parsed.password ||
        [...parsed.searchParams.keys()].some((k) => /token|secret|password|api[-_]?key/i.test(k))
      )
        issues.url = '服务地址不能包含凭据'
      else if (parsed.hash) issues.url = '请去掉地址中的 # 及后面的内容'
    }
  }
  const rows = activeRows(local ? m.env : m.headers)
  const missing = (c: Credential) =>
    c.source === 'admin' && (c.input ? !c.input.trim() : !c.configured)
  if (!local && m.auth === 'token' && missing(m.token))
    issues.token =
      m.token.configured === false
        ? '服务地址已变更，请重新填写管理员统一配置的令牌'
        : '请填写管理员统一配置的令牌'
  const refs = credentials(m).map((c) => c.ref)
  const keys = rows.map(({ key }) => credentialKey(key))
  if (
    rows.some(
      ({ key, value }) =>
        !/^[A-Za-z0-9_.-]+$/.test(key.trim()) ||
        ['__jsExpr', '__proto__', 'constructor', 'prototype'].includes(key.trim()) ||
        /[\r\n]/.test(value),
    )
  )
    issues.pairs = '请填写有效的名称及单行值'
  else if (new Set(keys).size !== keys.length || new Set(refs).size !== refs.length)
    issues.pairs = '名称重复或映射到同一凭据'
  else if (!local && m.auth !== 'none' && keys.includes('AUTHORIZATION'))
    issues.pairs = '已选择认证方式，请移除 Authorization 请求头'
  else if (
    rows.some(
      ({ key, value, secret }) =>
        !secret &&
        (/authorization|cookie|secret|token|password|api[-_]?key/i.test(key) ||
          /\$\{credential:/.test(value)),
    )
  )
    issues.pairs = '敏感字段请勾选“作为密钥”，Bearer 令牌请在认证中选择'
  else if (rows.some((r) => r.secret && missing(r.secret)))
    issues.pairs = rows.some((r) => r.secret?.configured === false && missing(r.secret))
      ? '配置已变更，请重新填写管理员统一配置的密钥'
      : '请填写管理员统一配置的密钥'
  const limits = !local && m.auth === 'oauth' ? [...timeouts, ...oauthTimeouts] : timeouts
  for (const k of limits)
    if (m[k] != null && (!Number.isInteger(m[k]) || m[k] < 1 || m[k] > 2147483647))
      issues.timeout = '超时应为 1 至 2147483647 之间的整数毫秒数'
  const r = m.reconnect ?? {}
  for (const k of reconnectKeys) {
    const value = r[k]
    if (value != null && (!Number.isInteger(value) || value < 1 || value > 2147483647))
      issues.timeout = '重连参数应为正整数，且不能超过 2147483647'
  }
  if ((r.initialDelayMs ?? 500) > (r.maxDelayMs ?? 30000))
    issues.timeout = '首次重连间隔不能超过最大间隔'
  return issues
}
function asMap(raw: unknown): Record<string, unknown> {
  if (!raw || typeof raw !== 'object' || Array.isArray(raw)) throw Error('请输入有效的服务配置对象')
  return raw as Record<string, unknown>
}
function rowsOf(o: unknown): Pair[] {
  return Object.entries(asMap(o ?? {})).map(([key, value]) => {
    if (typeof value !== 'string') throw Error('请求头和环境变量的值必须是字符串')
    const match = /^\$\{credential:([A-Za-z_]\w*)\}$/.exec(value)
    if (match) return { key, value: '', secret: { ...newCredential(), ref: match[1] } }
    return { key, value }
  })
}
export function readConnection(text: string): Mcp {
  return parseConnection(parse(text, { maxAliasCount: 0 }))
}
export function parseConnection(input: unknown): Mcp {
  let item = input
  if (Array.isArray(input)) {
    if (
      input.length !== 1 ||
      input[0]?.insert?.length !== 1 ||
      input[0].insert[0]?.name !== '@deepseek-ai/dsh-mcp-manager/server'
    )
      throw Error('一次只能导入一条独立的 MCP 服务配置')
    item = input[0].insert[0].config
  }
  const obj = asMap(item)
  let entry = obj
  if (obj.mcpServers) {
    const entries = Object.entries(asMap(obj.mcpServers))
    if (entries.length !== 1) throw Error('请一次只导入一个 MCP 服务')
    const [name, value] = entries[0]!
    entry = { ...asMap(value), serverName: name }
  }
  const m = blankMcp()
  const allowed = [
    'serverName',
    'url',
    'transport',
    'command',
    'args',
    'env',
    'cwd',
    'headers',
    'oauth',
    'toolLoading',
    'reconnect',
    ...timeouts,
  ]
  for (const k of Object.keys(entry))
    if (!allowed.includes(k)) throw Error('当前版本不支持字段 ' + k + '，请检查配置')
  const {
    serverName,
    transport = entry.command ? 'stdio' : 'streamable-http',
    url = '',
    command = '',
    cwd = '',
    args = [],
    toolLoading,
  } = entry
  if (typeof serverName !== 'string' || !serverName.trim()) throw Error('缺少 serverName')
  if (transport !== 'stdio' && transport !== 'streamable-http')
    throw Error('只支持 stdio 或 streamable-http')
  if (toolLoading !== undefined && toolLoading !== 'eager' && toolLoading !== 'on-demand')
    throw Error('请检查 toolLoading')
  if (
    typeof url !== 'string' ||
    typeof command !== 'string' ||
    typeof cwd !== 'string' ||
    !Array.isArray(args) ||
    args.some((a) => typeof a !== 'string' || /[\r\n]/.test(a))
  )
    throw Error('请检查地址、命令与参数的格式')
  if (
    transport === 'stdio'
      ? url || entry.headers || entry.oauth
      : command || cwd || args.length || entry.env
  )
    throw Error('请勿混用远程服务和本地命令字段')
  Object.assign(m, {
    serverName,
    transport,
    url,
    command,
    cwd,
    args,
    toolLoading,
    env: rowsOf(entry.env),
    headers: rowsOf(entry.headers),
  })
  for (const k of timeouts)
    if (entry[k] !== undefined) {
      if (typeof entry[k] !== 'number') throw Error('超时字段应为毫秒数')
      m[k] = entry[k]
    }
  if (entry.reconnect !== undefined) {
    const r = asMap(entry.reconnect)
    if (
      Object.keys(r).some((k) =>
        k === 'enabled'
          ? typeof r[k] !== 'boolean'
          : !reconnectKeys.some((a) => a === k) || typeof r[k] !== 'number',
      )
    )
      throw Error('请检查 reconnect 配置')
    m.reconnect = r
  }
  const bearer = /^Bearer \$\{credential:([A-Za-z_]\w*)\}$/
  const token = m.headers.find(
    (r) => r.key.toLowerCase() === 'authorization' && bearer.test(r.value),
  )
  if (token) {
    m.auth = 'token'
    m.token.ref = bearer.exec(token.value)![1]
    m.headers = m.headers.filter((r) => r !== token)
  }
  if (entry.oauth) {
    const oauth = asMap(entry.oauth)
    if (
      token ||
      Object.keys(oauth).some((k) =>
        oauthTimeouts.some((v) => v === k)
          ? typeof oauth[k] !== 'number'
          : !['credentialKey', 'clientId', 'scope'].includes(k) || typeof oauth[k] !== 'string',
      ) ||
      (oauth.credentialKey !== undefined && oauth.credentialKey !== 'mcp-client/' + serverName)
    )
      throw Error('请检查 OAuth 字段和凭据引用')
    for (const key of oauthTimeouts) if (typeof oauth[key] === 'number') m[key] = oauth[key]
    m.auth = 'oauth'
    m.clientId = String(oauth.clientId ?? '')
    m.scope = String(oauth.scope ?? '')
  }
  const first = Object.values(checkMcp(m))[0]
  if (first) throw Error(first)
  return m
}
