import { valid, validRange } from 'semver'
import { validPath } from './skill'

export interface Manifest {
  name: string
  version: string
  description?: string
  dsh: { bundle: { patch: string | string[]; platforms?: string[] } }
  engines?: { dsh?: string; node?: string }
  dependencies?: Record<string, string>
  optionalDependencies?: Record<string, string>
  peerDependencies?: Record<string, string>
}
export type Bundle = {
  mode: 'bundle'
  manifest: Manifest
  filename: string
  size: string
  patches: string[]
}
export function platformText(b: Bundle) {
  const names: Record<string, string> = { darwin: 'macOS', win32: 'Windows', linux: 'Linux' }
  return b.manifest.dsh.bundle.platforms?.map((p) => names[p] || p).join('、') || '未限定'
}
export function dependencies(b: Bundle) {
  const m = b.manifest
  return [
    ...new Set([
      ...Object.keys(m.dependencies ?? {}),
      ...Object.keys(m.optionalDependencies ?? {}),
      ...Object.keys(m.peerDependencies ?? {}),
    ]),
  ]
}
export function humanSize(size: number) {
  return size < 1024
    ? size + ' B'
    : size < 1048576
      ? (size / 1024).toFixed(1) + ' KB'
      : (size / 1048576).toFixed(1) + ' MB'
}
// Inspect regular npm tar entries in memory. Never extract or execute plugin code.
async function readTar(file: File) {
  if (!/\.(tgz|tar\.gz)$/i.test(file.name)) throw Error('请选择 npm 打包的 .tgz 或 .tar.gz 文件')
  if (file.size > 32 * 1024 * 1024) throw Error('支持 32 MB 以内的安装包')
  const reader = file.stream().pipeThrough(new DecompressionStream('gzip')).getReader()
  const chunks: Uint8Array[] = []
  let length = 0
  while (true) {
    const { done, value } = await reader.read()
    if (done) break
    length += value.length
    if (length > 64 * 1024 * 1024) {
      await reader.cancel()
      throw Error('解压后超出 64 MB 预览限制')
    }
    chunks.push(value)
  }
  const bytes = new Uint8Array(length)
  let pos = 0
  for (const c of chunks) {
    bytes.set(c, pos)
    pos += c.length
  }
  const names = new Set<string>()
  const decoder = new TextDecoder('utf-8', { fatal: true })
  const read = (p: number, n: number) =>
    decoder.decode(bytes.subarray(p, p + n)).split('\0')[0] ?? ''
  let json = ''
  for (let i = 0; i < length;) {
    if (i + 512 > length) throw Error('安装包不完整')
    if (bytes[i] === 0) break
    const sum = bytes
      .subarray(i, i + 512)
      .reduce((n, v, k) => n + (k >= 148 && k < 156 ? 32 : v), 0)
    if (parseInt(read(i + 148, 8), 8) !== sum) throw Error('安装包目录校验失败')
    const path = [read(i + 345, 155), read(i, 100)].filter(Boolean).join('/')
    const type = bytes[i + 156]
    const size = parseInt(read(i + 124, 12), 8)
    i += 512
    if (!(size >= 0) || i + size > length) throw Error('安装包内容不完整')
    if (type === 0 || type === 48) {
      if (!path.startsWith('package/') || !validPath(path) || names.has(path))
        throw Error('包内路径无效或重复')
      names.add(path)
      if (path === 'package/package.json') {
        if (size > 512 * 1024) throw Error('package.json 过大，无法预览')
        json = decoder.decode(bytes.subarray(i, i + size))
      }
    } else if (type !== 53) throw Error('仅支持包含普通文件和目录的 npm 包')
    i += Math.ceil(size / 512) * 512
  }
  if (!json) throw Error('缺少 package/package.json')
  return { manifest: JSON.parse(json) as Manifest, names }
}
export async function inspectBundle(file: File): Promise<Bundle> {
  const { manifest: m, names } = await readTar(file)
  if (
    typeof m?.name !== 'string' ||
    m.name.length > 214 ||
    !/^(?:@[a-z0-9][a-z0-9._~-]*\/)?[a-z0-9][a-z0-9._~-]*$/.test(m.name)
  )
    throw Error('请检查 package.json 中的 npm 包名')
  if (typeof m.version !== 'string' || !valid(m.version) || m.version.startsWith('v'))
    throw Error('package.json 需要精确的版本号')
  const bundle = m.dsh?.bundle
  const paths = Array.isArray(bundle?.patch) ? bundle.patch : [bundle?.patch]
  if (
    !paths.length ||
    paths.some((p) => typeof p !== 'string' || !validPath(p.replace(/^\.\//, '')))
  )
    throw Error('请在 dsh.bundle.patch 中声明有效的补丁路径')
  const patches = paths.map((p) => p.replace(/^\.\//, ''))
  for (const path of patches)
    if (!names.has('package/' + path)) throw Error('安装包缺少补丁文件 ' + path)
  if (
    bundle.platforms !== undefined &&
    (!Array.isArray(bundle.platforms) || !bundle.platforms.every((p) => typeof p === 'string' && p))
  )
    throw Error('请检查 dsh.bundle.platforms')
  if (
    m.engines !== undefined &&
    (!m.engines || typeof m.engines !== 'object' || Array.isArray(m.engines))
  )
    throw Error('请检查 package.json 中的 engines 声明')
  for (const range of [m.engines?.node, m.engines?.dsh])
    if (range !== undefined && (typeof range !== 'string' || !range.trim() || !validRange(range)))
      throw Error('请检查 engines 中的 DSH 和 Node 兼容范围')
  for (const map of [m.dependencies, m.optionalDependencies, m.peerDependencies])
    if (
      map !== undefined &&
      (!map ||
        typeof map !== 'object' ||
        Array.isArray(map) ||
        Object.values(map).some((value) => typeof value !== 'string' || !value.trim()))
    )
      throw Error('请检查 package.json 中的依赖声明')
  if (m.description !== undefined && typeof m.description !== 'string')
    throw Error('包说明必须是文本')
  return { mode: 'bundle', manifest: m, filename: file.name, patches, size: humanSize(file.size) }
}
