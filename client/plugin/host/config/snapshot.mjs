import { createHash } from 'node:crypto'

export const sha = (bytes) => createHash('sha256').update(bytes).digest('hex')
export const isDigest = (s) => typeof s === 'string' && /^[0-9a-f]{64}$/.test(s)
const identifier = /^[a-zA-Z0-9_.-]{1,192}$/
export function requireValid(ok, code = 'invalid_snapshot') {
  if (!ok) throw Object.assign(new Error(code), { code })
}

export function decode(bytes, identity) {
  const c = JSON.parse(new TextDecoder('utf-8', { fatal: true }).decode(bytes))
  requireValid(
    c.complete === true &&
      c.subjectId === identity &&
      typeof c.instanceId === 'string' &&
      identifier.test(c.instanceId),
  )
  requireValid([c.providers, c.extensions, c.credentialRefs].every(Array.isArray))
  const ids = new Set(),
    refs = new Set(),
    providers = new Set(c.providers)
  for (const item of [...c.providers, ...c.extensions]) {
    requireValid(typeof item.id === 'string' && identifier.test(item.id) && !ids.has(item.id))
    ids.add(item.id)
    requireValid(
      Number.isSafeInteger(item.revision) &&
        item.revision > 0 &&
        typeof item.key === 'string' &&
        item.key &&
        item.config &&
        typeof item.config === 'object' &&
        !Array.isArray(item.config),
    )
    if (providers.has(item)) {
      const { api, baseURL, models } = item.config
      requireValid(item.kind === 'provider' && ['openai-completions', 'openai-responses'].includes(api))
      const url = new URL(baseURL)
      requireValid(['http:', 'https:'].includes(url.protocol) && !url.username && !url.password && !url.hash)
      requireValid(Array.isArray(models) && models.length && models.every((m) => m.id && m.enabled === true))
    } else {
      requireValid(['connector', 'skill', 'plugin'].includes(item.kind) && item.version && item.versionId)
      if (item.kind === 'connector') {
        const { transport, credentialSources = {}, headers, env } = item.config
        requireValid(transport === 'stdio' || transport === 'streamable-http')
        const seen = new Set()
        for (const v of Object.values(transport === 'stdio' ? (env ?? {}) : (headers ?? {}))) {
          if (!v.includes('${credential:')) continue
          const alias = /^(?:Bearer )?\$\{credential:([^{}]+)\}$/.exec(v)?.[1]
          requireValid(alias && !seen.has(alias) && ['admin', 'user'].includes(credentialSources[alias]))
          requireValid((credentialSources[alias] === 'admin') === Object.hasOwn(item.refs ?? {}, alias))
          seen.add(alias)
        }
        requireValid(
          seen.size === Object.keys(credentialSources).length &&
            Object.keys(item.refs ?? {}).every((k) => seen.has(k)),
        )
      }
      for (const file of item.artifacts ?? []) {
        requireValid(
          isDigest(file.sha256) &&
            Number.isSafeInteger(file.size) &&
            file.size >= 0 &&
            file.fileKey &&
            !file.path.split(/[\\/]/).some((p) => !p || p === '..' || p === '.') &&
            !file.path.includes(':'),
        )
      }
    }
    for (const ref of Object.values(item.refs ?? {})) {
      requireValid(typeof ref === 'string' && identifier.test(ref) && !refs.has(ref))
      refs.add(ref)
    }
  }
  requireValid(refs.size === c.credentialRefs.length && c.credentialRefs.every((ref) => refs.delete(ref)))
  return c
}

// Do not grant the new target's credentials to a pinned, older installation.
export function plan(config, choices) {
  const selected = [...config.providers]
  for (const item of config.extensions) {
    const pref = choices[item.id]
    if (pref?.enabled && pref.versionId === item.versionId) selected.push(item)
  }
  const refs = selected.flatMap((r) => Object.values(r.refs ?? {}))
  return { selected, refs, fingerprint: sha(JSON.stringify(selected)) }
}

export function nativeRef(scope, ref) {
  return 'ONEPANEL_' + sha(JSON.stringify([scope, ref])).toUpperCase()
}
