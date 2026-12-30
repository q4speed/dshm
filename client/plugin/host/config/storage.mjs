import {
  mkdirSync,
  readFileSync,
  writeFileSync,
  openSync,
  closeSync,
  fsyncSync,
  renameSync,
  unlinkSync,
  lstatSync,
  watch,
} from 'node:fs'
import { join } from 'node:path'
import { createHmac, randomUUID } from 'node:crypto'
import { createServer } from 'node:net'
import { requireValid, sha } from './snapshot.mjs'

function read(file) {
  try {
    requireValid(lstatSync(file).isFile(), 'invalid_path')
    return readFileSync(file)
  } catch (error) {
    if (error.code !== 'ENOENT') throw error
    return null
  }
}

// The temporary file is private, on the same volume, and never holds credentials.
export function replace(file, bytes) {
  const tmp = file + '.' + randomUUID() + '.tmp'
  const fd = openSync(tmp, 'wx', 0o600)
  try {
    try {
      writeFileSync(fd, bytes)
      fsyncSync(fd)
    } finally {
      closeSync(fd)
    }
    const digest = sha(bytes)
    requireValid(sha(read(tmp)) === digest, 'staging_failed')
    renameSync(tmp, file)
    requireValid(sha(read(file)) === digest, 'verify_failed')
  } finally {
    try {
      unlinkSync(tmp)
    } catch (e) {
      if (e.code !== 'ENOENT') throw e
    }
  }
}

export class Storage {
  constructor(dir, key) {
    this.dir = dir
    mkdirSync(dir, { recursive: true, mode: 0o700 })
    requireValid(lstatSync(dir).isDirectory(), 'invalid_path')
    this.file = join(dir, 'managed.json')
    this.control = join(dir, 'recovery.json')
    this.key = key
  }

  // Bind an exclusive loopback socket. Process exit releases the lease even on a crash.
  async acquire() {
    const server = createServer((socket) => socket.destroy())
    const port = 20000 + (parseInt(sha(this.dir).slice(0, 8), 16) % 20000)
    await new Promise((resolve, reject) => {
      server.once('error', reject)
      server.listen({ host: '127.0.0.1', port, exclusive: true }, resolve)
    })
    this.lease = server
  }
  release() {
    this.watcher?.close()
    this.lease?.close()
  }

  monitor(check) {
    try {
      this.watcher = watch(this.dir, (_, file) => {
        if (!file || file === 'managed.json') check()
      })
      this.watcher.on('error', () => this.watcher.close())
    } catch {
      /* The periodic check is independent of OS watch availability. */
    }
  }

  mac(payload) {
    return createHmac('sha256', this.key).update(this.dir).update(payload).digest('hex')
  }
  load() {
    const file = read(this.control)
    if (!file) {
      requireValid(!read(this.file), 'missing_recovery')
      return { pending: false, refs: [], choices: {} }
    }
    const { payload, mac } = JSON.parse(file)
    requireValid(this.mac(payload) === mac, 'invalid_recovery')
    return JSON.parse(payload)
  }
  save(record) {
    const payload = JSON.stringify(record)
    replace(this.control, JSON.stringify({ payload, mac: this.mac(payload) }))
  }
  read() {
    return read(this.file)
  }
  install(bytes) {
    replace(this.file, bytes)
  }
}
