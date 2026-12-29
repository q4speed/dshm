import { ref, provide, inject, type InjectionKey, type Ref } from 'vue'
import { ElMessage } from 'element-plus'
import { api, message, type Item } from '@/api/tools/extensions'
import { blankTool, type Tool, type Category, nativeKey } from './extensions'
import { blankSkill } from './extensions/skill'
import { type Mcp, credentials, mcpConfig, parseConnection } from './extensions/mcp'
import { type Manifest, humanSize } from './extensions/bundle'
const key: InjectionKey<Ref<Tool[]>> = Symbol('extension catalog')
export function provideCatalog() {
  const tools = ref<Tool[]>([])
  provide(key, tools)
  return tools
}
export function useCatalog() {
  return inject(key)!
}
const categories: Record<Item['kind'], Category> = {
  connector: 'connectors',
  plugin: 'plugins',
  skill: 'skills',
}
export function fromServer(row: Item): Tool {
  const config = row.config
  const t: Tool = {
    ...blankTool(categories[row.kind]),
    id: row.extensionId,
    revision: row.revision,
    icon: row.icon as Tool['icon'],
    version: row.version,
    name: row.displayName,
    about: row.description || '安装包未提供说明',
    clientRange: row.clientVersionRange,
    enabled: row.enabled,
    builtIn: ['builtin', 'preinstalled'].includes(row.origin),
    publishedAt: row.publishedAt,
    bytes: row.sizeBytes,
  }
  if (row.kind === 'connector') {
    const { auth, credentialSources, ...native } = config
    const m = parseConnection({ ...native, serverName: row.nativeKey })
    if (auth && auth !== m.auth) throw Error('invalid authentication')
    const sources = credentialSources as Record<string, 'admin' | 'user'> | undefined
    for (const { ref, credential } of credentials(m)) {
      if (sources?.[ref] !== 'admin') continue
      credential.source = 'admin'
      const local = m.transport === 'stdio'
      const field = (local ? m.env : m.headers).find((f) => f.secret === credential)
      const slot = field
        ? local
          ? 'env:' + field.key
          : 'header:' + field.key.toLowerCase()
        : 'bearer'
      credential.configured = !!row.configuredSlots?.includes(slot)
    }
    t.data = m
  } else if (row.kind === 'skill') {
    const { 'SKILL.md': original, ...files } = row.files ?? {}
    t.data = {
      ...blankSkill(),
      original,
      files,
      name: row.nativeKey,
      whenToUse: String(config.whenToUse ?? ''),
      modelInvocable: config['disable-model-invocation'] !== true,
      userInvocable: config['user-invocable'] !== false,
    }
  } else {
    const manifest = {
      ...config,
      name: row.nativeKey,
      description: row.description,
      version: row.version,
    } as Manifest
    const patch = manifest.dsh.bundle.patch
    t.data = {
      mode: 'bundle',
      manifest,
      filename: row.filename || '随客户端提供',
      size: row.sizeBytes ? humanSize(row.sizeBytes) : '随客户端提供',
      patches: (Array.isArray(patch) ? patch : [patch]).map((p) => p.replace(/^\.\//, '')),
    }
  }
  return t
}
export function connector(m: Mcp, temporary?: string[]) {
  const { serverName, ...config } = mcpConfig(m)
  if ('oauth' in config && config.oauth) Reflect.deleteProperty(config.oauth, 'credentialKey')
  const refs = credentials(m)
  const credentialSources = Object.fromEntries(refs.map((c) => [c.ref, c.credential.source]))
  const secrets: Record<string, string> = Object.create(null)
  let i = 0
  for (const { credential, ref } of refs) {
    const value = credential.source === 'admin' ? credential.input : temporary?.[i++]
    if (value) secrets[ref] = value
  }
  return {
    nativeKey: serverName,
    secrets,
    config: { ...config, auth: m.transport === 'stdio' ? undefined : m.auth, credentialSources },
  }
}
export async function loadOne(tools: Ref<Tool[]>, t: Tool) {
  const next = fromServer(await api.detail(t.id))
  tools.value = tools.value.map((old) => (old.id === t.id ? next : old))
  return next
}
export async function write(tools: Ref<Tool[]>, op: () => Promise<unknown>) {
  try {
    await op()
    tools.value = (await api.list()).items.map(fromServer)
    return true
  } catch (e) {
    ElMessage.error(message(e))
    return false
  }
}
export async function publishImport(tools: Ref<Tool[]>, t: Tool, files: File[], folder: boolean) {
  const data = new FormData()
  if (t.data?.mode === 'bundle') data.append(files[0]!.name, files[0]!)
  else if (t.data?.mode === 'skillDirectory') {
    const content = { 'SKILL.md': t.data.original!, ...(folder ? t.data.files : {}) }
    for (const [path, text] of Object.entries(content)) data.append(path, new Blob([text]), 'file')
  } else return false
  return write(tools, () =>
    api.upload(
      t.id,
      t.revision,
      t.perm === 'skills' ? 'skill' : 'plugin',
      nativeKey(t),
      t.version,
      folder,
      data,
    ),
  )
}
