// Drive the packaged macOS application itself. No external browser or dsh on PATH.
import { strict as assert } from 'node:assert'
import { mkdtempSync, rmSync } from 'node:fs'
import { once } from 'node:events'
import { createRequire } from 'node:module'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'
import { spawn } from 'node:child_process'
import { setTimeout as sleep } from 'node:timers/promises'
import { startManager } from '../manager.mjs'

const require = createRequire(import.meta.url)
const { _electron } = require(process.env.DSHM_PLAYWRIGHT || 'playwright')
const appDir = resolve(process.argv[2])
const userData = mkdtempSync(join(tmpdir(),'dshm-ui-'))
let desktop, manager, page, url, admin
async function startAdmin() {
  if (!process.env.DSHM_ADMIN_TEST) return startManager()
  admin = spawn(process.env.DSHM_ADMIN_TEST,[],{stdio:['ignore','pipe','inherit']})
  let output = ''
  admin.stdout.on('data', bytes => { output += bytes })
  for (let i=0; i<150 && admin.exitCode===null; i++) {
    const match = output.match(/临时密码 (\S+)/)
    if (match) return {password:match[1],async close() {
      if (admin.exitCode!==null || admin.signalCode) return
      const stopped = once(admin,'exit')
      admin.kill()
      await stopped
    }}
    await sleep(100)
  }
  throw Error('Manager startup failed')
}
try {
  manager = await startAdmin()
  desktop = await _electron.launch({
    executablePath:join(appDir,'Contents/MacOS/DSHM Desktop'),
    args:['--user-data-dir='+userData],
    env:{HOME:process.env.HOME,PATH:'/usr/bin:/bin',TMPDIR:tmpdir(),LANG:'zh_CN.UTF-8',
      ...(manager.base ? {DSHM_MANAGER:manager.base} : {})},
    timeout:60000,
  })
  desktop.process().stderr.on('data',b=>console.error(String(b).slice(-450)))
  desktop.on('console', msg => {if (msg.type()==='error') console.error(msg.text().slice(0,200))})
  page = await desktop.firstWindow({timeout:45000})
  page.setDefaultTimeout(16000)
  page.on('pageerror', e => console.error(e.message.slice(0,250)))
  page.on('console', m => { if (m.type()==='error') console.error(m.text().slice(0,220)) })
  await page.waitForURL('**/dshm/login',{timeout:85000})
  await page.getByLabel('账号').waitFor()
  url = new URL(page.url()).origin
  const info = await desktop.evaluate(({app,BrowserWindow}) => ({
    packaged:app.isPackaged, name:app.getName(), version:app.getVersion(),
    windows:BrowserWindow.getAllWindows().length,visible:BrowserWindow.getAllWindows()[0].isVisible(),
  }))
  console.log('Desktop',info)
  assert.ok(info.packaged && info.visible && info.windows===1 && info.name==='DSHM Desktop')
  assert.equal((await fetch(url+'/dshm/login')).status,403)
  assert.equal(await page.evaluate(()=>typeof window.require),'undefined')
  console.log('PASS native Electron login window, standalone HTTP access denied')
  if (process.env.DSHM_EVIDENCE) await page.screenshot({path:join(process.env.DSHM_EVIDENCE,'desktop-login.png')})
  async function login() {
    await page.getByLabel('账号').fill('demo')
    await page.getByLabel('临时密码').fill(manager.password)
    await page.getByRole('button',{name:'登录',exact:true}).click()
    await page.waitForURL(url+'/')
    await page.getByText('企业工作台',{exact:true}).first().waitFor()
    const welcome = page.getByText('继续',{exact:true}).first()
    await welcome.waitFor({timeout:2200}).catch(()=>{})
    if (await welcome.isVisible()) await welcome.click()
    await page.getByText('企业市场',{exact:true}).first().click()
    await page.getByText('企业公告插件').waitFor()
  }
  await login()
  const item = text => page.getByText(text,{exact:true}).first()
  await item('安装').click()
  await item('升级').click()
  await item('1.1.0').waitFor()
  await item('安装').click()
  await item('1.0.0').waitFor()
  assert.equal(await page.evaluate(async()=>await (await fetch('/dshm/notice')).text()),'notice 1.1.0')
  assert.equal(desktop.windows().length,1)
  if (process.env.DSHM_EVIDENCE) await page.screenshot({path:join(process.env.DSHM_EVIDENCE,'desktop-market.png')})
  await item('卸载').click()
  await item('1.1.0').waitFor({state:'hidden'})
  console.log('PASS enterprise plugin preloaded, private market, install, upgrade, uninstall')
  await desktop.evaluate(({Menu})=>Menu.getApplicationMenu().getMenuItemById('sign-out').click())
  await page.waitForURL('**/dshm/login')
  await login()
  console.log('PASS application menu logout and second login')
  await manager.close()
  await page.waitForURL('**/dshm/login')
  console.log('PASS loss of manager returns to login in same window')
  await desktop.close()
  desktop = null
  await assert.rejects(fetch(url+'/dshm/login',{signal:AbortSignal.timeout(2000)}))
  console.log('PASS application quit releases the Host listener')
} catch(error) {
  if (page && !page.isClosed()) console.error('Page:',page.url(),(await page.locator('body').innerText({timeout:1500}).catch(()=>'' )).slice(0,420))
  throw error
} finally {
  await desktop?.close().catch(()=>{})
  await manager?.close()
  if (admin && !admin.killed && admin.exitCode===null) admin.kill()
  rmSync(userData,{recursive:true,force:true,maxRetries:4})
}
