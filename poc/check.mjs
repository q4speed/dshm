import assert from 'node:assert/strict'
import { once } from 'node:events'
import { createRequire } from 'node:module'
import { join } from 'node:path'
import { mkdirSync, writeFileSync } from 'node:fs'
import { setTimeout as sleep } from 'node:timers/promises'
import { startManager } from './manager.mjs'
import { launch } from './client.mjs'

const manager = await startManager()
const clientDir = process.env.DSHM_TEST_ROOT
const app = clientDir ? (await import(join(clientDir,'client.mjs'))).launch(manager.base) : launch(manager.base)
const requireDSH = createRequire(clientDir ? join(clientDir,'runtime/dsh/lib/bin.js') : process.env.DSHM_CLI)
const { WebSocket } = requireDSH('ws')
const { parseMarketIndex, marketInstallTarget } = requireDSH('@deepseek-ai/dsh-plugin-market-index')
const post = data => ({method:'POST', headers:{'Content-Type':'application/json'}, body:JSON.stringify(data)})
let browser, page, socket
async function wait(fn, timeout = 12000) {
  const start = Date.now()
  let value
  while (Date.now() - start < timeout && app.child.exitCode === null) {
    value = await fn()
    if (value) return value
    await sleep(160)
  }
  throw Error('Timeout or Host exit: ' + fn.toString())
}
try {
  const url = await wait(() => app.log.match(/DSHM: (http:\/\/127\.0\.0\.1:\d+)/)?.[1], 35000)
  const get = (path, options) => fetch(url + path, {redirect:'manual', signal:AbortSignal.timeout(6000), ...options})
  const login = {user:'demo',password:manager.password}
  const rpc = () => post({ type:'client-request', rpcId:crypto.randomUUID(), method:'settings/describe', payload:{args:{}} })
  const connect = cookie => new WebSocket(url.replace('http:', 'ws:')+'/api/remote.mux', {headers:cookie?{cookie}:{}, handshakeTimeout:5000})
  async function denied(cookie) {
    const request = rpc()
    if (cookie) request.headers.cookie = cookie
    assert.equal((await get('/api/settings/describe',request)).status,401)
    for (const path of ['/', '/?token=invalid','/connect?token=invalid','/api/pluginManager/listBundles','/dshm/market']) {
      const response = await get(path, {headers:cookie?{cookie}:{}})
      assert.equal(response.status,path.startsWith('/connect?') ? 404 : 401,path+' -> '+response.status)
    }
    const ws = connect(cookie)
    await new Promise((resolve,reject) => {
      ws.once('open', () => {ws.close(); reject(Error('unexpected websocket'))})
      ws.once('error', err => err.message.includes('401') ? resolve() : reject(err))
    })
  }
  assert.equal((await get('/dshm/login')).status,200)
  await denied()
  assert.equal((await get('/dshm/login',post({...login,password:'wrong'}))).status,401)
  assert.equal((await fetch(manager.base+'/catalog')).status,401)
  assert.equal((await fetch(manager.base+'/artifacts/plugin/1.0.0')).status,401)
  console.log('PASS anonymous and bad credentials denied, including WS and package downloads')
  const {token} = await (await fetch(manager.base+'/login', post(login))).json()
  const raw = await (await fetch(manager.base+'/index.json',{headers:{Authorization:'Bearer '+token}})).json()
  const index = parseMarketIndex(raw, manager.base+'/index.json')
  const target = marketInstallTarget(index.plugins[0].name,index.plugins[0].versions[0])
  assert.equal(target.registry,manager.base+'/registry/')
  console.log('PASS DSH format 1 index ->',target)
  let cookie
  if (process.env.DSHM_PLAYWRIGHT) {
    const { chromium } = requireDSH(process.env.DSHM_PLAYWRIGHT)
    browser = await chromium.launch({channel:'chrome',headless:true,args:['--disable-background-networking']})
    page = await browser.newPage({locale:'zh-CN',viewport:{width:1380,height:850}})
    page.setDefaultTimeout(12000)
    page.on('pageerror',err=>console.error('Browser:',err.message.slice(0,300)))
    page.on('console',m=>{if(m.type()==='error') console.error('Page:',m.text().slice(0,260))})
    await page.route('**/*', route => new URL(route.request().url()).origin === url ? route.continue() : route.abort())
    await page.goto(url+'/dshm/login')
    await page.getByLabel('账号').fill(login.user)
    await page.getByLabel('临时密码').fill(login.password)
    await page.getByText('登录',{exact:true}).click()
    await page.waitForURL(url+'/')
    const saved = (await page.context().cookies()).find(c=>c.name.startsWith('dshm_'))
    cookie = saved.name + '=' + saved.value
    console.log('PASS browser submitted credentials and received DSHM cookie')
  } else {
    const response = await get('/dshm/login',post(login))
    assert.equal(response.status,200)
    cookie = response.headers.get('set-cookie').split(';')[0]
  }
  const auth = (path, init) => get(path,{...init,headers:{...init?.headers,cookie}})
  const home = await auth('/')
  assert.equal(home.status,200)
  assert.match(await home.text(),/dshm-client/)
  const described = await auth('/api/settings/describe',rpc())
  assert.equal(described.status,200)
  const info = await described.json()
  assert.ok(info.result.ok && JSON.stringify(info).includes('"namespaces"'))
  console.log('PASS authenticated DSH settings/describe RPC')
  socket = connect(cookie)
  await once(socket,'open')
  console.log('PASS DSH Host admission, browser module, authorized WebSocket')
  const market = async (input,status = 200) => {
    const res = await auth('/dshm/market',input && post(input))
    assert.equal(res.status,status,JSON.stringify(input))
    if (status === 200) return res.json()
  }
  const status = async () => (await auth('/dshm/verify')).json()
  const ids = ['plugin','connector','skill']
  assert.deepEqual((await market()).map(x=>x.id),ids)
  await market({id:'plugin',action:'install',version:'3.0.0'},400)
  await market({id:'external',action:'install',url:'https://example.invalid'},400)
  const foreign = join(app.root,'workspace/.agents/skills')
  mkdirSync(foreign,{recursive:true})
  writeFileSync(join(foreign,'foreign.md'),'---\nname: foreign\ndescription: demo\n---\nlocal')
  assert.deepEqual(await status(), {foreign:false,packageManager:false})
  for (const version of ['1.0.0','1.1.0']) {
    for (const id of ids) await market({action:'install',id,version})
    assert.equal(await (await auth('/dshm/notice')).text(),'notice '+version)
    await wait(async () => (await status()).skill?.includes(version))
    await wait(async () => {
      const {mcp} = await status()
      return mcp?.state === 'connected' && mcp.toolCount === 1 && manager.calls.includes('/mcp/'+version+'/tools/list')
    })
    console.log('PASS Cordis route, MCP tools/list and skills.get',version,await status())
  }
  for (const id of ids) await market({action:'remove',id})
  await wait(async () => {const s = await status();return !s.skill && !s.mcp})
  assert.equal((await auth('/dshm/notice')).status,404)
  assert.ok((await market()).every(x=>!x.installed))
  console.log('PASS uninstall, package allowlist and isolated skill lookup')
  if (page) {
    await page.getByText('企业工作台',{exact:true}).first().waitFor()
    await sleep(650)
    const next = page.getByText('继续',{exact:true}).first()
    if (await next.isVisible()) await next.click()
    await sleep(450)
    await page.getByText('企业市场',{exact:true}).first().click()
    await page.getByText('企业公告插件').waitFor()
    await page.getByText('安装',{exact:true}).first().click()
    await page.getByText('升级',{exact:true}).first().click()
    await page.getByText('1.1.0',{exact:true}).first().waitFor()
    await page.getByText('安装',{exact:true}).first().click()
    await page.getByText('1.0.0',{exact:true}).first().waitFor()
    if (process.env.DSHM_SCREENSHOT) await page.screenshot({path:process.env.DSHM_SCREENSHOT})
    await page.getByText('卸载',{exact:true}).first().click()
    await page.getByText('1.1.0',{exact:true}).first().waitFor({state:'hidden'})
    await page.getByText('卸载',{exact:true}).first().click()
    await page.getByText('卸载',{exact:true}).first().waitFor({state:'hidden'})
    assert.ok((await market()).every(x=>!x.installed))
    console.log('PASS real browser sidebar, main page, install, upgrade and uninstall')
    await browser.close()
  }
  const closed = once(socket,'close')
  manager.setEnabled(false)
  await Promise.race([closed,sleep(5500,undefined,{ref:false}).then(()=>{throw Error('socket was not closed')})])
  await denied(cookie)
  assert.equal((await get('/dshm/login',post(login))).status,401)
  assert.equal((await fetch(manager.base+'/catalog',{headers:{Authorization:'Bearer '+token}})).status,401)
  console.log('PASS account disabled, socket closed, old cookie and subsequent logins denied')
  manager.setEnabled(true)
  const again = await get('/dshm/login',post(login))
  assert.equal(again.status,200)
  const next = again.headers.get('set-cookie').split(';')[0]
  manager.close()
  await wait(async () => (await get('/',{headers:{cookie:next}})).status===401)
  console.log('PASS management service offline, session refused')
  assert.doesNotMatch(app.log,/blocked-outbound|entries did not activate/)
} finally {
  socket?.terminate()
  await browser?.close()
  manager.close()
  await app.stop()
}
