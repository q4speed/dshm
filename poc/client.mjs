// Start a disposable, local Web profile. Never copy the user's DSH home or credentials.
import { cpSync, mkdtempSync, mkdirSync, writeFileSync, rmSync, existsSync } from 'node:fs'
import { join, dirname, delimiter } from 'node:path'
import { tmpdir } from 'node:os'
import { spawn } from 'node:child_process'
import { fileURLToPath } from 'node:url'
import { once } from 'node:events'

export function launch(manager = 'http://127.0.0.1:17836', {desktop = false, open = false} = {}) {
  if (!/^http:\/\/127\.0\.0\.1:\d+$/.test(manager)) throw Error('Only a loopback test manager is supported')
  const root = mkdtempSync(join(tmpdir(), 'dshm-lab-'))
  const profile = join(root, 'dsh/profiles/web')
  const skills = join(root, 'managed-skills')
  mkdirSync(skills)
  const cwd = join(root, 'workspace')
  mkdirSync(cwd)
  const pkg = join(import.meta.dirname, 'runtime/dsh')
  const bundled = existsSync(join(pkg, 'lib/bin.js'))
  const cli = bundled ? join(pkg, 'lib/bin.js') : process.env.DSHM_CLI
  const node = desktop ? join(import.meta.dirname, 'runtime', process.platform === 'win32' ? 'node.exe' : 'node') : process.execPath
  if (!cli) throw Error('Set DSHM_CLI to the absolute path of @deepseek-ai/dsh/lib/bin.js')
  cpSync(join(import.meta.dirname, 'plugin'), join(profile, 'node_modules/dshm-client'), { recursive: true })
  writeFileSync(join(profile, 'package.json'), JSON.stringify({
    name: 'dshm-probe', private: true,
    dsh: { profile: { bundles: ['@deepseek-ai/dsh-base', '@deepseek-ai/dsh-web-app'] } },
  }))
  writeFileSync(join(profile, 'cordis.yml'), '[]\n')
  const disable = ['authentication-token','ui-brand-official','ui-settings-account','ui-account-notifications',
    'plugin-recommendations','client-ui-plugin-recommendations','ui-plugin-manager','ui-connector-account',
    'mcp-account','creation-recommendations','client-ui-creation-recommendations','plugin-manager','hmr','upstream-skills','ui-cordis','preset-cordis','preset-ptc','preset-minimal','preset-chat']
  const fsConfig = { includeDefaultRoots: false, customSkillDirs: [skills] }
  const patch = [
    ...disable.map(id => ({id, disabled:true})),
    { id: 'ui-settings-models', config: { credentialOnboarding: false } },
    { id: 'skill-filesystem', disabled:false, config: fsConfig },
    { id: 'preset-standard', config: { id:'standard', order:1, plugins:[
      { id:'skill-filesystem', name:'@deepseek-ai/dsh-skill-filesystem', config: fsConfig },
      { id:'tool-skill', name:'@deepseek-ai/dsh-tool-skill' },
    ] } },
    { insert: [{ id:'dshm-client', name:'dshm-client' }] },
  ]
  writeFileSync(join(profile, 'cordis.patch.yml'), JSON.stringify(patch, null, 2))
  const env = {
    HOME:root, USERPROFILE:root, DSH_HOME:join(root,'dsh'), DSH_AGENTS_HOME:join(root,'agents'),
    DSHM_MANAGER:manager, DSHM_SKILLS:skills, DSH_TELEMETRY_MODE:'DISABLED', LANG:'zh_CN.UTF-8',
    PATH: dirname(node) + delimiter + (process.platform === 'win32' ? process.env.SystemRoot + '\\System32' : '/usr/bin:/bin'),
    DSHM_DESKTOP: desktop ? '1' : '0',
    TMPDIR:root, TEMP:root, TMP:root, SystemRoot:process.env.SystemRoot,
  }
  const stdio = ['ignore','pipe','pipe']
  if (desktop) stdio.push('ipc')
  const child = spawn(node, ['--import', fileURLToPath(new URL('./local-only.mjs', import.meta.url)),
    cli, 'web','--host','127.0.0.1','--port','0', ...(desktop || !open ? ['--no-open'] : [])],
    { cwd, env, stdio, windowsHide:true })
  let log = ''
  child.stdout.on('data', data => { log = (log + data).slice(-16384); if (!desktop) process.stdout.write(data) })
  child.stderr.on('data', data => { log = (log + data).slice(-16384); if (!desktop) process.stderr.write(data) })
  child.once('close', () => rmSync(root, { force:true, recursive:true, maxRetries:3 }))
  return { child, root, get log() { return log }, async stop() {
    if (!child.pid || child.exitCode !== null || child.signalCode) return
    const done = once(child,'close')
    child.kill('SIGTERM')
    const timer = setTimeout(() => child.kill('SIGKILL'), 5000)
    try { await done } finally { clearTimeout(timer) }
  } }
}

if (import.meta.main) {
  const app = launch(process.env.DSHM_MANAGER, {open: !process.argv.includes('--no-open')})
  process.once('SIGINT', () => app.stop())
  process.once('SIGTERM', () => app.stop())
  app.child.on('exit', code => { process.exitCode = code ?? 0 })
}
