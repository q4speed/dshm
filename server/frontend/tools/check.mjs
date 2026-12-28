import fs from 'node:fs'
import { parse } from 'vue/compiler-sfc'
import ts from 'typescript'
import { violation } from './boundaries.mjs'

const errors = []
for (const file of fs.globSync('**/*.go', { exclude: ['node_modules/**', 'dist/**'] }))
  errors.push(file + ' belongs in the Go backend, outside frontend/')

for (const entry of fs.readdirSync('src', { recursive: true })) {
  const file = entry.replaceAll('\\', '/')
  if (!/\.(ts|vue)$/.test(file) || file.endsWith('.d.ts')) continue
  const raw = fs.readFileSync('src/' + file, 'utf8')
  let text = raw
  if (file.endsWith('.vue')) {
    const { descriptor } = parse(raw)
    if (
      [descriptor.script, descriptor.scriptSetup].some((script) => script && script.lang !== 'ts')
    )
      errors.push(file + ' requires TypeScript')
    if (descriptor.styles.some((style) => /:global\(/.test(style.content)))
      errors.push(file + ' global styles belong in styles/')
    text = [descriptor.script?.content, descriptor.scriptSetup?.content].join('\n')
    if (descriptor.styles.some((style) => !style.scoped))
      errors.push(file + ' requires scoped styles')
  }
  const tree = ts.createSourceFile(file, text, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS)
  const error = (n, detail) =>
    errors.push(
      file + ':' + (tree.getLineAndCharacterOfPosition(n.getStart()).line + 1) + ' ' + detail,
    )
  function visit(n) {
    let mod
    if (ts.isImportDeclaration(n) || ts.isExportDeclaration(n)) mod = n.moduleSpecifier
    if (ts.isCallExpression(n)) {
      if (
        n.expression.kind === ts.SyntaxKind.ImportKeyword ||
        n.expression.getText() === 'require'
      ) {
        mod = n.arguments[0]
        if (!mod || !ts.isStringLiteralLike(mod)) error(n, 'dynamic import must be a literal')
      }
      if (n.expression.getText() === 'import.meta.glob' && file !== 'app/features.ts')
        error(n, 'only the registry may discover modules')
      if (
        ['fetch', 'window.fetch', 'globalThis.fetch'].includes(n.expression.getText()) &&
        !file.startsWith('api/')
      )
        error(n, 'use src/api for HTTP')
    }
    if (ts.isImportTypeNode(n) && ts.isLiteralTypeNode(n.argument)) mod = n.argument.literal
    if (mod && ts.isStringLiteralLike(mod)) {
      const problem = violation(file, mod.text)
      if (problem) error(n, problem + ' (' + mod.text + ')')
    }
    ts.forEachChild(n, visit)
  }
  visit(tree)
}
if (errors.length) throw new Error(errors.join('\n'))
