import { test } from 'node:test'
import assert from 'node:assert/strict'
import { mkdtempSync, readFileSync, writeFileSync, unlinkSync, rmSync, openSync, closeSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { Storage } from '../plugin/host/config/storage.mjs'
import { Synchronizer } from '../plugin/host/config/sync.mjs'
import { decode, sha, nativeRef } from '../plugin/host/config/snapshot.mjs'
import { Session } from '../plugin/host/server-api/session.mjs'
import { Assets } from '../plugin/host/config/assets.mjs'
import { userReference } from '../plugin/host/runtime.mjs'
import { Client } from '../plugin/host/index.mjs'

test('model settings expose read-only display fields only while the catalog is authorized', () => {
  const provider = document().providers[0]
  provider.name = 'Team'
  provider.config.models.push({ id: 'next', name: 'Next model', enabled: true })
  const sync = { allowed: true, catalog: { providers: [provider], extensions: [] } }
  const view = () => Client.prototype.view.call({ sync })
  assert.deepEqual(view().providers, [
    {
      id: provider.id,
      name: 'Team',
      models: [
        { id: 'demo', name: 'demo' },
        { id: 'next', name: 'Next model' },
      ],
    },
  ])
  assert.deepEqual(view().models, ['demo', 'Next model'])
  sync.allowed = false
  assert.deepEqual(view().providers, [])
  assert.deepEqual(view().models, [])
})

const fault = (code) => Object.assign(Error(code), { code })
const lost = () => {
  throw new TypeError('unreachable', { cause: fault('ECONNREFUSED') })
}
function document() {
  return {
    complete: true,
    subjectId: 'one',
    instanceId: 'server',
    providers: [
      {
        id: 'gateway',
        key: 'corp',
        revision: 1,
        kind: 'provider',
        refs: { apiKey: 'a' },
        config: {
          api: 'openai-completions',
          baseURL: 'https://model.example',
          models: [{ id: 'demo', enabled: true }],
        },
      },
    ],
    extensions: [
      {
        kind: 'connector',
        key: 'kb',
        id: 'kb',
        config: {
          transport: 'streamable-http',
          url: 'https://kb.example',
          auth: 'token',
          headers: { Authorization: 'Bearer ${credential:token}' },
          credentialSources: { token: 'admin' },
        },
        revision: 1,
        versionId: 'v1',
        version: '1',
        refs: { token: 'b' },
      },
    ],
    credentialRefs: ['a', 'b'],
  }
}
const bytes = (o) => Buffer.from(JSON.stringify(o))
async function fixture(t) {
  const dir = mkdtempSync(join(tmpdir(), 'managed-test-'))
  const store = new Storage(dir, 'local-test')
  const keys = new Map([['personal', 'preserve']])
  const doc = document()
  const events = []
  const api = {
    origin: 'https://example.test',
    snapshot: async () => bytes(doc),
    credentials: async (digest, refs) => {
      assert.equal(digest, sha(bytes(doc)))
      return Object.fromEntries(refs.map((r) => [r, r + doc.providers[0]?.revision]))
    },
    receipt: async (_, v) => events.push(v),
  }
  const runtime = {
    running: false,
    ids: [],
    block() {
      this.running = false
    },
    allow() {
      this.running = true
    },
    async prepare() {},
    async remove() {},
    async stop() {
      events.push('stop')
      this.block()
      this.ids = []
    },
    async activate(selected) {
      events.push('activate')
      this.ids = selected.map((x) => x.id)
    },
    async healthy(refs) {
      return refs.every((x) => keys.has(x))
    },
    async set(ref, v) {
      events.push('set')
      keys.set(ref, v)
    },
    async unset(ref) {
      events.push('unset')
      keys.delete(ref)
    },
  }
  const create = () => new Synchronizer({ accountId: 'one', storage: store, runtime, session: api })
  const s = create()
  t.after(async () => {
    await s.close().catch(() => {})
    store.release()
    rmSync(dir, { recursive: true, force: true })
  })
  assert.equal(await s.start({ background: false }), 'ready')
  events.length = 0
  return { s, store, create, doc, api, runtime, events, keys, key: (r) => nativeRef(s.scope, r) }
}

test('identical snapshot is a no-op, catalog-only changes preserve active registrations', async (t) => {
  const { s, events, doc, store } = await fixture(t)
  await s.sync()
  assert.deepEqual(events, [])
  doc.extensions[0].name = 'renamed'
  await s.sync()
  assert.deepEqual(events, ['applied'])
  assert.deepEqual(store.read(), bytes(doc))
})
test('revision-only rotation clears trusted old refs before writing new values', async (t) => {
  const { s, events, keys, key, doc } = await fixture(t)
  doc.providers[0].revision++
  await s.sync()
  assert.deepEqual(events, ['stop', 'unset', 'set', 'activate', 'applied'])
  assert.equal(keys.get(key('a')), 'a2')
  assert.equal(keys.get('personal'), 'preserve')
  keys.delete(key('a'))
  await s.sync()
  assert.equal(keys.get(key('a')), 'a2')
})
test('local preferences and upgrades are explicit and version bound', async (t) => {
  const { s, store, keys, key, doc, runtime } = await fixture(t)
  assert(!keys.has(key('b')))
  await s.choose('kb', 'install')
  assert(keys.has(key('b')))
  await s.choose('kb', 'disable')
  assert(!keys.has(key('b')))
  assert.deepEqual(store.read(), bytes(doc))
  await s.choose('kb', 'remove')
  assert(!store.load().choices.kb)
  await s.choose('kb', 'install')
  Object.assign(doc.extensions[0], { versionId: 'v2', version: '2', revision: 2 })
  await s.sync()
  assert.equal(s.choices.kb.versionId, 'v1')
  assert(!runtime.ids.includes('kb') && !keys.has(key('b')))
  await s.choose('kb', 'update')
  assert(runtime.ids.includes('kb') && keys.has(key('b')))
  doc.extensions = []
  doc.credentialRefs = ['a']
  await s.sync()
  assert(!runtime.ids.includes('kb') && !keys.has(key('b')))
  assert.equal(store.load().choices.kb.versionId, 'v2')
})
test('only a complete empty inventory revokes all items', async (t) => {
  const { s, doc, keys, runtime } = await fixture(t)
  doc.providers = []
  doc.extensions = []
  doc.credentialRefs = []
  await s.sync()
  assert.equal(s.allowed, true)
  assert.deepEqual(runtime.ids, [])
  assert.deepEqual([...keys.keys()], ['personal'])
})
for (const [name, mutate] of Object.entries({
  truncated: () => Buffer.from('{'),
  incomplete: (d) => bytes({ ...d, complete: false }),
  missingSection: (d) => bytes({ ...d, providers: undefined }),
  otherSubject: (d) => bytes({ ...d, subjectId: 'two' }),
  otherServer: (d) => bytes({ ...d, instanceId: 'foreign' }),
  duplicate: (d) => bytes({ ...d, providers: [...d.providers, ...d.providers] }),
  unknownRefs: (d) => bytes({ ...d, credentialRefs: ['personal'] }),
})) {
  test(name + ' never authorizes cleanup or replaces the trusted file', async (t) => {
    const { s, store, doc, api, keys, key } = await fixture(t)
    api.snapshot = async () => mutate(doc)
    await s.sync()
    assert(!s.allowed)
    assert.deepEqual(store.read(), bytes(doc))
    assert(keys.has(key('a')) && keys.has('personal'))
  })
}
test('offline use ends on modification, even if an editor restores original bytes', async (t) => {
  const { s, api, store, runtime, keys } = await fixture(t)
  const original = store.read(),
    online = api.snapshot
  api.snapshot = lost
  assert.equal(await s.sync(), 'offline')
  writeFileSync(store.file, '{"credentialRefs":["personal"]}')
  s.verifyLocal()
  assert(!s.allowed && !runtime.running)
  writeFileSync(store.file, original)
  await s.sync()
  assert(!s.allowed)
  api.snapshot = online
  await s.sync()
  assert(s.allowed && runtime.running && keys.has('personal'))
})
test(
  'macOS open handle sees previous bytes, a late save is detected',
  { skip: process.platform !== 'darwin' },
  async (t) => {
    const { s, store, doc } = await fixture(t)
    const fd = openSync(store.file, 'r')
    try {
      doc.providers[0].revision = 2
      await s.sync()
      assert(s.allowed)
      const old = readFileSync(fd)
      assert.notDeepEqual(store.read(), old)
      writeFileSync(store.file, old)
      s.verifyLocal()
      assert(!s.allowed)
      await s.sync()
      assert.deepEqual(store.read(), bytes(doc))
    } finally {
      closeSync(fd)
    }
  },
)
for (const [code, status] of [
  ['EBUSY', 'occupied'],
  ['EPERM', 'occupied'],
  ['ENOSPC', 'no_space'],
]) {
  test(code + ' blocks even identical-byte recovery until a real online replacement', async (t) => {
    const { s, store, runtime, api, doc } = await fixture(t)
    const install = store.install,
      snapshot = api.snapshot
    const original = store.read()
    store.install = () => {
      throw fault(code)
    }
    doc.extensions[0].name = 'new catalog'
    assert.equal(await s.sync(), status)
    assert(!s.allowed && !runtime.running && store.load().pending)
    delete doc.extensions[0].name
    assert.deepEqual(store.read(), original)
    await s.sync()
    assert(!s.allowed)
    store.install = install
    api.snapshot = lost
    await s.sync()
    assert(!s.allowed)
    api.snapshot = snapshot
    assert.equal(await s.sync(), 'ready')
    assert(!store.load().pending)
  })
}
test('missing file or credential repairs using authorized server state', async (t) => {
  const { s, store, doc } = await fixture(t)
  unlinkSync(store.file)
  s.verifyLocal()
  assert(!s.allowed)
  await s.sync()
  assert.deepEqual(store.read(), bytes(doc))
})
test('disk recovery ledger rejects changes and duplicate writers', async (t) => {
  const { store } = await fixture(t)
  const other = new Storage(store.dir, 'local-test')
  await assert.rejects(other.acquire(), { code: 'EADDRINUSE' })
  const original = readFileSync(store.control, 'utf8')
  writeFileSync(store.control, original.replace('server', 'forged'))
  assert.throws(() => store.load(), { code: 'invalid_recovery' })
  writeFileSync(store.control, original)
})
for (const point of ['install', 'unset', 'set', 'activate']) {
  test('restart after interrupted ' + point + ' replays pending cleanup', async (t) => {
    const { s, store, create, runtime, keys, key, doc } = await fixture(t)
    const owner = point === 'install' ? store : runtime
    const original = owner[point]
    doc.providers[0].revision++
    owner[point] = function (...args) {
      original.apply(this, args)
      throw fault('interrupted')
    }
    await s.sync()
    assert(!s.allowed && store.load().pending)
    owner[point] = original
    store.release()
    const next = create()
    try {
      assert.equal(await next.start({ background: false }), 'ready')
      assert.equal(keys.get(key('a')), 'a2')
      assert(keys.has('personal') && !store.load().pending)
    } finally {
      await next.close()
    }
  })
}
test('receipt retry does not repeat writes', async (t) => {
  const { s, api, doc, events } = await fixture(t)
  const receipt = api.receipt
  doc.providers[0].revision++
  api.receipt = lost
  await s.sync()
  assert(s.allowed)
  events.length = 0
  api.receipt = receipt
  await s.sync()
  assert.deepEqual(events, ['applied'])
})
test('late credentials cannot win over logout', async (t) => {
  const { s, api, keys, doc, runtime } = await fixture(t)
  const started = Promise.withResolvers(),
    reply = Promise.withResolvers()
  doc.providers[0].revision++
  api.credentials = async () => {
    started.resolve()
    return reply.promise
  }
  const run = s.sync()
  await started.promise
  const closed = s.close()
  reply.resolve({ a: 'late' })
  await Promise.all([run, closed])
  assert(!s.allowed && !runtime.running)
  assert.deepEqual([...keys.keys()], ['personal'])
})
test('revocation blocks immediately and removes keys even with an occupied file', async (t) => {
  const { s, store, api, keys, runtime } = await fixture(t)
  store.install = () => {
    throw fault('EBUSY')
  }
  s.interrupt('revoked_config')
  assert(!runtime.running && !s.allowed)
  await s.sync()
  assert.deepEqual([...keys.keys()], ['personal'])
  assert.equal(s.status, 'occupied')
  api.snapshot = lost
  await s.sync()
  assert(!s.allowed)
})
test('expiry and server rejection stop access', async (t) => {
  const { s, api, keys } = await fixture(t)
  api.snapshot = async () => {
    throw Object.assign(Error('denied'), { status: 401 })
  }
  await s.sync()
  assert.equal(s.status, 'closed')
  await s.close()
  assert.deepEqual([...keys.keys()], ['personal'])
})
test('private secrets are scoped by account, server and target', () => {
  const item = document().extensions[0]
  const own = (scope = 'tenant') => userReference(item, 'token', (ref) => nativeRef(scope, ref))
  const old = own()
  assert.notEqual(old, own('other'))
  item.config.url = 'https://changed.example'
  assert.notEqual(old, own())
})
test('the HTTP boundary refuses redirects, insecure remote addresses and partial batches', async () => {
  assert.throws(() => new Session('http://server.example'), { code: 'invalid_server' })
  const api = new Session('https://demo.example', async (_, init) => {
    assert.equal(init.redirect, 'error')
    return Response.json({ sha256: 'a', values: {} })
  })
  await assert.rejects(api.credentials('a', ['required']), { code: 'credential_mismatch' })
})
test('invalid artifacts never become executable', async (t) => {
  const { store } = await fixture(t)
  const item = {
    id: 'plugin',
    versionId: '1',
    artifacts: [{ fileKey: 'pkg', role: 'package', size: 1, path: 'p', sha256: sha('a') }],
  }
  await assert.rejects(new Assets(store.dir).prepare(item, { file: async () => Buffer.from('b') }), {
    code: 'artifact_mismatch',
  })
  const doc = document()
  doc.extensions[0].artifacts = [{ ...item.artifacts[0], path: '../etc' }]
  assert.throws(() => decode(bytes(doc), 'one'))
})
test('synchronized state cannot survive known session expiration', async (t) => {
  const { s, runtime, keys } = await fixture(t)
  s.expires = Date.now() - 1
  s.verifyLocal()
  assert(!runtime.running && !s.allowed)
  await s.close()
  assert.deepEqual([...keys.keys()], ['personal'])
})
test('malformed MCP references cannot select arbitrary DSH credentials', () => {
  const doc = document()
  doc.extensions[0].config.headers.Authorization = 'Bearer ${credential:personal}'
  assert.throws(() => decode(bytes(doc), 'one'), { code: 'invalid_snapshot' })
})
test('stale installation response is discarded when authorization is revoked during download', async (t) => {
  const { s, doc, runtime, keys } = await fixture(t)
  const started = Promise.withResolvers(),
    reply = Promise.withResolvers()
  runtime.prepare = async () => {
    started.resolve()
    await reply.promise
  }
  const install = s.choose('kb', 'install')
  await started.promise
  doc.extensions = []
  doc.credentialRefs = ['a']
  s.interrupt('revoked_config')
  reply.resolve()
  await assert.rejects(install, { code: 'superseded' })
  await s.sync()
  assert.equal(s.choices.kb, undefined)
  assert.deepEqual(runtime.ids, ['gateway'])
  assert(keys.has('personal'))
})
test('old user choice cannot authorize a different target by reusing its display version', async (t) => {
  const { s, doc, runtime } = await fixture(t)
  await s.choose('kb', 'install')
  doc.extensions[0].versionId = 'different-uuid'
  doc.extensions[0].config.url = 'https://another.example'
  await s.sync()
  assert(!runtime.ids.includes('kb'))
  assert.equal(s.choices.kb.versionId, 'v1')
})
test('a failed credential delete does not skip other keys and leaves a pending journal', async (t) => {
  const { s, keys, runtime, key, store } = await fixture(t)
  await s.choose('kb', 'install')
  runtime.unset = async (ref) => {
    if (ref === key('a')) throw fault('EACCES')
    keys.delete(ref)
  }
  await assert.rejects(s.close(), { code: 'EACCES' })
  assert(store.load().pending && !keys.has(key('b')) && keys.has('personal'))
})
