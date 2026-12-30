import { mkdirSync, readFileSync, rmSync } from 'node:fs'
import { join } from 'node:path'
import { gunzipSync } from 'node:zlib'
import { sha, requireValid } from './snapshot.mjs'
import { replace } from './storage.mjs'

// Keep remote paths out of the filesystem namespace. Verify again before every load.
export class Assets {
  constructor(root) {
    this.root = root
  }
  dir(item) {
    return join(this.root, sha(item.id), sha(item.versionId))
  }
  file(item, f) {
    return join(this.dir(item), sha(f.fileKey))
  }
  async prepare(item, api, signal) {
    if (item.kind === 'connector') {
      mkdirSync(this.dir(item), { recursive: true, mode: 0o700 })
      replace(join(this.dir(item), 'description.json'), JSON.stringify(item))
      return
    }
    requireValid(item.artifacts?.length, 'missing_artifact')
    mkdirSync(this.dir(item), { recursive: true, mode: 0o700 })
    for (const f of item.artifacts) {
      const bytes = await api.file(item, f, signal)
      requireValid(bytes.length === f.size && sha(bytes) === f.sha256, 'artifact_mismatch')
      if (item.kind === 'plugin' && f.role === 'package') bundleSource(item, bytes)
      replace(this.file(item, f), bytes)
    }
  }
  remove(item) {
    rmSync(join(this.root, sha(item.id)), { recursive: true, force: true })
  }
  read(item, role) {
    const file = item.artifacts.find((f) => f.role === role)
    requireValid(file, 'missing_artifact')
    const bytes = readFileSync(this.file(item, file))
    requireValid(sha(bytes) === file.sha256, 'artifact_mismatch')
    return bytes
  }
}

// The verification build supports single-entry ESM bundles, deliberately without
// npm lifecycle scripts or filesystem extraction. Reject alternate entry points.
function bundleSource(item, bytes) {
  const tar = gunzipSync(bytes, { maxOutputLength: 32 * 1024 * 1024 })
  const files = new Map()
  for (let i = 0; i + 512 <= tar.length && tar[i];) {
    const name = tar.toString('utf8', i, i + 100).split('\0')[0]
    const size = Number.parseInt(tar.toString('ascii', i + 124, i + 136), 8)
    requireValid(
      Number.isSafeInteger(size) &&
        size >= 0 &&
        i + 512 + size <= tar.length &&
        [0, 48, 53].includes(tar[i + 156]) &&
        !files.has(name),
      'unsupported_bundle',
    )
    if (tar[i + 156] !== 53) files.set(name, tar.subarray(i + 512, i + 512 + size))
    i += 512 + Math.ceil(size / 512) * 512
  }
  const manifest = JSON.parse(files.get('package/package.json').toString())
  requireValid(
    manifest.name === item.key &&
      manifest.version === item.version &&
      manifest.type === 'module' &&
      /^([.][/])?index[.]m?js$/.test(manifest.main) &&
      !['dependencies', 'peerDependencies', 'optionalDependencies'].some(
        (k) => Object.keys(manifest[k] ?? {}).length,
      ),
    'unsupported_bundle',
  )
  const patch = manifest.dsh?.bundle?.patch
  requireValid(typeof patch === 'string', 'unsupported_bundle')
  const source = files.get('package/' + manifest.main.replace(/^\.\//, ''))
  const spec = files.get('package/' + patch.replace(/^\.\//, ''))?.toString()
  const entry = /^\s*- insert:\s*- id: [\w-]+\s+name: ['"]?([@\w./-]+)['"]?\s*$/.exec(spec)
  requireValid(source && entry?.[1] === item.key, 'unsupported_bundle')
  return source
}

export async function loadBundle(item, bytes) {
  const source = bundleSource(item, bytes)
  const mod = await import('data:text/javascript;base64,' + source.toString('base64'))
  requireValid(typeof mod.apply === 'function', 'unsupported_bundle')
  return mod
}
