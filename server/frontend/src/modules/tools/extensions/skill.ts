import { parse, stringify } from 'yaml'

export interface Skill {
  mode: 'skillDirectory'
  name: string
  whenToUse: string
  modelInvocable: boolean
  userInvocable: boolean
  extra: Record<string, unknown>
  /** Preserve comments, unknown fields, and omitted defaults when viewing imported files. */
  original?: string
  body: string
  files: Record<string, string>
}

export function blankSkill(): Skill {
  return {
    mode: 'skillDirectory',
    name: '',
    whenToUse: '',
    modelInvocable: true,
    userInvocable: true,
    extra: {},
    body: '',
    files: {},
  }
}

export function skillFile(s: Skill, description: string) {
  const fields = {
    name: s.name.trim(),
    description: description.trim(),
    ...(s.whenToUse.trim() && { whenToUse: s.whenToUse.trim() }),
    'disable-model-invocation': !s.modelInvocable,
    'user-invocable': s.userInvocable,
    ...s.extra,
  }
  return '---\n' + stringify(fields, { lineWidth: 0 }) + '---\n' + s.body.trim() + '\n'
}

function flag(value: unknown, field: string, fallback: boolean) {
  if (value === undefined) return fallback
  if (typeof value === 'object') throw Error(field + ' 必须是布尔值')
  if (/^(1|true|on|yes)$/i.test(String(value))) return true
  if (/^(0|false|off|no)$/i.test(String(value))) return false
  throw Error(field + ' 必须是布尔值')
}

export function validPath(path: string) {
  return (
    !!path &&
    !/[\\:]/.test(path) &&
    ![...path].some((c) => c.charCodeAt(0) < 32) &&
    !path
      .split('/')
      .some((p) => !p || ['.', '..', '__proto__', 'constructor', 'prototype'].includes(p))
  )
}

export async function importSkill(files: File[], folder: boolean) {
  if (!folder && (files.length !== 1 || !/\.md$/i.test(files[0]!.name)))
    throw Error('请选择一个 Markdown 技能文件（.md）')
  const paths = files.map((f) =>
    folder ? f.webkitRelativePath.split('/').slice(1).join('/') : 'SKILL.md',
  )
  if (!paths.includes('SKILL.md')) throw Error('请选择根目录包含 SKILL.md 的技能文件夹')
  if (files.length > 200 || files.reduce((n, f) => n + f.size, 0) > 4 * 1024 * 1024)
    throw Error('支持最多 200 个文件，总大小不超过 4 MB')
  const resources: Record<string, string> = {}
  for (const [index, file] of files.entries()) {
    const path = paths[index]!
    if (path.split('/').some((p) => p.startsWith('.'))) continue
    if (!validPath(path) || Object.hasOwn(resources, path))
      throw Error('文件路径不合法或重复 · ' + path)
    if (path.endsWith('/SKILL.md')) throw Error('请一次选择一个技能文件夹')
    try {
      const text = new TextDecoder('utf-8', { fatal: true }).decode(await file.arrayBuffer())
      if (text.includes('\0')) throw Error()
      resources[path] = text
    } catch {
      throw Error('仅支持 UTF-8 文本附件 · ' + path)
    }
  }
  const original = resources['SKILL.md'] ?? ''
  const match = /^---[ \t]*\n([\s\S]*?)\n---[ \t]*(?:\n|$)([\s\S]*)$/.exec(
    original.replace(/\r\n?/g, '\n'),
  )
  if (!match) throw Error('SKILL.md 需要以两行 --- 包围的 YAML 头开头')
  let data
  try {
    data = parse(match[1]!, { maxAliasCount: 0 })
  } catch {
    throw Error('无法解析 SKILL.md 的 YAML 文件头，请检查格式')
  }
  if (!data || typeof data !== 'object' || Array.isArray(data))
    throw Error('请检查 SKILL.md 的 YAML 头')
  const {
    name,
    description,
    whenToUse,
    'disable-model-invocation': disable,
    'user-invocable': user,
    ...extra
  } = data
  if (
    typeof name !== 'string' ||
    !name.trim() ||
    typeof description !== 'string' ||
    !description.trim()
  )
    throw Error('SKILL.md 需要填写 name 和 description')
  if (!/^[a-z0-9]+(?:-[a-z0-9]+)*$/.test(name))
    throw Error('技能标识 name 只能使用小写字母、数字和单个连字符分隔')
  if (!match[2]!.trim()) throw Error('技能正文不能为空')
  if (
    ['userInvocable', 'disableModelInvocation', 'modelInvocable'].some((k) =>
      Object.hasOwn(extra, k),
    )
  )
    throw Error('请使用 DSH 的 user-invocable 和 disable-model-invocation 字段')
  if (whenToUse != null && typeof whenToUse !== 'string') throw Error('whenToUse 需要填写文本')
  if (
    'metadata' in extra &&
    (!extra.metadata || typeof extra.metadata !== 'object' || Array.isArray(extra.metadata))
  )
    throw Error('metadata 必须为对象')
  delete resources['SKILL.md']
  const skill: Skill = {
    mode: 'skillDirectory',
    name,
    original,
    whenToUse: whenToUse ?? '',
    extra,
    body: match[2]!.trim(),
    files: resources,
    modelInvocable: !flag(disable, 'disable-model-invocation', false),
    userInvocable: flag(user, 'user-invocable', true),
  }
  return { skill, description: description.trim() }
}
