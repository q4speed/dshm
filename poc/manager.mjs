// Local test double for the standalone management service. No external dependencies.
import { createServer } from 'node:http'
import { randomBytes } from 'node:crypto'
import { once } from 'node:events'

const versions = ['1.0.0', '1.1.0']
const names = { plugin: '企业公告插件', connector: '通讯录连接器', skill: '会议纪要技能' }

function artifact(id, version) {
  switch (id) {
    case 'plugin':
      return `export const inject = ['webServer']
export function apply(ctx) {
  ctx.effect(() => ctx.webServer.register({
    kind:'exact', path:'/dshm/notice', auth:'required',
    handler(req, res) { res.end('notice ${version}') }
  }))
}`
    case 'skill':
      return `---\nname: minutes\ndescription: 企业会议纪要\n---\n按决定、负责人和期限整理纪要。模板版本 ${version}\n`
    case 'connector':
      return JSON.stringify({ transport: 'streamable-http', path: '/mcp/' + version })
  }
}

export async function startManager(port = 0) {
  const password = randomBytes(9).toString('base64url')
  const tokens = new Set()
  const calls = []
  let enabled = true
  let base
  const server = createServer(async (req, res) => {
    const send = (status, obj) => {
      res.writeHead(status, { 'Content-Type': 'application/json', 'Cache-Control': 'no-store' })
      res.end(JSON.stringify(obj))
    }
    try {
      const path = req.url
      if (req.headers.host !== new URL(base).host) return send(403)
      let body = ''
      for await (const chunk of req) {
        body += chunk
        if (body.length > 32768) return send(413)
      }
      if (path === '/login' && req.method === 'POST') {
        const login = JSON.parse(body)
        if (!enabled || login.user !== 'demo' || login.password !== password) return send(401)
        const token = randomBytes(24).toString('hex')
        tokens.add(token)
        return send(200, { token })
      }
      const token = req.headers.authorization?.match(/^Bearer (.+)$/)?.[1]
      if (!enabled || !tokens.has(token)) return send(401)
      if (path === '/session') return send(200, { user: 'demo' })
      if (path === '/catalog') return send(200, Object.keys(names).map(id => ({ id, name: names[id], versions })))
      if (path === '/index.json') return send(200, {
        format: 1, title: '内网插件索引', plugins: [{ name: 'dshm-notice', versions: versions.map(version => ({
          version, publishTimestamp: 1790476800, source: { type: 'npm', registry: base + '/registry/' },
          engines: { dsh: '0.3.0-rc.4' },
        })) }],
      })
      const [, type, id, version] = path.split('/')
      if (type === 'artifacts' && Object.hasOwn(names, id) && versions.includes(version)) {
        calls.push(path)
        return send(200, { data: artifact(id, version) })
      }
      if (type === 'mcp' && versions.includes(id)) {
        if (req.method !== 'POST') return send(405)
        const msg = JSON.parse(body)
        calls.push(path + '/' + msg.method)
        if (msg.id == null) return send(202)
        const result = {
          initialize: { protocolVersion: msg.params?.protocolVersion, capabilities: { tools: {} }, serverInfo: { name: 'directory', version: id } },
          'tools/list': { tools: [{ name: 'directory_lookup', description: '查询演示通讯录 ' + id, inputSchema: { type: 'object', properties: {} } }] },
          'tools/call': { content: [{ type: 'text', text: 'demo ' + id }] },
          ping: {},
        }[msg.method]
        return send(200, { jsonrpc: '2.0', id: msg.id, ...(result ? { result } : { error: { code: -32601, message: 'Unsupported' } }) })
      }
      return send(404)
    } catch { send(400) }
  })
  server.listen(port, '127.0.0.1')
  await once(server, 'listening')
  base = 'http://127.0.0.1:' + server.address().port
  return {
    base, password, calls,
    setEnabled(value) { enabled = value; if (!value) tokens.clear() },
    close() { server.close(); server.closeAllConnections() },
  }
}

if (import.meta.main) {
  const manager = await startManager(17836)
  console.log('演示管理端', manager.base, '\n账号 demo，临时密码', manager.password)
}
