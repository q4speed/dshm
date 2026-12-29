import { firefox, expect } from '../../frontend/testkit/playwright.ts'
import { readFileSync } from 'node:fs'
import { Buffer } from 'node:buffer'
import process from 'node:process'
import { URL } from 'node:url'
import { expectActionGroup } from './button-layout.mjs'
const url = process.argv[2]
if (new URL(url).hostname !== '127.0.0.1') throw Error('loopback test only')
const browser = await firefox.launch()
const page = await browser.newPage({
  viewport: { width: 1440, height: 940 },
  locale: 'zh-CN',
  reducedMotion: 'reduce',
})
const button = (name, root = page) => root.getByRole('button', { name, exact: true })
const dialog = page.getByRole('dialog')
const card = (name) => page.locator('.product').filter({ hasText: name })
const errors = []
page.on('pageerror', (e) => errors.push(e.message))
page.on('response', (r) => {
  if (r.status() >= 400 && !r.url().endsWith('/sessions/current'))
    errors.push(r.status() + ' ' + new URL(r.url()).pathname)
})
page.setDefaultTimeout(7000)
async function snap(label) {
  if (process.env.DSH_SNAPSHOT)
    await page.screenshot({ path: '../.local/extensions-' + label + '.png' })
}
try {
  await page.goto(url + '#/market')
  await page.getByLabel('登录账号', { exact: true }).fill('admin')
  await page.getByLabel('密码', { exact: true }).fill(readFileSync(0, 'utf8'))
  await button('登录').click()
  await expect(card('文档摘要')).toBeVisible()
  await expect(button('删除', card('文档摘要'))).toHaveCount(0)
  for (const action of ['导入', '升级']) {
    await button('导入').click()
    await dialog.locator('input[accept=".md"]').setInputFiles({
      name: 'SKILL.md',
      mimeType: 'text/markdown',
      buffer: Buffer.from(
        '---\nname: weekly-report\ndescription: 整理本周记录\n---\n# 周报摘要\n' + action,
      ),
    })
    await button(action, dialog).click()
    await expect(dialog).toHaveCount(0)
  }
  await expect(card('周报摘要')).toContainText('1.0.1')
  await button('连接器').click()
  await expect(button('删除', card('帮助中心'))).toHaveCount(0)
  await button('新增').click()
  await page.locator('#ext-name').fill('内部文档')
  await page.locator('#ext-about').fill('检索文档')
  const picker = button('选择图标')
  await picker.click()
  await button('上传图标', dialog).click()
  const png = await page.evaluate(() => {
    const canvas = globalThis.document.createElement('canvas')
    canvas.getContext('2d').fillRect(0, 0, 100, 80)
    return canvas.toDataURL().split(',')[1]
  })
  await dialog.locator('input[type=file]').setInputFiles({
    name: 'icon.png',
    mimeType: 'image/png',
    buffer: Buffer.from(png, 'base64'),
  })
  await button('确定', dialog).click()
  await expect(picker.locator('img')).toBeVisible()
  const uploaded = await picker.locator('img').getAttribute('src')
  expect(uploaded).toMatch(/^data:image\/png;base64,/)
  await page.locator('#connector-name').fill('team-docs')
  await page.locator('#connector-url').fill(process.argv[3] + '/mcp')
  await page.getByText('Bearer 令牌', { exact: true }).click()
  await page.locator('.credential-fields .el-select').click()
  await page.getByRole('option', { name: '管理员统一配置' }).click()
  await page.locator('input[type=password]').fill('test-only-1122')
  await snap('form')
  await expectActionGroup(page.locator('.heading .action'), ['查看配置', '取消', '保存'])
  await button('保存').click()
  await expect(card('内部文档')).toContainText('已禁用')
  await page.reload()
  await expect(card('内部文档')).toBeVisible()
  await expect(card('内部文档').locator('img')).toHaveAttribute('src', uploaded)
  await button('编辑', card('内部文档')).click()
  await expect(page.locator('input[type=password]')).toHaveValue('')
  await expect(page.locator('input[type=password]')).toHaveAttribute(
    'placeholder',
    '已配置，留空不变',
  )
  await picker.click()
  await button('恢复默认', dialog).click()
  await button('取消', dialog).click()
  await expect(picker.locator('img')).toHaveAttribute('src', uploaded)
  await picker.click()
  await button('恢复默认', dialog).click()
  await button('确定', dialog).click()
  await expect(picker.locator('img')).toHaveCount(0)
  await button('保存').click()
  await expect(card('内部文档')).toBeVisible()
  await page.reload()
  await expect(card('内部文档')).toContainText('连接器 · 1')
  await expect(card('内部文档').locator('.display-icon svg')).toBeVisible()
  await button('启用', card('内部文档')).click()
  await button('启用', dialog).click()
  await expect(card('内部文档')).toContainText('已启用')
  await snap('list')
  await button('详情', card('内部文档')).click()
  await button('测试连接', dialog).click()
  const probe = page.getByRole('dialog', { name: '测试连接' })
  await expect(probe.getByText('连接成功', { exact: false })).toBeVisible()
  await probe.locator('summary').click()
  await expect(probe.locator('code')).toHaveText('docs_search')
  await button('关闭', probe).click()
  await expect(probe).toHaveCount(0)
  await button('DSH 配置', dialog).click()
  await expect(dialog.locator('pre')).toContainText('MCP_TEAM_DOCS_TOKEN')
  await expect(dialog.locator('pre')).not.toContainText('test-only-1122')
  await button('关闭', dialog).click()
  await button('删除', card('内部文档')).click()
  await button('删除', dialog).click()
  await expect(card('内部文档')).toHaveCount(0)
  await button('插件').click()
  await expect(card('企业插件')).toBeVisible()
  await expect(button('禁用', card('企业插件'))).toHaveCount(0)
  await button('导入').click()
  await dialog.locator('input[type=file]').setInputFiles(process.argv[4])
  await button('导入', dialog).click()
  await expect(card('@test/notes')).toContainText('1.9.0')
  await button('删除', card('@test/notes')).click()
  await button('删除', dialog).click()
  await expect(card('@test/notes')).toHaveCount(0)
  await expect(card('周报助手')).toBeVisible()
  await expect(button('删除', card('周报助手'))).toHaveCount(0)
  expect(errors).toEqual([])
} catch (e) {
  await snap('error')
  throw Error(
    String(e) +
      ' ' +
      errors.join(' ') +
      ' ' +
      (await page.locator('.el-message,.state').allInnerTexts()),
  )
} finally {
  await browser.close()
}
