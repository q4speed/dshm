import { readFileSync, writeFileSync, unlinkSync, existsSync } from 'node:fs'
import { join } from 'node:path'
import { createHash, randomBytes } from 'node:crypto'
import pins from './pins.json' with { type:'json' }

export const inject = ['webServer','connection','connection.authentication','mcpManager','skills']
const manager = process.env.DSHM_MANAGER
const skill = join(process.env.DSHM_SKILLS, 'minutes.md')
const page = readFileSync(new URL('./login.html', import.meta.url), 'utf8').replace('__MANAGER__', manager)

async function remote(path, token, login) {
  const res = await fetch(manager + path, {
    signal: AbortSignal.timeout(1500), redirect: 'error',
    headers: token ? { Authorization: 'Bearer ' + token } : { 'Content-Type':'application/json' },
    ...(login ? { method:'POST', body:JSON.stringify(login) } : {}),
  })
  if (!res.ok) throw Object.assign(Error('Management refused ' + path), { status: res.status })
  return res.json()
}

export function apply(ctx) {
  const installed = new Map()
  let session, checking = false, busy = false
  const key = 'dshm_' + randomBytes(6).toString('hex')
  // The private channel binds the desktop Host to this launch of the application.
  // The interactive account login below remains independently required.
  const desktopKey = process.env.DSHM_DESKTOP === '1' ? randomBytes(32).toString('hex') : null
  function trustedWindow(req) {
    return !desktopKey || (req.headers.get?.('x-dshm-desktop') ?? req.headers['x-dshm-desktop']) === desktopKey
  }
  if (desktopKey) {
    ctx.on('webserver/request', (req, res, next) => {
      if (!trustedWindow(req)) { res.writeHead(403); res.end(); return }
      return next()
    })
  }
  ctx.on('webserver/entry-url', (base, entries) => {
    const url = new URL('/dshm/login', base).href
    if (desktopKey) process.send({type:'desktop-ready',url,desktopKey})
    else entries.push({label:'DSHM', url, open:true})
  })
  ctx.connection.authentication.register({
    authenticate(req) {
      if (!trustedWindow(req)) return
      const cookies = req.headers.get?.('cookie') ?? req.headers.cookie ?? ''
      if (session && session.until > Date.now() && cookies.split(/;\s*/).includes(key + '=' + session.id)) return session.peer
    },
  })
  ctx.on('webserver/upgrade', (req, socket, head, peer, next) => {
    if (peer) peer.signal.addEventListener('abort', () => socket.destroy(), {once:true})
    return next()
  })
  async function remove(id) {
    await installed.get(id)?.dispose()
    installed.delete(id)
  }
  async function revoke(s, notify = true) {
    if (!s || s !== session) return
    session = undefined
    if (notify && desktopKey && process.connected) process.send({type:'session-ended'})
    await s.peer.dispose()
    for (const id of installed.keys()) await remove(id)
  }
  const timer = setInterval(async () => {
    const s = session
    if (!s || checking) return
    checking = true
    try { await remote('/session', s.token); s.until = Date.now() + 3000 }
    catch { await revoke(s) }
    finally { checking = false }
  }, 500)
  ctx.effect(() => () => { clearInterval(timer); return revoke(session, false) })

  function route(path, handler, auth = 'required') {
    ctx.effect(() => ctx.webServer.register({kind:'exact', path, auth, async handler(req,res,peer) {
      res.setHeader('Cache-Control','no-store')
      function send(code, json) {
        res.writeHead(code, {'Content-Type':'application/json'})
        res.end(JSON.stringify(json))
      }
      try {
        if (req.method !== 'GET' && req.method !== 'POST') return send(405)
        let input
        if (req.method === 'POST') {
          if (req.headers['content-type'] !== 'application/json') return send(415)
          let data = ''
          for await (const chunk of req) { data += chunk; if (data.length > 2048) return send(413) }
          input = JSON.parse(data)
          if (!input || typeof input !== 'object') return send(400)
        }
        await handler({input, peer, res, send})
      } catch (e) {
        if (!e.status) console.error('DSHM:', e.message)
        send(e.status === 401 ? 401 : 503)
      }
    } }))
  }
  route('/dshm/login', async ({input,res,send}) => {
    if (!input) { res.writeHead(200, {'Content-Type':'text/html; charset=utf-8'}); return res.end(page) }
    const { token } = await remote('/login', null, input)
    await revoke(session, false)
    const id = randomBytes(24).toString('hex')
    // Single-user test profile. Production must use a restricted principal and RemoteAccess policy.
    const peer = ctx.connection.createPeer({principal:{kind:'owner'}})
    session = { token, id, peer, until:Date.now()+3000 }
    res.setHeader('Set-Cookie', key + '=' + id + '; Path=/; HttpOnly; SameSite=Strict')
    send(200, {user:'demo'})
  }, 'anonymous')
  route('/dshm/logout', async ({input, send}) => {
    if (!input) return send(405)
    await revoke(session, false)
    send(200, {})
  })
  route('/dshm/market', async ({input, peer, send}) => {
    const s = session
    if (!s || s.peer !== peer) return send(401)
    if (busy) return send(409)
    busy = true
    try {
      const items = await remote('/catalog', s.token)
      if (input) {
        const { id, version, action } = input
        const item = items.find(x => x.id === id)
        if (!item || !['remove','install'].includes(action)) return send(400)
        if (action === 'remove') await remove(id)
        else {
          const path = '/artifacts/' + id + '/' + version
          if (!item.versions.includes(version) || !Object.hasOwn(pins,path)) return send(400)
          const {data} = await remote(path, s.token)
          if (createHash('sha256').update(data).digest('hex') !== pins[path]) return send(422)
          if (session !== s) return send(401)
          await remove(id)
          let dispose
          if (id === 'skill') {
            writeFileSync(skill, data)
            dispose = () => { if (existsSync(skill)) unlinkSync(skill) }
          } else if (id === 'connector') {
            const spec = JSON.parse(data)
            const fiber = await ctx.plugin(scope => {
              scope.mcpManager.register('directory', {
                transport:spec.transport, url:manager + spec.path, headers:{ Authorization:'Bearer ' + s.token },
              })
            })
            dispose = () => fiber.dispose()
          } else if (id === 'plugin') {
            // The only executable bytes accepted are the two pre-pinned, dependency-free fixtures.
            const mod = await import('data:text/javascript;base64,' + Buffer.from(data).toString('base64'))
            const fiber = await ctx.plugin(mod)
            dispose = () => fiber.dispose()
          }
          if (session !== s) { await dispose(); return send(401) }
          installed.set(id, {version, dispose})
        }
      }
      send(200, items.map(x => ({...x, installed:installed.get(x.id)?.version})))
    } finally { busy = false }
  })
  route('/dshm/verify', async ({send}) => {
    const mcp = ctx.mcpManager.list().find(x => x.name === 'directory' && x.configured)
    send(200, { skill:(await ctx.skills.get('minutes'))?.content, mcp:mcp?.status,
      foreign:!!(await ctx.skills.get('foreign')), packageManager:!!ctx.get('pluginManager') })
  })
}
