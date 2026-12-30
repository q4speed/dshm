import { setTimeout as sleep } from 'node:timers/promises'
import { Assets, loadBundle } from './config/assets.mjs'
import { requireValid, sha } from './config/snapshot.mjs'

export const runtimeId = (item) => 'corp-' + sha(item.id).slice(0, 20)

export class Runtime {
  constructor(ctx, dir) {
    this.ctx = ctx
    this.assets = new Assets(dir)
    this.routes = new Map()
    this.handles = []
    this.active = false
    this.waiting = new Set()
    this.connections = new Set()
  }
  block() {
    this.active = false
    this.controller?.abort()
  }
  allow() {
    if (!this.active) this.controller = new AbortController()
    this.active = true
  }
  async set(ref, value) {
    await this.ctx.credentials.set(ref, value)
    requireValid((await this.ctx.credentials.describe(ref)).source === 'file', 'credential_failed')
  }
  async unset(ref) {
    await this.ctx.credentials.unset(ref)
    requireValid((await this.ctx.credentials.describe(ref)).source !== 'file', 'credential_failed')
  }
  async healthy(refs) {
    for (const ref of refs) if ((await this.ctx.credentials.describe(ref)).source !== 'file') return false
    return true
  }
  prepare(item, api, signal) {
    return this.assets.prepare(item, api, signal)
  }
  remove(item) {
    return this.assets.remove(item)
  }
  async stop() {
    this.block()
    this.routes.clear()
    this.needsActivation = false
    this.waiting.clear()
    const pending = this.handles.splice(0).reverse()
    const failures = []
    for (const dispose of pending) {
      try {
        await dispose()
      } catch {
        failures.push(dispose)
      }
    }
    this.handles = failures.reverse()
    for (let n = 0; n < 40 && this.ctx.mcpManager.list().some((s) => this.connections.has(s.name)); n++)
      await sleep(50)
    requireValid(
      !failures.length && !this.ctx.mcpManager.list().some((s) => this.connections.has(s.name)),
      'stop_failed',
    )
    this.connections.clear()
  }
  async activate(items, native, check) {
    for (const x of items) {
      check()
      const id = runtimeId(x)
      const cfg = x.config
      if (x.kind === 'provider') {
        const profile = {
          api: cfg.api,
          baseURL: cfg.baseURL,
          displayName: x.name || x.key,
          models: cfg.models.map(({ enabled, uuid, ...m }) => ({
            name: m.id,
            contextWindow: 65536,
            maxTokens: 4096,
            ...m,
          })),
        }
        if (cfg.retryPolicy) profile.retryPolicy = cfg.retryPolicy
        let key
        if (x.refs?.apiKey) {
          const hit = await this.ctx.credentials.resolve(native(x.refs.apiKey))
          requireValid(hit?.source === 'file', 'credential_failed')
          key = hit.value
        }
        check()
        this.routes.set(id, { profile, key })
        this.handles.push(this.ctx.piAiProviders.register(id, profile))
      } else if (x.kind === 'connector') {
        const { auth, credentialSources = {}, ...entry } = cfg
        const field = cfg.transport === 'stdio' ? 'env' : 'headers'
        entry[field] = { ...cfg[field] }
        let missing = false
        for (const [alias, source] of Object.entries(credentialSources)) {
          const local = source === 'admin' ? native(x.refs[alias]) : userReference(x, alias, native)
          const check = await this.ctx.credentials.describe(local)
          if (check.source !== 'file') {
            requireValid(source === 'user', 'credential_failed')
            missing = true
          }
          for (const [k, v] of Object.entries(entry[field])) {
            entry[field][k] = v.replace('${credential:' + alias + '}', '${credential:' + local + '}')
          }
        }
        if (missing) {
          this.waiting.add(x.id)
          continue
        }
        if (auth === 'oauth')
          entry.oauth = {
            ...entry.oauth,
            credentialKey:
              'mcp-client/corp-' + sha(native(x.id) + cfg.url + JSON.stringify(cfg.oauth)).slice(0, 28),
          }
        check()
        this.handles.push(this.ctx.mcpManager.register(id, entry))
        this.connections.add(id)
      } else if (x.kind === 'skill') {
        const content = this.assets
          .read(x, 'entry')
          .toString('utf8')
          .replace(/^---\r?\n[\s\S]*?\r?\n---\r?\n/, '')
        const skill = {
          name: x.key,
          description: x.description,
          content,
          provider: id,
          source: 'runtime',
          invocation: {
            modelInvocable: !cfg['disable-model-invocation'],
            userInvocable: cfg['user-invocable'] !== false,
          },
        }
        requireValid(!(await this.ctx.skills.get(x.key)), 'name_conflict')
        check()
        this.handles.push(this.ctx.skills.register(skill))
        requireValid((await this.ctx.skills.get(x.key))?.provider === id, 'name_conflict')
      } else {
        const mod = await loadBundle(x, this.assets.read(x, 'package'))
        check()
        const fork = await this.ctx.plugin(mod)
        this.handles.push(() => fork.dispose())
      }
    }
  }
}

export function userReference(item, alias, native) {
  const { transport, url, command, args, cwd, oauth } = item.config
  return native(
    'personal-' + sha(JSON.stringify([item.id, alias, transport, url, command, args, cwd, oauth])),
  )
}

export function guard(ctx, current) {
  const turns = new WeakMap()
  ctx.on(
    'agent/pre-step',
    ({ agent }, next) => {
      const sync = current()
      if (!sync?.allowed) return { kind: 'reject' }
      // DSH freezes model requests. Cancel the owning turn through the Agent API.
      const stop = sync.runtime.controller.signal
      if (turns.get(agent) !== stop) {
        turns.set(agent, stop)
        const cancel = () => agent.cancel({ kind: 'hook', reason: '企业配置已停用' })
        stop.addEventListener('abort', cancel, { once: true })
        void agent
          .whenIdle()
          .finally(() => {
            stop.removeEventListener('abort', cancel)
            if (turns.get(agent) === stop) turns.delete(agent)
          })
          .catch(() => {})
      }
      return next()
    },
    { global: true },
  )
  ctx.on('tools/pre-execute', (_, next) => (current()?.allowed ? next() : { kind: 'cancel' }), {
    global: true,
  })
  ctx.on(
    'llm-pi-ai/request-headers',
    (request, headers, next) => {
      if (!/^corp-[a-f0-9]{20}$/.test(request.provider)) return next()
      const sync = current()
      const route = sync?.runtime.routes.get(request.provider)
      requireValid(
        sync?.allowed &&
          sync.runtime.active &&
          route &&
          request.baseURL === route.profile.baseURL &&
          route.profile.models.some((m) => m.id === request.model),
        'enterprise_blocked',
      )
      if (route.key) headers.set('Authorization', 'Bearer ' + route.key)
      return next()
    },
    { global: true },
  )
  ctx.on(
    'llm/stream',
    async function* (options, next) {
      const sync = current()
      if (!sync?.allowed || !sync.runtime.active) {
        yield {
          type: 'finish',
          reason: {
            kind: 'error',
            failure: { code: 'ENTERPRISE_BLOCKED', message: '企业功能已停用，请先完成同步。' },
          },
        }
        return
      }
      const { signal } = sync.runtime.controller
      for await (const chunk of next()) {
        if (signal.aborted) return
        yield chunk
      }
    },
    { global: true },
  )
}
