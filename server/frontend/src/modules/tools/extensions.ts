import type { IconValue, Preset } from '@/components/icons/catalog'
import { stringify } from 'yaml'
import { blankSkill, skillFile, type Skill } from './extensions/skill'
import { blankMcp, credentials, mcpPatch, type Mcp } from './extensions/mcp'
import { type Bundle, humanSize } from './extensions/bundle'
export const categories = { skills: '技能', connectors: '连接器', plugins: '插件' } as const
export type Category = keyof typeof categories
export const defaultIcons: Record<Category, Preset> = {
  connectors: { type: 'preset', name: 'network', color: 'teal' },
  skills: { type: 'preset', name: 'notes', color: 'violet' },
  plugins: { type: 'preset', name: 'files', color: 'blue' },
}
export type Payload = Skill | Mcp | Bundle
export type Tool = {
  id: string
  revision: number
  bytes?: number
  perm: Category
  icon?: IconValue
  kind: (typeof categories)[Category]
  name: string
  version: string
  clientRange: string
  about: string
  readonly builtIn: boolean
  enabled: boolean
  data: Payload | null
  publishedAt: number
}

export function displayVersion(t: Tool) {
  return t.perm === 'connectors' ? t.version : 'v' + t.version
}

export function canEdit(t: Tool) {
  return t.perm === 'connectors'
}

export function missingAdminCredential(t: Tool) {
  return (
    t.data?.mode === 'mcpServer' &&
    credentials(t.data).some(
      ({ credential }) => credential.source === 'admin' && !credential.configured,
    )
  )
}

export function canToggle(t: Tool) {
  return !t.builtIn || t.perm === 'connectors'
}

export function canDelete(t: Tool) {
  return !t.builtIn
}

export function nativeKey(t: Tool) {
  const d = t.data
  if (!d) return ''
  if (d.mode === 'skillDirectory') return d.name.trim()
  if (d.mode === 'mcpServer') return d.serverName.trim()
  return d.manifest.name
}
export function access(t: Tool) {
  return t.data?.mode === 'mcpServer' && t.data.transport === 'stdio' ? '本地命令' : 'URL'
}
export function nativeFiles(t: Tool): Record<string, string> {
  const d = t.data
  if (!d) return {}
  if (d.mode === 'skillDirectory')
    return { 'SKILL.md': d.original ?? skillFile(d, t.about), ...d.files }
  if (d.mode === 'mcpServer')
    return { 'cordis.patch.yml': stringify(mcpPatch(d), { lineWidth: 0 }) }
  return { 'package.json': JSON.stringify(d.manifest, null, 2) }
}
export function artifactSize(t: Tool) {
  if (t.data?.mode === 'bundle') return t.data.size
  if (t.data?.mode === 'skillDirectory')
    return t.bytes === undefined
      ? humanSize(new Blob(Object.values(nativeFiles(t))).size)
      : humanSize(t.bytes)
  return ''
}
export function blankTool(perm: Category): Tool {
  return {
    id: '',
    revision: 0,
    perm,
    kind: categories[perm],
    name: '',
    version: perm === 'connectors' ? '1' : '1.0.0',
    clientRange: '1.x',
    about: '',
    builtIn: false,
    enabled: false,
    publishedAt: Math.floor(Date.now() / 1000),
    data: perm === 'skills' ? blankSkill() : perm === 'connectors' ? blankMcp() : null,
  }
}
