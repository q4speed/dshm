// Offline inventory. Updating a lockfile requires a separate review of the diff.
import {
  readFileSync as read,
  writeFileSync as write,
  readdirSync as ls,
  existsSync,
} from 'node:fs'
import { execFileSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { join } from 'node:path'
const allowed = new Set([
  'MIT',
  'MIT-0',
  'ISC',
  'BSD-2-Clause',
  'BSD-3-Clause',
  'Apache-2.0',
  'Python-2.0',
  'BlueOak-1.0.0',
  'CC0-1.0',
  '(MIT OR CC0-1.0)',
])
const hash = (s) => createHash('sha256').update(s).digest('hex')
const records = [],
  notices = []
const json = (file) => JSON.parse(read(file, 'utf8'))
const go = (...args) => execFileSync('go', args, { encoding: 'utf8' }).trim()
const manifest = json('frontend/package.json')
if (
  manifest.license !== 'GPL-3.0-only' ||
  !read('../LICENSE', 'utf8').includes('Version 3, 29 June 2007')
)
  throw Error('Missing GPL-3.0-only declaration')
function texts(dir) {
  return ls(dir, { withFileTypes: true })
    .filter((f) => f.isFile() && /^(licen[sc]e|copying|notice)([._-]|$)/i.test(f.name))
    .map((f) => read(join(dir, f.name), 'utf8'))
    .join('\n')
}
function add(name, license, body) {
  if (!allowed.has(license) || (license === 'CC0-1.0' && !name.startsWith('npm:mdn-data@')))
    throw Error('License needs review: ' + name + ' ' + license)
  records.push(name + ' ' + license)
  notices.push(name + ' ' + license + '\n' + body)
}
const mod = JSON.parse(go('mod', 'edit', '-json'))
if (mod.Replace?.length) throw Error('Review Go replacements before use')
const paths = go(
  'list',
  '-m',
  '-f',
  '{{.Path}}@{{.Version}} {{.Dir}}',
  ...mod.Require.map((m) => m.Path),
)
for (const row of paths.split('\n')) {
  const i = row.indexOf(' '),
    name = row.slice(0, i),
    body = texts(row.slice(i + 1))
  const license = /apache license\s+version 2\.0/i.test(body)
    ? 'Apache-2.0'
    : /redistribution and use/i.test(body) && /endorse/i.test(body)
      ? 'BSD-3-Clause'
      : /permission is hereby granted/i.test(body)
        ? 'MIT'
        : 'unknown'
  add('go:' + name, license, body)
}
const lock = read('frontend/pnpm-lock.yaml', 'utf8')
const packages = lock.split('\npackages:\n')[1]?.split('\nsnapshots:\n')[0]
if (!packages) throw Error('Unexpected pnpm format')
const pending = new Set(
  Array.from(packages.matchAll(/^  '?([^ '\n]+@[^ '\n]+)'?:$/gm), (m) => m[1]),
)
const reviewedNative = json('scripts/native-licenses.json')
for (const [id, license] of Object.entries(reviewedNative)) {
  if (
    !pending.has(id) ||
    license !== 'MIT' ||
    !/^@(esbuild\/|rollup\/rollup-|parcel\/watcher-)/.test(id)
  )
    throw Error('Review native binary: ' + id)
}
const root = 'frontend/node_modules/.pnpm'
for (const entry of ls(root)) {
  const dir = join(root, entry, 'node_modules')
  if (!existsSync(dir)) continue
  function dirs(parent) {
    return ls(parent, { withFileTypes: true })
      .filter((x) => x.isDirectory())
      .map((x) => join(parent, x.name))
  }
  for (const pkg of dirs(dir).flatMap((p) => (p.startsWith(dir + '/@') ? dirs(p) : [p]))) {
    const file = join(pkg, 'package.json')
    if (!existsSync(file)) continue
    const data = json(file),
      id = data.name + '@' + data.version
    if (!pending.delete(id)) continue
    const license = data.license?.type ?? data.license
    if (reviewedNative[id] && reviewedNative[id] !== license)
      throw Error('Native license mismatch: ' + id)
    const source =
      data.repository?.url ||
      data.repository ||
      'https://registry.npmjs.org/' + data.name + '/' + data.version
    add('npm:' + id, license, texts(pkg) || 'See package metadata and upstream license: ' + source)
  }
}
// Hosts install different native helpers. Each is checked again when installed.
for (const id of pending) {
  if (reviewedNative[id] !== 'MIT') throw Error('Missing license metadata: ' + id)
}
const fingerprint =
  [
    'go.mod',
    'go.sum',
    'frontend/package.json',
    'frontend/pnpm-lock.yaml',
    'scripts/native-licenses.json',
  ]
    .map((path) => hash(read(path)) + '  ' + path)
    .join('\n') + '\n'
if (process.argv.includes('--print')) process.stdout.write(fingerprint)
else if (fingerprint !== read('scripts/reviewed-dependencies.sha256', 'utf8'))
  throw Error(
    'Dependencies changed. Review sources, licenses and distribution conditions before updating fingerprints.',
  )
const dest = process.argv.indexOf('--notices')
if (dest > 0) {
  const goLicense = read(join(go('env', 'GOROOT'), 'LICENSE'), 'utf8')
  write(
    join(process.argv[dest + 1], 'THIRD-PARTY-NOTICES.txt'),
    ['Go\n' + goLicense, ...notices.sort()].join('\n\n'),
  )
}
console.error(
  'Open source check:',
  mod.Require.length,
  'Go modules,',
  records.length - mod.Require.length,
  'installed npm packages,',
  pending.size,
  'other-platform native packages checked against reviewed metadata',
)
