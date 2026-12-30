import { requireValid } from '../config/snapshot.mjs'

export class HttpError extends Error {
  constructor(status, code) {
    super(code)
    this.status = status
    this.code = code
  }
}

export class Session {
  #cookie = ''
  constructor(address, request = fetch) {
    const url = new URL(address)
    const local = ['127.0.0.1', 'localhost', '[::1]'].includes(url.hostname)
    requireValid(
      (url.protocol === 'https:' || (local && url.protocol === 'http:')) &&
        !url.username &&
        !url.password &&
        url.pathname === '/' &&
        !url.search &&
        !url.hash,
      'invalid_server',
    )
    this.origin = url.origin
    this.fetch = request
  }
  async call(path, { method = 'GET', data, signal, stream = false } = {}) {
    const headers = { 'X-DSH-Request': '1' }
    if (this.#cookie) headers.Cookie = this.#cookie
    if (data) headers['Content-Type'] = 'application/json'
    const init = {
      headers,
      method,
      body: data && JSON.stringify(data),
      redirect: 'error',
      cache: 'no-store',
      signal: stream ? signal : AbortSignal.any([AbortSignal.timeout(15000), ...(signal ? [signal] : [])]),
    }
    const r = await this.fetch(this.origin + '/api/v1/client/' + path, init)
    if (!r.ok) {
      const error = await r.json().catch(() => null)
      throw new HttpError(r.status, error?.code ?? 'request_failed')
    }
    if (path === 'identity/sessions' || path === 'identity/setup') {
      const cookie = r.headers
        .getSetCookie()
        .map((line) => line.split(';')[0])
        .find((v) => /^dsh_client(_setup)?=.+/.test(v))
      requireValid(cookie, 'missing_session')
      this.#cookie = cookie
    }
    return r
  }
  async login(loginName, password, rememberMe = false) {
    return (
      await this.call('identity/sessions', { method: 'POST', data: { loginName, password, rememberMe } })
    ).json()
  }
  async setup(password, confirmPassword) {
    await this.call('identity/setup', { method: 'POST', data: { password, confirmPassword } })
    return this.current()
  }
  current() {
    return this.call('identity/sessions/current').then((r) => r.json())
  }
  async logout() {
    try {
      await this.call('identity/sessions/current', { method: 'DELETE' })
    } finally {
      this.#cookie = ''
    }
  }
  // The caller supplies private storage scoped to this server. Never expose the cookie to the renderer.
  async remember(store) {
    requireValid(this.#cookie.startsWith('dsh_client='), 'restricted_session')
    await store.set(this.#cookie)
  }
  async restore(store) {
    const cookie = await store.get()
    requireValid(/^dsh_client=[^;\s]+$/.test(cookie), 'missing_session')
    this.#cookie = cookie
    return this.current()
  }
  async snapshot(signal) {
    const response = await this.call('sync/config', { signal })
    return Buffer.from(await response.arrayBuffer())
  }
  async credentials(sha256, refs, signal) {
    const r = await this.call('sync/credentials', { method: 'POST', data: { sha256, refs }, signal })
    const batch = await r.json()
    requireValid(
      batch.sha256 === sha256 &&
        Object.keys(batch.values).length === refs.length &&
        refs.every((k) => typeof batch.values[k] === 'string' && batch.values[k].length),
      'credential_mismatch',
    )
    return batch.values
  }
  receipt(sha256, status, signal) {
    return this.call('sync/receipts', { method: 'POST', data: { sha256, status }, signal }).then((r) =>
      r.json(),
    )
  }
  async file(item, file, signal) {
    const path = [item.id, item.versionId, file.fileKey].map(encodeURIComponent).join('/')
    const r = await this.call('sync/artifacts/' + path, { signal })
    return Buffer.from(await r.arrayBuffer())
  }

  async events(path, signal, onEvent) {
    const response = await this.call(path, { signal, stream: true })
    let buffer = ''
    for await (const chunk of response.body.pipeThrough(new TextDecoderStream())) {
      buffer += chunk
      const messages = buffer.split(/\r?\n\r?\n/)
      buffer = messages.pop()
      for (const text of messages) {
        const event = /^event:\s*(\S+)/m.exec(text)?.[1]
        if (event) onEvent(event, /^data:\s*([^\r\n]+)/m.exec(text)?.[1])
      }
    }
  }
}
