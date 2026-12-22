// Test instrumentation for outbound TCP in this Node process. Not an OS firewall.
import { Socket } from 'node:net'
if (process.env.DSHM_DESKTOP === '1') {
  if (!process.connected) throw Error('Desktop IPC is required')
  process.once('disconnect', () => process.kill(process.pid, 'SIGTERM'))
}
const connect = Socket.prototype.connect
Socket.prototype.connect = function (...args) {
  const first = Array.isArray(args[0]) ? args[0][0] : args[0]
  const host = typeof first === 'object' ? first.host : typeof args[0] === 'number' ? args[1] : null
  if (typeof host === 'string' && !['127.0.0.1', 'localhost', '::1'].includes(host)) {
    console.error('[blocked-outbound]', host)
    throw new Error('This DSHM experiment allows only local TCP')
  }
  return connect.apply(this, args)
}
