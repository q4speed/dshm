import { posix } from 'node:path'

export function violation(file, source) {
  const [area, name] = file.split('/')
  if (!source.startsWith('.') && !source.startsWith('@/')) {
    if (source.startsWith('/') || source.startsWith('~') || source.startsWith('#'))
      return 'use @/ or relative imports'
    if (area !== 'api' && /^axios($|\/)/.test(source)) return 'use src/api for HTTP'
    return
  }
  const specifier = source.split(/[?#]/, 1)[0]
  const target = posix
    .normalize(
      specifier.startsWith('@/') ? specifier.slice(2) : posix.join(posix.dirname(file), specifier),
    )
    .replace(/\/$/, '')
  const [next, other] = target.split('/')
  if (next === '..' || next === '.') return 'cannot import outside src'
  if (next === 'modules' && !(area === 'modules' && name === other) && file !== 'app/features.ts')
    return 'feature modules are private'
  if (area === 'download' && next === 'api' && other !== 'public')
    return 'portal may only call public API wrappers'
  if (area === 'modules' && /\.(scss|css|sass)$/.test(target))
    return 'keep feature styles scoped inside Vue components'
  if (next === 'api' && area === 'api' && file.split('/').length > 2) {
    const shared = /^api\/(http|schema)(?:\.d)?(?:\.ts)?$/.test(target)
    if (!shared && name !== other) return 'API wrappers cannot reference another feature'
  }
  if (next === 'app' && area !== 'app') return 'app is the composition root'
  if (next === 'layouts' && !['layouts', 'app'].includes(area))
    return 'only app may compose the console layout'
  if (next === 'download' && area !== 'download') return 'portal entry is isolated'
  if (['components', 'composables', 'shared'].includes(area) && next === 'api')
    return 'shared UI must not depend on API'
  if (area === 'api' && !['api', 'shared'].includes(next)) return 'API must not depend on views'
  if (area === 'modules' && next === 'api' && name !== other)
    return 'use the API wrapper in api/' + name
}
