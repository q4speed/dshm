import { sha, decode, plan, nativeRef, requireValid } from './snapshot.mjs'

const networkError = (e) => e?.name === 'TimeoutError' || (e instanceof TypeError && e.cause && !e.status)
const occupied = (e) => ['EBUSY', 'ETXTBSY', 'EACCES', 'EPERM'].includes(e?.code)

// Serializes disk and DSH mutations. Blocking is synchronous, including while awaiting I/O.
export class Synchronizer {
  #generation = 0
  #tail = Promise.resolve()
  #request
  #wake
  #streams = new AbortController()
  #ack
  #record
  #active
  #digest
  #instance
  #closed = false
  constructor({ session, accountId, expiresAt, storage, runtime, onStatus = () => {} }) {
    this.api = session
    this.accountId = accountId
    this.expires = expiresAt ? Date.parse(expiresAt) : Infinity
    this.store = storage
    this.runtime = runtime
    this.onStatus = onStatus
    this.status = 'initializing'
    this.scope = sha(JSON.stringify([session.origin, accountId]))
  }
  get catalog() {
    return this.#active?.config
  }
  get choices() {
    return structuredClone(this.#record?.choices ?? {})
  }
  get allowed() {
    return !this.#closed && this.expires > Date.now() && ['ready', 'offline'].includes(this.status)
  }
  #status(value) {
    this.status = value
    if (value === 'ready') this.lastError = undefined
    this.onStatus(value)
  }
  #serialize(job) {
    const next = this.#tail.then(job)
    this.#tail = next.catch(() => {})
    return next
  }
  async start({ background = true } = {}) {
    await this.store.acquire()
    try {
      this.#record = this.store.load()
      this.#instance = this.#record.instance
      this.runtime.block()
      if (this.#record.pending) this.#status('repair')
      if (background) {
        this.store.monitor(() => this.verifyLocal())
        this.checkTimer = setInterval(() => this.verifyLocal(), 2000)
        this.syncTimer = setInterval(() => this.refresh(), 30000)
        this.watch('identity/events')
        this.watch('sync/events')
      }
      return await this.sync()
    } catch (e) {
      await this.close()
      throw e
    }
  }
  async watch(path) {
    const { signal } = this.#streams
    while (!signal.aborted) {
      try {
        await this.api.events(path, signal, (event, id) => {
          if (['revoked', 'expired'].includes(event)) void this.close(true).catch(() => {})
          if (event === 'invalidate') {
            if (this.#active?.ids.includes(id) || this.status === 'switching')
              this.interrupt('revoked_config')
            else this.refresh()
          }
          if (event === 'connected' || event === 'changed') this.refresh()
        })
      } catch (e) {
        if (e.status === 401 || e.status === 403) {
          await this.close(true).catch(() => {})
          return
        }
      }
      if (!signal.aborted) await new Promise((resolve) => setTimeout(resolve, 2000))
    }
  }
  refresh() {
    if (this.#closed || this.#wake) return
    this.#wake = setTimeout(() => {
      this.#wake = null
      this.sync().catch(() => {})
    }, 80)
  }
  verifyLocal() {
    if (this.#closed) return
    if (Date.now() >= this.expires) {
      void this.close(true).catch(() => {})
      return
    }
    if (!this.allowed) return
    try {
      const file = this.store.read()
      if (!file || sha(file) !== this.#digest) this.interrupt('modified')
    } catch (e) {
      this.interrupt(occupied(e) ? 'occupied' : 'io_error')
    }
  }
  // Never re-enable an invalidated generation, even if its last request succeeds later.
  interrupt(reason) {
    if (this.#closed) return
    this.#generation++
    this.#request?.abort()
    this.runtime.block()
    this.#status(reason)
    this.#serialize(async () => {
      if (this.#closed) return
      try {
        this.#pending([])
      } finally {
        try {
          await this.runtime.stop()
        } finally {
          if (reason === 'revoked_config') await this.#clearKeys()
        }
      }
    }).catch(() => {
      if (!this.#closed) this.#status('repair')
    })
    this.refresh()
  }
  #pending(refs) {
    this.#record = {
      ...this.#record,
      pending: true,
      instance: this.#instance,
      refs: [...new Set([...this.#record.refs, ...refs])],
    }
    this.store.save(this.#record)
  }
  async #clearKeys() {
    let failure
    for (const ref of this.#record.refs) {
      try {
        await this.runtime.unset(nativeRef(this.scope, ref))
      } catch (e) {
        failure ??= e
      }
    }
    if (failure) throw failure
  }
  async #confirm(digest, signal) {
    this.#ack = digest
    try {
      await this.api.receipt(digest, 'applied', signal)
      this.#ack = undefined
    } catch (e) {
      if (e.status === 409 || e.status === 401 || e.status === 403) throw e
      // A lost receipt is retried without rewriting a healthy installation.
    }
  }
  sync() {
    return this.#serialize(() => this.#run())
  }

  // Explicit user action. Catalog refresh alone never opts into a new release.
  choose(id, action) {
    return this.#serialize(async () => {
      const item = this.catalog?.extensions.find((x) => x.id === id)
      requireValid(
        this.allowed && item && ['install', 'update', 'enable', 'disable', 'remove'].includes(action),
        'invalid_choice',
      )
      const generation = this.#generation
      const choices = this.choices
      if (action === 'remove') delete choices[id]
      else if (action === 'enable' || action === 'disable') {
        requireValid(choices[id], 'not_installed')
        choices[id].enabled = action === 'enable'
      } else {
        requireValid(!item.clientVersionRange || item.clientVersionRange === '1.x', 'client_incompatible')
        await this.runtime.prepare(item, this.api, this.#streams.signal)
        requireValid(this.allowed && generation === this.#generation, 'superseded')
        choices[id] = {
          versionId: item.versionId,
          version: item.version,
          enabled: choices[id]?.enabled ?? true,
        }
      }
      const result = await this.#run(choices, action === 'install' || action === 'update' ? item : null)
      if (action === 'remove' && result === 'ready') await this.runtime.remove(item)
      return result
    })
  }
  async #run(choices = this.choices, intent = null) {
    if (this.#closed) return 'closed'
    const generation = this.#generation
    const request = (this.#request = new AbortController())
    const check = () => {
      requireValid(generation === this.#generation && !this.#closed, 'superseded')
      requireValid(this.expires > Date.now(), 'expired')
    }
    let digest,
      switching = false
    try {
      check()
      this.verifyLocal()
      check()
      const bytes = await this.api.snapshot(request.signal)
      check()
      const config = decode(bytes, this.accountId)
      requireValid(!this.#instance || config.instanceId === this.#instance, 'instance_changed')
      if (intent && !config.extensions.some((x) => x.id === intent.id && x.versionId === intent.versionId)) {
        choices = this.choices
        this.refresh()
      }
      this.#instance = config.instanceId
      digest = sha(bytes)
      const { selected, refs, fingerprint } = plan(config, choices)
      const local = this.store.read()
      const intact = local && sha(local) === this.#digest
      const normal = this.allowed && intact && !this.#record.pending
      const current =
        normal &&
        !this.runtime.needsActivation &&
        this.#active?.fingerprint === fingerprint &&
        (await this.runtime.healthy(refs.map((ref) => nativeRef(this.scope, ref))))
      check()
      if (current && digest === this.#digest) {
        if (JSON.stringify(choices) !== JSON.stringify(this.#record.choices)) {
          const record = { ...this.#record, choices }
          this.store.save(record)
          this.#record = record
        }
        if (this.#ack) await this.#confirm(digest, request.signal)
        check()
        this.#status('ready')
        return this.status
      }
      if (!normal && this.allowed) {
        this.runtime.block()
        this.#status('repair')
      }
      const authorized = new Set([...config.providers, ...config.extensions].map((x) => x.id))
      if (normal && this.#active.ids.some((id) => !authorized.has(id))) {
        this.runtime.block()
        this.#status('revoked_config')
        try {
          await this.runtime.stop()
        } finally {
          await this.#clearKeys()
        }
        check()
      }
      // Validate the binding before replacing anything. A stale digest is a conflict.
      const values = current ? {} : await this.api.credentials(digest, refs, request.signal)
      check()
      switching = true
      if (!current) {
        this.runtime.block()
        this.#status('switching')
      }
      this.#pending(refs)
      this.store.install(bytes)
      if (!current) {
        await this.runtime.stop()
        check()
        await this.#clearKeys()
        for (const ref of refs) {
          check()
          await this.runtime.set(nativeRef(this.scope, ref), values[ref])
        }
        check()
        await this.runtime.activate(selected, (ref) => nativeRef(this.scope, ref), check)
      }
      check()
      requireValid(await this.runtime.healthy(refs.map((ref) => nativeRef(this.scope, ref))), 'incomplete')
      check()
      requireValid(sha(this.store.read()) === digest, 'modified')
      const record = { refs, choices, instance: this.#instance, pending: false }
      this.store.save(record)
      this.#record = record
      this.#digest = digest
      this.#active = { config, fingerprint, ids: selected.map((x) => x.id) }
      if (!current) this.runtime.allow()
      this.#status('ready')
      await this.#confirm(digest, request.signal)
      check()
      return this.status
    } catch (e) {
      if (generation !== this.#generation || this.#closed) return this.status
      if (e.status === 401 || e.status === 403 || e.code === 'expired') {
        void this.close(true).catch(() => {})
        return 'closed'
      }
      if (
        !switching &&
        networkError(e) &&
        !this.allowed &&
        ['occupied', 'no_space', 'modified', 'io_error', 'revoked_config'].includes(this.status)
      )
        return this.status
      if (!switching && networkError(e) && this.allowed && !digest) {
        this.#status('offline')
        return this.status
      }
      this.runtime.block()
      this.#status(occupied(e) ? 'occupied' : e.code === 'ENOSPC' ? 'no_space' : 'repair')
      try {
        this.#pending([])
      } catch {
        /* The next startup always verifies online. */
      }
      await this.runtime.stop().catch(() => {})
      if (digest) await this.api.receipt(digest, 'blocked', request.signal).catch(() => {})
      if (this.#closed) return 'closed'
      if (e.status === 409) this.refresh()
      this.lastError = e.code || 'sync_failed'
      return this.status
    } finally {
      this.#request = undefined
    }
  }
  close(revoked = false) {
    if (this.#closed) return this.#tail
    this.#closed = true
    this.#generation++
    this.#streams.abort()
    this.#request?.abort()
    clearInterval(this.checkTimer)
    clearInterval(this.syncTimer)
    clearTimeout(this.#wake)
    this.runtime.block()
    this.#status('closed')
    return this.#serialize(async () => {
      try {
        try {
          if (this.#record) this.#pending([])
        } finally {
          try {
            await this.runtime.stop()
          } finally {
            if (this.#record) await this.#clearKeys()
          }
        }
        if (this.#record) this.store.save({ ...this.#record, refs: [], pending: false })
      } finally {
        this.#active = this.#digest = undefined
        this.store.release()
        if (revoked) await this.api.forget?.()
      }
    })
  }
}
