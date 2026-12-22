// Run with "node docs/scripts/share-report.mjs". Each launch creates a new link.
import { createServer } from 'node:http'
import { networkInterfaces } from 'node:os'
import { readFileSync } from 'node:fs'
import { randomBytes } from 'node:crypto'

const device = process.argv[2] || 'en0'
const port = Number(process.argv[3] || 17837)
const local = /^(?:10\.|192\.168\.|172\.(?:1[6-9]|2[0-9]|3[01])\.)/
const ip = networkInterfaces()[device]?.find(
  entry => entry.family === 'IPv4' && !entry.internal && local.test(entry.address)
)?.address
if (!ip) throw new Error('没有找到局域网 IPv4 地址，请检查网络接口 ' + device)

// Only the standalone copy is ever loaded. Requests cannot select other files.
const report = readFileSync(new URL('../需求调研/分享版/WorkBuddy企业版对标与实施清单-分享版.html', import.meta.url))
const path = '/' + randomBytes(15).toString('base64url')
const server = createServer((req, res) => {
  res.setHeader('Cache-Control', 'private, no-store')
  res.setHeader('Referrer-Policy', 'no-referrer')
  res.setHeader('X-Robots-Tag', 'noindex, nofollow')
  res.setHeader('X-Content-Type-Options', 'nosniff')
  res.setHeader('Content-Security-Policy', "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src data:; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
  if (req.url !== path || req.headers.host !== ip + ':' + port) {
    res.writeHead(404).end()
    return
  }
  if (req.method !== 'GET' && req.method !== 'HEAD') {
    res.writeHead(405, { Allow: 'GET, HEAD' }).end()
    return
  }
  res.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8', 'Content-Length': report.length })
  res.end(req.method === 'HEAD' ? undefined : report)
})
server.listen(port, ip, () => console.log('http://' + ip + ':' + port + path))
