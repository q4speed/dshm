import { inc } from 'semver'
import { blankTool, nativeFiles, nativeKey, type Tool } from '../extensions'
import type { Skill } from './skill'

type SkillTool = Tool & { data: Skill }
type FileChange = { path: string; action: '新增' | '修改' | '移除' }
export interface SkillRelease {
  item: SkillTool
  previous?: SkillTool
  changes: FileChange[]
  keptAttachments: number
}

export function findSkill(catalog: Tool[], name: string) {
  return catalog.find(
    (t): t is SkillTool =>
      t.perm === 'skills' && t.data?.mode === 'skillDirectory' && nativeKey(t) === name,
  )
}

function compareFiles(current: Tool, proposed: Tool) {
  const before = nativeFiles(current)
  const after = nativeFiles(proposed)
  const changes: FileChange[] = []
  for (const path of new Set([...Object.keys(before), ...Object.keys(after)])) {
    if (!Object.hasOwn(after, path)) changes.push({ path, action: '移除' })
    else if (!Object.hasOwn(before, path)) changes.push({ path, action: '新增' })
    else if (before[path] !== after[path]) changes.push({ path, action: '修改' })
  }
  return changes
}

export function planSkillRelease(
  catalog: Tool[],
  skill: Skill,
  description: string,
  folder: boolean,
): SkillRelease {
  const previous = findSkill(catalog, skill.name)
  if (previous?.builtIn) throw Error('标识“' + skill.name + '”已由系统内置技能使用，无法覆盖。')

  const keep = previous && !folder ? previous.data.files : undefined
  const base = previous ?? blankTool('skills')
  const item: SkillTool = {
    ...base,
    name: skill.body.match(/^#[ \t]+(.+)$/m)?.[1]?.trim() || previous?.name || skill.name,
    about: description,
    enabled: previous?.enabled ?? true,
    bytes: undefined,
    data: keep ? { ...skill, files: { ...keep } } : skill,
  }
  const changes = previous ? compareFiles(previous, item) : []
  if (previous && changes.length) {
    // The distribution version is independent of optional author metadata.
    const next = inc(previous.version, 'patch')
    if (!next) throw Error('当前分发版本无效，无法升级')
    item.version = next
  }
  return { previous, item, changes, keptAttachments: keep ? Object.keys(keep).length : 0 }
}
