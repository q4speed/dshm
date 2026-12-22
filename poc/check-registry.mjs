// Independent experiment: the standard dsh plugin CLI with an isolated private npm endpoint.
import { createServer } from 'node:http'
import { once } from 'node:events'
import { promisify } from 'node:util'
import { execFile } from 'node:child_process'
import { createHash, randomBytes } from 'node:crypto'
import { createRequire } from 'node:module'
import { mkdirSync, mkdtempSync, readFileSync, writeFileSync, rmSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { tmpdir } from 'node:os'
import assert from 'node:assert/strict'

const run = promisify(execFile)
const cli = process.env.DSHM_CLI
const require = createRequire(cli)
const tar = require('tar')
const { parseMarketIndex, marketInstallTarget } = require('@deepseek-ai/dsh-plugin-market-index')
const key = randomBytes(18).toString('hex')
const root = mkdtempSync(join(tmpdir(), 'dshm-registry-'))
const name = 'dshm-notice'
const releases = ['1.0.0','1.1.0']
const downloads = []
const files = new Map()
const server = createServer((req,res)=>{
  if (req.headers.authorization !== 'Bearer '+key) return res.writeHead(401).end()
  if (!files.has(req.url)) return res.writeHead(404).end()
  const data = files.get(req.url)
  downloads.push(req.url)
  res.writeHead(200,{'Content-Type':Buffer.isBuffer(data)?'application/octet-stream':'application/json'})
  res.end(data)
})
try {
  server.listen(0, '127.0.0.1')
  await once(server, 'listening')
  const host = '127.0.0.1:'+server.address().port
  const registry = 'http://'+host+'/'
  const meta = { name, versions:{}, time:{}, 'dist-tags':{latest:releases.at(-1)} }
  const pkg = join(root,'package')
  mkdirSync(pkg)
  for (const version of releases) {
    const manifest = {name,version,type:'module',main:'index.js',engines:{dsh:'0.3.0-rc.4'},dsh:{bundle:{patch:'./cordis.patch.yml'}}}
    writeFileSync(join(pkg,'package.json'),JSON.stringify(manifest))
    writeFileSync(join(pkg,'index.js'),"export function apply() { console.log('loaded "+version+"') }")
    writeFileSync(join(pkg,'cordis.patch.yml'), JSON.stringify([{insert:[{id:'notice-v'+version.replaceAll('.',''),name}]}]))
    const archive = name+'-'+version+'.tgz'
    tar.c({cwd:root,gzip:true,sync:true,file:join(root,archive)},['package'])
    const data = readFileSync(join(root,archive))
    const path = name+'/-/'+archive
    files.set('/'+path,data)
    meta.versions[version] = {...manifest,dist:{tarball:registry+path,integrity:'sha512-'+createHash('sha512').update(data).digest('base64')}}
    meta.time[version] = '2025-12-01T00:00:00Z'
  }
  files.set('/'+name,JSON.stringify(meta))
  files.set('/index.json', JSON.stringify({format:1,title:'企业目录',plugins:[{name,versions:releases.map(version=>({
    version,publishTimestamp:1764547200,source:{type:'npm',registry}
  }))}]}))
  const url = registry+'index.json'
  const raw = await (await fetch(url,{headers:{Authorization:'Bearer '+key}})).json()
  const index = parseMarketIndex(raw,url)
  const home = join(root,'dsh')
  const env = { HOME:root, DSH_HOME:home, PATH:dirname(process.execPath)+':/usr/bin:/bin',
    XDG_CACHE_HOME:root, XDG_CONFIG_HOME:root, XDG_DATA_HOME:root, CI:'1', DSH_TELEMETRY_MODE:'DISABLED',
    npm_config_registry:registry, npm_config_userconfig:join(root,'.npmrc'),
    NODE_OPTIONS:'--import='+new URL('./local-only.mjs', import.meta.url).href }
  writeFileSync(join(root,'.npmrc'),'registry='+registry+'\n//'+host+'/:_authToken='+key+'\n',{mode:0o600})
  async function dsh(...args) {
    const {stdout,stderr} = await run(process.execPath,[cli,...args],{cwd:root,env,timeout:25000,maxBuffer:4*1024*1024})
    assert.doesNotMatch(stderr+stdout,/blocked-outbound/)
    return stdout
  }
  const command = (...args) => dsh('plugin','--profile','web', ...args)
  for (const version of releases) {
    const target = marketInstallTarget(name,index.plugins[0].versions.find(x=>x.version===version))
    await command('add',target.spec,'--registry='+target.registry,'--ignore-scripts','--save-exact')
    const tree = await dsh('web','--dump-config')
    assert.ok(downloads.includes('/'+name+'/-/'+name+'-'+version+'.tgz'))
    assert.ok(tree.includes('id: notice-v'+version.replaceAll('.','')))
    assert.ok(!tree.includes('id: notice-v'+releases.find(v=>v!==version).replaceAll('.','')))
    console.log('PASS private npm tarball and persistent DSH bundle layer',target.spec)
  }
  await command('remove',name)
  assert.ok(!(await dsh('web','--dump-config')).includes('id: notice-v'))
  console.log('PASS DSH bundle removed. Registry requests:',downloads)
} catch (e) {
  console.error((e.stdout??'').replaceAll(key,'***').slice(-1200),(e.stderr??'').replaceAll(key,'***').slice(-600),e.message.replaceAll(key,'***').slice(0,400))
  process.exitCode=1
} finally {
  server.close()
  server.closeAllConnections()
  rmSync(root,{recursive:true,force:true,maxRetries:3})
}
