import { randomBytes } from 'node:crypto'
import { spawn } from 'node:child_process'
import { once } from 'node:events'
import { existsSync, mkdirSync, writeFileSync, readFileSync, cpSync } from 'node:fs'
import { createServer } from 'node:net'
import { join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { homedir } from 'node:os'

const source = resolve(import.meta.dirname, '../plugin')
const id = 'onepanel-dsh-managed'
export async function prepare(root) {
  const dsh = join(root, 'dsh'),
    profile = join(dsh, 'profiles/desktop')
  const dest = join(profile, 'node_modules', id)
  for (const p of [
    root,
    dsh,
    dest,
    join(root, 'tmp'),
    join(root, 'home'),
    join(root, 'work'),
    join(root, 'browser'),
  ])
    mkdirSync(p, { recursive: true, mode: 0o700 })
  const available = createServer()
  available.listen(0, '127.0.0.1')
  await once(available, 'listening')
  const port = available.address().port
  const token = randomBytes(32).toString('hex')
  await new Promise((r) => available.close(r))
  cpSync(source, dest, { recursive: true })
  const data = readFileSync(join(source, 'ui/client.js'), 'utf8').replace(
    '__ONEPANEL_BRIDGE__',
    'http://127.0.0.1:' + port + '/' + token,
  )
  writeFileSync(join(dest, 'client.js'), data, { mode: 0o600 })
  const file = (name, content) => writeFileSync(join(profile, name), content, { mode: 0o600 })
  if (!existsSync(join(profile, 'package.json'))) {
    file(
      'package.json',
      JSON.stringify({
        name: 'dsh-profile-desktop',
        private: true,
        dependencies: {},
        dsh: {
          profile: {
            bundles: [
              '@deepseek-ai/dsh-base',
              '@deepseek-ai/dsh-web-app',
              '@deepseek-ai/dsh-desktop-host',
              '@deepseek-ai/dsh-client-ui-connectors',
              '@deepseek-ai/dsh-experimental-plugin-market-bundle',
            ],
          },
        },
      }),
    )
    file('cordis.yml', '[]\n')
  }
  file(
    'cordis.patch.yml',
    JSON.stringify([
      { insert: [{ id: 'onepanel-managed', name: id }] },
      { id: 'agent-loop', inject: ['onepanelGuard'] },
      { id: 'ui-settings-models', config: { credentialOnboarding: false } },
      { id: 'ui-settings-account', config: { version: 1, step: 'done', completion: 'skipped' } },
      { id: 'plugin-market', config: { indexes: [] } },
    ]),
  )
  const home = join(root, 'home')
  return {
    dir: dest,
    env: {
      HOME: home,
      USERPROFILE: home,
      CFFIXED_USER_HOME: home,
      DSH_HOME: dsh,
      DSH_DESKTOP_USER_DATA_DIR: join(root, 'browser'),
      DSH_AGENTS_HOME: join(root, 'agents'),
      TMPDIR: join(root, 'tmp') + '/',
      LANG: 'zh_CN.UTF-8',
      SHELL: process.env.SHELL,
      PATH: process.env.PATH,
      DSH_TELEMETRY_DISABLED: '1',
      DSH_TELEMETRY_MODE: 'DISABLED',
      ONEPANEL_BRIDGE_TOKEN: token,
      ONEPANEL_BRIDGE_PORT: String(port),
    },
  }
}

export function launch(app, root, env, extra = []) {
  if (!existsSync(app)) throw Error('请用 DSH_EXECUTABLE 指向官方桌面客户端可执行文件')
  return spawn(app, ['--user-data-dir=' + join(root, 'browser'), '--lang=zh-CN', ...extra], {
    cwd: join(root, 'work'),
    env,
    stdio: ['ignore', 'pipe', 'pipe'],
  })
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const root = join(homedir(), '.1panel-dsh-verification')
  const app =
    process.env.DSH_EXECUTABLE || '/Applications/DeepSeek Harness.app/Contents/MacOS/DeepSeek Harness'
  const { env } = await prepare(root)
  const child = launch(app, root, env)
  child.stdout.resume()
  child.stderr.resume()
  const [code] = await once(child, 'close')
  process.exitCode = code ?? 1
}
