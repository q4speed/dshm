import { gt } from 'semver'
import { blankTool, nativeKey, type Tool } from '../extensions'
import type { Bundle } from './bundle'

type Plugin = Tool & { data: Bundle }
export interface BundleRelease {
  item: Plugin
  previous?: Plugin
}

export function planBundleRelease(catalog: Tool[], data: Bundle): BundleRelease {
  const { name, version, description } = data.manifest
  const previous = catalog.find(
    (t): t is Plugin => t.data?.mode === 'bundle' && nativeKey(t) === name,
  )
  if (previous?.builtIn) throw Error('系统内置插件“' + previous.name + '”随客户端更新，无法覆盖。')
  if (previous && !gt(version, previous.version))
    throw Error(
      '已收录 ' +
        name +
        ' v' +
        previous.version +
        '，请选择版本高于 ' +
        previous.version +
        ' 的安装包。',
    )
  return {
    previous,
    item: {
      ...(previous ?? blankTool('plugins')),
      name: previous?.name || name,
      version,
      about: description?.trim() || '安装包未提供说明',
      enabled: previous?.enabled ?? true,
      publishedAt: Math.floor(Date.now() / 1000),
      data,
    },
  }
}
