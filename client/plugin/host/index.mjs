import { randomBytes } from 'node:crypto'
import { existsSync, mkdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { createServer } from 'node:http'
import { Session } from './server-api/session.mjs'
import { Synchronizer } from './config/sync.mjs'
import { Storage, replace } from './config/storage.mjs'
import { sha, requireValid, nativeRef } from './config/snapshot.mjs'
import { Runtime, guard, userReference, runtimeId } from './runtime.mjs'

export function apply(ctx) {
  let active
  guard(ctx, () => active?.sync)
  ctx.provide('onepanelGuard', { installed: true })
  ctx.inject(['credentials', 'llm', 'piAiProviders', 'mcpManager', 'skills', 'tools'], (host) => {
    const owner = new Client(host, join(process.env.DSH_HOME, 'enterprise'))
    active = owner
    const server = bridge(owner)
    void owner.restore().catch(() => {
      owner.lastError = 'restore_failed'
    })
    host.effect(() => () => {
      active = undefined
      server.closeAllConnections()
      server.close()
      return owner.shutdown()
    })
  })
}

export class Client {
  constructor(ctx, base) {
    this.ctx = ctx
    this.base = base
    mkdirSync(base, { recursive: true, mode: 0o700 })
    this.cache = join(base, 'login.json')
    this.address = ''
    try {
      const saved = JSON.parse(readFileSync(this.cache, 'utf8'))
      this.address = new Session(saved.address).origin
    } catch {
      /* A missing or invalid last address must leave the login form usable. */
    }
  }
  cookie(api) {
    const name = 'ONEPANEL_SESSION_' + sha(api.origin).toUpperCase()
    return {
      set: (value) => this.ctx.credentials.set(name, value),
      get: async () => {
        const v = await this.ctx.credentials.resolve(name)
        return v?.source === 'file' ? v.value : null
      },
      clear: () => this.ctx.credentials.unset(name),
    }
  }
  async restore() {
    if (!this.address) return
    const api = new Session(this.address)
    if (!(await this.cookie(api).get())) return
    this.busy = true
    try {
      const result = await api.restore(this.cookie(api))
      await this.attach(api, result, true)
    } catch (e) {
      if ([401, 403].includes(e.status)) await this.cookie(api).clear()
      throw e
    } finally {
      this.busy = false
    }
  }
  async attach(api, session, remember) {
    requireValid(session.state === 'active' && session.account?.id, 'restricted_session')
    const accountId = session.account.id
    const scope = sha(JSON.stringify([api.origin, accountId]))
    const dir = join(this.base, scope)
    const ledger = 'ONEPANEL_RECOVERY_' + scope.toUpperCase()
    let key = await this.ctx.credentials.resolve(ledger)
    if (!key && !existsSync(join(dir, 'recovery.json'))) {
      await this.ctx.credentials.set(ledger, randomBytes(32).toString('hex'))
      key = await this.ctx.credentials.resolve(ledger)
    }
    requireValid(key?.source === 'file', 'invalid_recovery')
    const storage = new Storage(dir, key.value)
    const runtime = new Runtime(this.ctx, join(dir, 'packages'))
    api.forget = () => this.cookie(api).clear()
    const sync = new Synchronizer({ session: api, accountId, expiresAt: session.expiresAt, storage, runtime })
    this.account = session.account.displayName
    this.address = api.origin
    replace(this.cache, JSON.stringify({ address: api.origin }))
    if (remember) await api.remember(this.cookie(api))
    else await this.cookie(api).clear()
    this.sync = sync
    try {
      await sync.start()
    } catch (e) {
      this.sync = undefined
      throw e
    }
  }
  authorization(x) {
    if (x.config.auth !== 'oauth') return
    const attempt = this.ctx.mcpManager.list().find((m) => m.name === runtimeId(x))?.authorization
    if (attempt?.phase !== 'waiting-browser') return
    const url = new URL(attempt.authorizationUrl)
    if (
      url.protocol === 'https:' ||
      (url.protocol === 'http:' && ['127.0.0.1', 'localhost', '[::1]'].includes(url.hostname))
    )
      return url.href
  }
  view() {
    const s = this.sync
    const choices = s?.choices
    // The renderer needs display data only. Keep routes, references and secrets in the Host.
    const providers = s?.allowed
      ? s.catalog.providers.map((p) => ({
          id: p.id,
          name: p.name || p.key,
          models: p.config.models.map((m) => ({ id: m.id, name: m.name || m.id })),
        }))
      : []
    return {
      address: this.address,
      account: this.account,
      status: this.pending ? 'setup' : (s?.status ?? 'login'),
      busy: !!this.busy,
      error: this.lastError ?? s?.lastError,
      remaining: this.pending?.result.remainingUses,
      expiresAt: this.pending?.result.expiresAt,
      providers,
      models: providers.flatMap((p) => p.models.map((m) => m.name)),
      items: s?.allowed
        ? s.catalog.extensions.map((x) => ({
            id: x.id,
            name: x.name,
            kind: x.kind,
            version: x.version,
            choice: choices[x.id],
            outdated: choices[x.id] && choices[x.id].versionId !== x.versionId,
            range: x.clientVersionRange,
            waiting: s.runtime.waiting.has(x.id),
            oauth: x.config.auth === 'oauth',
            authorizationUrl: this.authorization(x),
            fields: Object.entries(x.config.credentialSources ?? {})
              .filter(([, v]) => v === 'user')
              .map(([k]) => k),
          }))
        : [],
    }
  }
  async perform(op, data = {}) {
    if (op === 'state') return this.view()
    requireValid(!this.busy, 'busy')
    this.busy = true
    this.lastError = undefined
    try {
      if (op === 'login') {
        requireValid(!this.sync || this.sync.status === 'closed', 'already_signed_in')
        await this.sync?.close()
        this.pending = undefined
        const api = new Session(data.address)
        const result = await api.login(data.loginName, data.password, !!data.remember)
        if (result.state === 'setup') this.pending = { api, result, remember: !!data.remember }
        else await this.attach(api, result, !!data.remember)
      } else if (op === 'setup' && this.pending) {
        const { api, remember } = this.pending
        const session = await api.setup(data.password, data.confirm)
        this.pending = undefined
        await this.attach(api, session, remember)
      } else if (op === 'logout') {
        this.account = undefined
        this.pending = undefined
        const s = this.sync
        if (s) {
          try {
            await s.close()
          } finally {
            await this.cookie(s.api).clear()
            await s.api.logout().catch(() => {})
            this.sync = undefined
          }
        }
      } else if (op === 'sync') await this.sync.sync()
      else if (op === 'choose') await this.sync.choose(data.id, data.action)
      else if (op === 'authorize' || op === 'personal') {
        const s = this.sync
        const x = s.catalog?.extensions.find((i) => i.id === data.id && i.kind === 'connector')
        requireValid(s.allowed && x && s.choices[x.id]?.versionId === x.versionId, 'invalid_choice')
        if (op === 'authorize') {
          requireValid(
            s.choices[x.id]?.enabled && x.config.auth === 'oauth' && !s.runtime.waiting.has(x.id),
            'invalid_choice',
          )
          await this.ctx.mcpManager.startAuthorization(runtimeId(x))
        } else {
          requireValid(x.config.credentialSources?.[data.field] === 'user' && data.value, 'invalid_input')
          const ref = userReference(x, data.field, (v) => nativeRef(s.scope, v))
          await s.runtime.set(ref, data.value)
          s.runtime.needsActivation = true
          await s.choose(x.id, 'enable')
        }
      } else throw new Error('unknown action')
    } finally {
      this.busy = false
    }
    return this.view()
  }
  shutdown() {
    return this.sync?.close()
  }
}

// The isolated verification launcher embeds a fresh capability in its private UI copy.
// No credentials or session cookies are returned through this loopback channel.
function bridge(owner) {
  const { ONEPANEL_BRIDGE_TOKEN: token, ONEPANEL_BRIDGE_PORT: port } = process.env
  requireValid(token?.length === 64 && Number(port) > 0, 'launcher_required')
  const server = createServer(async (req, res) => {
    const origin = req.headers.origin
    if (
      req.method !== 'POST' ||
      !['dsh-app://app', 'null'].includes(origin) ||
      req.headers.host !== '127.0.0.1:' + port ||
      req.url !== '/' + token
    ) {
      res.writeHead(403)
      res.end()
      return
    }
    res.setHeader('Access-Control-Allow-Origin', origin)
    res.setHeader('Cache-Control', 'no-store')
    res.setHeader('Content-Type', 'application/json')
    try {
      let body = ''
      req.setEncoding('utf8')
      for await (const part of req) {
        body += part
        requireValid(body.length <= 32768, 'invalid_input')
      }
      const { op, data } = JSON.parse(body)
      res.end(JSON.stringify(await owner.perform(op, data)))
    } catch (e) {
      res.statusCode = 400
      res.end(JSON.stringify({ error: e.code ?? 'request_failed', status: e.status }))
    }
  })
  server.listen(Number(port), '127.0.0.1')
  return server
}
