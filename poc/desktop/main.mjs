import { app, BrowserWindow, dialog, Menu, session } from 'electron'
import { join } from 'node:path'
import { launch } from '../client.mjs'

app.setName('DSHM Desktop')
app.commandLine.appendSwitch('disable-background-networking')
app.commandLine.appendSwitch('disable-component-update')

let win, host, timer, loginURL
let quitting = false
let finished = false
let failed = false

function focus() {
  if (!win || win.isDestroyed()) return
  if (win.isMinimized()) win.restore()
  win.show()
  win.focus()
}

function fail(message) {
  if (failed || quitting) return
  failed = true
  clearTimeout(timer)
  dialog.showErrorBox('无法启动 DSHM Desktop', message)
  app.quit()
}

function loadLogin() {
  if (!quitting && loginURL && win && !win.isDestroyed()) {
    win.loadURL(loginURL).catch(err => {
      if (err.code !== 'ERR_ABORTED') fail('企业登录页加载失败。请退出并重新打开应用。')
    })
  }
}

function installMenu() {
  Menu.setApplicationMenu(Menu.buildFromTemplate([
    {label:app.name, submenu:[
      {role:'about',label:'关于 DSHM Desktop'}, {type:'separator'},
      {label:'退出登录', id:'sign-out', enabled:false, click:async () => {
        if (!loginURL || quitting) return
        try {
          const response = await win.webContents.session.fetch(new URL('/dshm/logout',loginURL).href, {
            method:'POST', headers:{'Content-Type':'application/json'},body:'{}',
          })
          if (!response.ok && response.status !== 401) throw Error('Logout failed')
          loadLogin()
        } catch { app.quit() }
      }},
      {type:'separator'}, {role:'hide', label:'隐藏 DSHM Desktop'},
      {role:'hideOthers',label:'隐藏其他应用'}, {role:'unhide',label:'全部显示'},
      {type:'separator'}, {role:'quit',label:'退出 DSHM Desktop'},
    ]},
    {label:'编辑', submenu:[
      {role:'undo',label:'撤销'},{role:'redo',label:'重做'}, {type:'separator'},
      {role:'cut',label:'剪切'}, {role:'copy',label:'复制'}, {role:'paste',label:'粘贴'},
      {role:'selectAll',label:'全选'},
    ]},
    {label:'显示', submenu:[
      {role:'reload',label:'重新加载'}, {role:'resetZoom',label:'实际大小'},
      {role:'zoomIn',label:'放大'}, {role:'zoomOut',label:'缩小'},
      {type:'separator'},{role:'togglefullscreen',label:'切换全屏'},
    ]},
    {label:'窗口', submenu:[
      {role:'minimize',label:'最小化'}, {role:'zoom',label:'缩放'}, {role:'close',label:'关闭窗口'},
      {type:'separator'},{role:'front',label:'前置全部窗口'},
    ]},
  ]))
}

async function startDesktop() {
  const isolated = session.fromPartition('dshm-workspace', {cache:false})
  isolated.setPermissionRequestHandler((_contents, _permission, answer) => answer(false))
  isolated.setPermissionCheckHandler(() => false)
  await isolated.setProxy({mode:'direct'})
  installMenu()
  win = new BrowserWindow({
    title:app.name, width:1240, height:820, minWidth:800, minHeight:580,
    show:false, backgroundColor:'#f7f9fc', acceptFirstMouse:true,
    webPreferences:{session:isolated, nodeIntegration:false, sandbox:true, contextIsolation:true, webSecurity:true},
  })
  const contents = win.webContents
  contents.setWindowOpenHandler(() => ({action:'deny'}))
  contents.on('will-attach-webview', event => event.preventDefault())
  contents.on('will-navigate', (event, target) => {
    if (!loginURL || new URL(target).origin !== new URL(loginURL).origin) event.preventDefault()
  })
  contents.on('page-title-updated', event => event.preventDefault())
  contents.on('did-navigate', (_event,url) => {
    Menu.getApplicationMenu().getMenuItemById('sign-out').enabled = !!loginURL && url !== loginURL
  })
  contents.on('render-process-gone', () => fail('工作台进程已停止。请重新打开应用。'))
  win.on('closed', () => { win = null; app.quit() })
  win.once('ready-to-show', focus)
  await win.loadFile(join(import.meta.dirname,'startup.html'))
  if (quitting) return
  host = launch(process.env.DSHM_MANAGER, {desktop:true})
  timer = setTimeout(() => fail('本机 DSH 服务未能及时启动，请检查应用包是否完整。'),90000)
  host.child.once('error', error => fail(error.message))
  host.child.once('exit', () => {
    if (!quitting) fail('本机 DSH 服务意外退出。\n' + host.log.slice(-700))
  })
  host.child.on('message', message => {
    if (quitting) return
    if (message.type === 'session-ended') return loadLogin()
    if (message.type !== 'desktop-ready' || loginURL) return
    if (!/^http:\/\/127\.0\.0\.1:\d+\/dshm\/login$/.test(message.url) || !/^[a-f0-9]{64}$/.test(message.desktopKey)) {
      fail('客户端启动信息不完整。')
      return
    }
    clearTimeout(timer)
    loginURL = message.url
    const {origin} = new URL(loginURL)
    const socketOrigin = origin.replace('http:', 'ws:')
    // No external navigation, and the launch secret never enters the DOM or URL.
    const allowed = url => [origin,socketOrigin].includes(new URL(url).origin)
    isolated.webRequest.onBeforeRequest({urls:['http://*/*','https://*/*','ws://*/*','wss://*/*']},
      (request,done) => done({cancel:!allowed(request.url)}))
    isolated.webRequest.onBeforeSendHeaders((request,done) => {
      if (allowed(request.url)) request.requestHeaders['X-DSHM-Desktop'] = message.desktopKey
      done({requestHeaders:request.requestHeaders})
    })
    loadLogin()
  })
}

if (!app.requestSingleInstanceLock()) app.quit()
else {
  app.on('second-instance',focus)
  app.on('activate',focus)
  app.on('before-quit', event => {
    if (finished) return
    event.preventDefault()
    if (quitting) return
    quitting = true
    clearTimeout(timer)
    Promise.resolve(host?.stop()).finally(() => { finished = true; app.quit() })
  })
  app.whenReady().then(startDesktop).catch(error => fail(error.message))
}
