// Invoked only by the isolated dbverify + webui test. No shared credentials.
import { firefox, expect } from '../../frontend/testkit/playwright.ts'
import { expectActionButtons, expectActionGroup, expectDialogActions } from './button-layout.mjs'
import { URL } from 'node:url'
import process from 'node:process'
import { readFileSync, writeFileSync } from 'node:fs'
const url = new URL(process.argv[2])
if (url.hostname !== '127.0.0.1') throw Error('loopback required')
const browser = await firefox.launch()
try {
  const page = await browser.newPage({
    viewport: { width: 1440, height: 960 },
    locale: 'zh-CN',
    reducedMotion: 'reduce',
  })
  page.setDefaultTimeout(7000)
  // Keep every synthetic password inside this browser context. Do not touch
  // the developer's clipboard or print the value in assertion failures.
  await page.addInitScript(() => {
    Object.defineProperty(globalThis.navigator, 'clipboard', {
      value: {
        writeText: async (text) => {
          if (globalThis.blockClipboard) throw Error('Clipboard unavailable')
          globalThis.copiedText = text
        },
      },
    })
  })
  const issues = []
  page.on('pageerror', (err) => issues.push(err.message))
  page.on('response', (r) => {
    if (r.status() >= 400 && !(r.status() === 401 && r.url().endsWith('/sessions/current')))
      issues.push('HTTP ' + r.status())
  })
  const button = (name, root = page) => root.getByRole('button', { name, exact: true })
  const dialog = page.getByRole('dialog')
  async function checkCopy(label, account = 'testuser') {
    const password = dialog.getByRole('textbox', { name: label, exact: true })
    await expect(password).toBeVisible()
    const rect = await password.boundingBox()
    if (!rect) throw Error('Missing password field')
    const y = rect.y + rect.height / 2
    await page.mouse.move(rect.x + 24, y)
    await page.mouse.down()
    await page.mouse.move(rect.x + 105, y, { steps: 12 })
    await page.mouse.up()
    const selection = () => password.evaluate((el) => el.selectionEnd - el.selectionStart)
    const selected = await selection()
    expect(selected).toBeGreaterThan(0)
    expect(selected).toBeLessThan(await password.evaluate((el) => el.value.length))
    await page.evaluate(
      () =>
        new Promise((resolve) =>
          globalThis.requestAnimationFrame(() => globalThis.requestAnimationFrame(resolve)),
        ),
    )
    expect(await selection()).toBe(selected)
    // Intercept the native shortcut only in the test so secrets never reach the OS.
    await password.evaluate((el) => {
      el.addEventListener('copy', (event) => {
        globalThis.manualSelection = !event.defaultPrevented && el.selectionEnd - el.selectionStart
        event.preventDefault()
      })
    })
    await password.press('ControlOrMeta+c')
    expect(await page.evaluate(() => globalThis.manualSelection)).toBe(selected)
    await password.selectText()
    await password.press('ControlOrMeta+c')
    expect(await password.evaluate((el) => globalThis.manualSelection === el.value.length)).toBe(
      true,
    )
    await expect(button('复制通知', dialog)).toHaveCount(0)
    await button('复制', dialog).click()
    expect(
      await password.evaluate(
        (el, [type, login]) => {
          const text = globalThis.copiedText
          const limit = type === '初始密码' ? '72 小时内最多使用 3 次' : '24 小时内仅可使用 1 次'
          return (
            text.includes('账号「' + login + '」') &&
            text.includes(type + '为「' + el.value + '」') &&
            text.includes(limit) &&
            /截止到 \d{4}-\d{2}-\d{2} \d{2}:\d{2}/.test(text) &&
            text.includes('必须先设置新密码') &&
            text.includes('请勿转发')
          )
        },
        [label, account],
      ),
    ).toBe(true)
    if (label === '初始密码') {
      await page.evaluate(() => {
        globalThis.blockClipboard = true
      })
      await button('复制', dialog).click()
      const fallback = dialog.getByRole('textbox', { name: '完整通知' })
      await expect(fallback).toBeVisible()
      expect(
        await fallback.evaluate(
          (el) =>
            el.value === globalThis.copiedText &&
            el.selectionStart === 0 &&
            el.selectionEnd === el.value.length,
        ),
      ).toBe(true)
      await page.evaluate(() => {
        globalThis.blockClipboard = false
      })
    }
  }
  await page.goto(url.href)
  const remember = page.locator('.el-checkbox').filter({ hasText: '记住我' })
  await expect(remember).toBeVisible()
  for (const width of [390, 1440]) {
    await page.setViewportSize({ width, height: 960 })
    const check = await remember.locator('.el-checkbox__inner').boundingBox()
    const label = await remember.locator('.el-checkbox__label').boundingBox()
    expect(label.x).toBeGreaterThanOrEqual(check.x + check.width)
    expect(Math.abs(check.y + check.height / 2 - label.y - label.height / 2)).toBeLessThan(2)
  }
  if (process.env.DSH_SNAPSHOT)
    await page.locator('main.access form').screenshot({ path: '../.local/login-card.png' })
  await page.getByLabel('登录账号', { exact: true }).fill('admin')
  await page.getByLabel('密码', { exact: true }).fill(readFileSync(0, 'utf8'))
  await page.getByText('记住我', { exact: true }).click()
  await expect(page.getByRole('checkbox', { name: '记住我' })).toBeChecked()
  await button('登录').click()
  await page.getByLabel('新密码', { exact: true }).fill('BrowserTest82')
  await page.getByLabel('确认密码', { exact: true }).fill('BrowserTest82')
  await button('保存').click()
  await expect(page.getByRole('heading', { name: '账号管理' })).toBeVisible()
  await page.reload()
  await expect(page.getByText('admin', { exact: true })).toBeVisible()
  await expectActionGroup(page.locator('.heading .actions button'), [
    '登录设置',
    '邮件设置',
    '新增',
  ])
  await expectActionGroup(page.locator('form[role="search"] .action'), ['查询', '重置'])
  const table = page.getByRole('table', { name: '账号列表' })
  const headers = table.getByRole('columnheader')
  const fixed = ['姓名', '登录账号', '账号状态', '操作']
  const options = ['邮箱', '角色', '在线情况', '创建时间', '最近登录时间']
  const all = [...fixed.slice(0, 2), ...options, ...fixed.slice(2)]
  await expect(headers).toHaveText(all)
  await expect(table.getByRole('cell').nth(all.indexOf('邮箱'))).toHaveText('未绑定')
  await expect(table.getByRole('cell').nth(all.indexOf('创建时间'))).toHaveText(
    /\d{4}-\d{2}-\d{2} \d{2}:\d{2}/,
  )
  const metrics = [
    [/^账号总数/, 'rgb(49, 101, 245)'],
    [/^已启用/, 'rgb(8, 118, 83)'],
    [/^已禁用/, 'rgb(197, 46, 60)'],
    [/^当前在线/, 'rgb(139, 105, 238)'],
  ]
  for (const [name, color] of metrics) {
    const card = page.getByRole('button', { name })
    await expect(card.locator('span')).toHaveCSS('color', color)
    await expect(card.locator('span svg')).toHaveCSS('stroke', color)
    await expect(card.locator('svg path[stroke="currentColor"]')).toHaveCSS('stroke', color)
    await expect(card.locator('strong')).toHaveCSS('color', 'rgb(24, 34, 57)')
  }
  if (process.env.DSH_SNAPSHOT)
    await page.locator('.metrics').screenshot({ path: '../.local/account-metrics.png' })
  const onlineCard = page.getByRole('button', { name: /^当前在线/ })
  await onlineCard.click()
  await expect(onlineCard).toHaveAttribute('aria-pressed', 'true')
  await expect(onlineCard.locator('span')).toHaveCSS('color', 'rgb(139, 105, 238)')
  await page.getByRole('button', { name: /^账号总数/ }).click()
  await expect(onlineCard).toHaveAttribute('aria-pressed', 'false')
  await expect(table.getByText('admin', { exact: true })).toBeVisible()
  await expect(page.getByRole('button', { name: /使用帮助|全屏/ })).toHaveCount(0)
  await button('创建时间', table).click()
  await expect(headers.nth(all.indexOf('创建时间'))).toHaveAttribute('aria-sort', 'ascending')
  const picker = button('列设置')
  await picker.click()
  const choices = page.getByRole('group', { name: '显示列' })
  await expect(choices).toBeVisible()
  await expect(picker).toHaveAttribute('aria-expanded', 'true')
  await expect(button('重置', page.locator('.el-popover').filter({ has: choices }))).toBeFocused()
  await expect(page.getByRole('tooltip').filter({ hasText: /^列设置$/ })).toHaveCount(0)
  if (process.env.DSH_SNAPSHOT)
    await page.screenshot({ path: '../.local/account-columns.png', animations: 'disabled' })
  for (const name of options) {
    await choices.getByText(name, { exact: true }).click()
  }
  await expect(headers).toHaveText(fixed)
  await expect(table.getByRole('cell')).toHaveCount(fixed.length)
  await page.reload()
  await expect(headers).toHaveText(fixed)
  await picker.click()
  await button('重置', page.locator('.el-popover').filter({ has: choices })).click()
  await expect(headers).toHaveText(all)
  await page.keyboard.press('Escape')
  await expect(choices).toBeHidden()
  await button('登录设置').click()
  await expect(button('30 天')).toHaveAttribute('aria-pressed', 'true')
  await expectActionGroup(page.locator('form footer .action'), ['取消', '保存'])
  if (process.env.DSH_SNAPSHOT) await page.screenshot({ path: '../.local/settings-login.png' })
  await button('自定义').click()
  const customDays = page.getByLabel('自定义天数')
  await customDays.fill('1e2')
  await customDays.blur()
  await expect(page.getByRole('alert').filter({ hasText: '整数天数' })).toBeVisible()
  await customDays.fill('16')
  await button('邮件设置').click()
  await expectDialogActions(dialog, ['继续编辑', '放弃更改'])
  await button('继续编辑', dialog).click()
  await expect(customDays).toHaveValue('16')
  await button('保存').click()
  await expect(page.getByText(/当前生效.*16 天/)).toBeVisible()
  await page.reload()
  await expect(page.getByLabel('自定义天数')).toHaveValue('16')
  await button('邮件设置').click()
  const smtpPort = page.locator('#smtp-port')
  await expect(smtpPort).toHaveValue('')
  await page.locator('#smtp-host').fill('smtp.example.org')
  await page.locator('#sender').fill('test@example.org')
  await page.locator('#smtp-user').fill('test-user')
  await page.locator('#smtp-password').fill('BrowserTest83')
  await expect(page.getByLabel('服务地址')).toHaveCount(0)
  await expect(smtpPort).toHaveValue('')
  await button('保存').click()
  await expect(page.getByRole('alert').filter({ hasText: '请输入 SMTP 端口' })).toBeVisible()
  await smtpPort.fill('2525')
  await button('保存').click()
  await expect(page.locator('#smtp-password')).toHaveValue('')
  await page.reload()
  await expect(page.locator('#smtp-host')).toHaveValue('smtp.example.org')
  await expect(smtpPort).toHaveValue('2525')
  await smtpPort.clear()
  await button('取消').click()
  await expect(smtpPort).toHaveValue('2525')
  await expect(page.locator('#smtp-password')).toHaveValue('')
  if (process.env.DSH_SNAPSHOT) await page.screenshot({ path: '../.local/settings-mail.png' })
  for (const width of [320, 390, 1440]) {
    await page.setViewportSize({ width, height: 844 })
    await expectActionButtons(button('测试发送'), ['测试发送'])
    await expectActionGroup(page.locator('form footer .actions button'), ['取消', '保存'])
    expect(
      await page.evaluate(
        () => globalThis.document.documentElement.scrollWidth <= globalThis.innerWidth,
      ),
    ).toBe(true)
  }
  await page.setViewportSize({ width: 1440, height: 960 })
  await page.getByRole('link', { name: '账号管理' }).click()
  const adminSwitch = page.getByRole('switch', { name: 'admin', exact: true })
  await expect(adminSwitch).toBeChecked()
  await expect(adminSwitch).toBeDisabled()
  const protectedStatus = page.getByLabel('admin，不能禁用最后一名有效管理员')
  await protectedStatus.hover()
  await expect(
    page.getByRole('tooltip').filter({ hasText: '不能禁用最后一名有效管理员' }),
  ).toBeVisible()
  await protectedStatus.click()
  await protectedStatus.press('Space')
  await expect(dialog).toHaveCount(0)
  await expect(button('删除 admin')).toBeDisabled()
  await button('编辑 admin').click()
  await expectDialogActions(dialog, ['取消', '保存'])
  await expect(dialog.getByRole('combobox')).toBeDisabled()
  await expect(dialog.getByLabel('姓名', { exact: true })).toBeEnabled()
  await button('取消', dialog).click()
  await expect(dialog).toHaveCount(0)
  await page.locator('button.profile').click()
  await page.getByRole('menuitem', { name: '修改密码' }).click()
  const next = dialog.getByLabel('新密码', { exact: true })
  const confirm = dialog.getByLabel('确认密码', { exact: true })
  const mismatch = dialog.getByText('两次输入的密码不一致')
  await next.fill('Example17')
  await confirm.fill('Example18')
  await confirm.blur()
  await expect(mismatch).toBeVisible()
  await confirm.fill('Example17')
  await expect(mismatch).toHaveCount(0)
  await next.fill('Example19')
  await next.press('Enter')
  await expect(mismatch).toBeVisible()
  await button('取消', dialog).click()
  await expect(dialog).toHaveCount(0)
  await page.locator('button.profile').click()
  await page.getByRole('menuitem', { name: '修改密码' }).click()
  await expect(mismatch).toHaveCount(0)
  await next.fill('Example17')
  await confirm.fill('Example18')
  await expect(mismatch).toHaveCount(0)
  await confirm.press('Enter')
  await expect(mismatch).toBeVisible()
  await expect(confirm).toBeFocused()
  await button('取消', dialog).click()
  await expect(dialog).toHaveCount(0)
  await button('新增').click()
  await dialog.getByLabel('登录账号', { exact: true }).fill('testuser')
  await dialog.getByLabel('姓名', { exact: true }).fill('测试用户')
  await button('新增', dialog).click()
  await checkCopy('初始密码')
  await button('关闭', dialog).click()
  await expect(dialog).toHaveCount(0)
  if (process.env.DSH_SNAPSHOT) await page.screenshot({ path: '../.local/accounts.png' })
  const roles = page
    .getByRole('table', { name: '账号列表' })
    .getByRole('cell', { name: /^(管理员|普通用户)$/ })
  await expect(roles).toHaveCount(2)
  await expect(roles.locator('svg,img,[role="img"]')).toHaveCount(0)
  expect(
    await roles.evaluateAll(
      (cells) =>
        new Set(
          cells.map((cell) => {
            const style = globalThis.getComputedStyle(cell)
            return [style.color, style.fontWeight, style.textAlign, style.paddingLeft].join('/')
          }),
        ).size,
    ),
  ).toBe(1)
  await button('编辑 testuser').click()
  await dialog.getByLabel('姓名', { exact: true }).fill('新姓名')
  await button('保存', dialog).click()
  await expect(page.getByText('新姓名', { exact: true })).toBeVisible()
  const input = page.getByPlaceholder('搜索姓名、登录账号或邮箱')
  await input.fill('nothing-here')
  await input.blur()
  await expect(page.getByText('没有符合条件的结果')).toBeVisible()
  await button('登录设置').click()
  await expect(page.getByLabel('自定义天数')).toHaveValue('16')
  await page.goBack()
  await expect(input).toHaveValue('nothing-here')
  await expect(page.getByText('没有符合条件的结果')).toBeVisible()
  await button('重置').click()
  await button('重置密码 testuser').click()
  await expectDialogActions(dialog, ['取消', '重置密码'])
  await button('重置密码', dialog).click()
  await expect(dialog.getByText(/未发送邮件/)).toBeVisible()
  await expectDialogActions(dialog, ['关闭', '复制'])
  await checkCopy('一次性密码')
  await button('关闭', dialog).click()
  await expect(dialog).toHaveCount(0)
  const toggle = page.getByRole('row').filter({ hasText: 'testuser' }).getByRole('switch')
  await toggle.locator('..').click()
  await button('禁用', dialog).click()
  await expect(toggle).not.toBeChecked()
  await toggle.locator('..').click()
  await button('启用', dialog).click()
  await expect(toggle).toBeChecked()
  await button('详情 testuser').click()
  await expectDialogActions(dialog, ['关闭', '编辑'])
  await button('撤销登录', dialog).click()
  await button('撤销登录', dialog).click()
  await expect(dialog).toHaveCount(0)
  await button('删除 testuser').click()
  await button('永久删除', dialog).click()
  await expect(dialog).toHaveCount(0)
  await expect(page.getByText('testuser', { exact: true })).toHaveCount(0)
  await page.setViewportSize({ width: 390, height: 844 })
  await expect(page.getByText('admin', { exact: true })).toBeVisible()
  await expect(page.locator('article').getByRole('switch', { name: 'admin' })).toBeDisabled()
  await expect(page.locator('article')).toContainText('创建时间')
  await picker.click()
  await choices.getByText('创建时间', { exact: true }).click()
  await expect(page.locator('article')).not.toContainText('创建时间')
  await choices.getByText('创建时间', { exact: true }).click()
  await picker.click()
  await expect(choices).toBeHidden()
  if (process.env.DSH_SNAPSHOT) await page.screenshot({ path: '../.local/accounts-mobile.png' })
  expect(
    await page.evaluate(
      () => globalThis.document.documentElement.scrollWidth <= globalThis.innerWidth,
    ),
  ).toBe(true)
  await page.setViewportSize({ width: 1440, height: 960 })
  await button('新增').click()
  await dialog.getByLabel('登录账号', { exact: true }).fill('otheradmin')
  await dialog.getByLabel('姓名', { exact: true }).fill('第二位管理员')
  await dialog.getByText('普通用户', { exact: true }).click()
  await page.getByRole('option', { name: '管理员', exact: true }).click()
  await button('新增', dialog).click()
  const initial = await dialog.getByRole('textbox', { name: '初始密码', exact: true }).inputValue()
  await button('关闭', dialog).click()
  await expect(button('删除 otheradmin')).toBeEnabled()
  await expect(button('删除 admin')).toBeDisabled()

  const second = await browser.newPage({ locale: 'zh-CN', reducedMotion: 'reduce' })
  second.setDefaultTimeout(7000)
  second.on('pageerror', (err) => issues.push(err.message))
  await second.goto(url.href)
  await second.getByLabel('登录账号', { exact: true }).fill('otheradmin')
  await second.getByLabel('密码', { exact: true }).fill(initial)
  await button('登录', second).click()
  await second.getByLabel('新密码', { exact: true }).fill('OtherAdmin72')
  await second.getByLabel('确认密码', { exact: true }).fill('OtherAdmin72')
  await button('保存', second).click()
  await expect(button('删除 admin', second)).toBeEnabled()
  const ownDelete = button('删除 otheradmin', second)
  await expect(ownDelete).toBeDisabled()
  await expect(second.getByRole('row').filter({ hasText: 'otheradmin' })).toContainText('本人')
  await ownDelete.hover()
  await expect(
    second.getByRole('tooltip').filter({ hasText: '不能删除当前登录账号，请由其他管理员操作' }),
  ).toBeVisible()
  await ownDelete.press('Enter')
  await expect(second.getByRole('dialog')).toHaveCount(0)
  await page.reload()
  await expect(button('删除 admin')).toBeDisabled()
  await expect(button('删除 otheradmin')).toBeEnabled()
  await button('删除 otheradmin').click()
  await button('永久删除', dialog).click()
  await expect(button('删除 otheradmin')).toHaveCount(0)
  await expect(button('删除 admin')).toHaveAttribute(
    'aria-description',
    '不能删除最后一名有效管理员',
  )
  await second.reload()
  await expect(second.getByRole('heading', { name: '登录管理控制台' })).toBeVisible()
  await second.close()
  const latestCode = () => readFileSync(process.env.DSH_TEST_CODE_FILE, 'utf8')
  const openProfile = async (target) => {
    await target.locator('button.profile').click()
    await expect(target.getByRole('menuitem', { name: '验证邮箱' })).toHaveCount(0)
    await target.getByRole('menuitem', { name: '个人信息' }).click()
    await expect(target.getByRole('dialog', { name: '个人信息' })).toBeVisible()
  }
  await openProfile(page)
  const emailField = dialog.getByLabel('邮箱', { exact: true })
  const codeField = dialog.getByLabel('验证码', { exact: true })
  const nameField = dialog.getByLabel('姓名', { exact: true })
  await expect(emailField).toHaveValue('')
  await expect(codeField).toHaveCount(0)
  await expect(button('发送验证码', dialog)).toHaveCount(0)
  await nameField.fill('  ')
  await nameField.blur()
  await expect(dialog.getByRole('alert')).toContainText('姓名')
  await nameField.fill('林晓雨')
  await button('保存', dialog).click()
  await expect(dialog).toHaveCount(0)
  await expect(page.locator('button.profile')).toContainText('林晓雨')
  await expect(table.getByText('林晓雨', { exact: true })).toBeVisible()
  await openProfile(page)
  await expect(nameField).toHaveValue('林晓雨')
  await emailField.fill('primary@example.org')
  await expect(codeField).toHaveCount(0)
  await expect(dialog.getByLabel('当前密码')).toHaveCount(0)
  await button('保存', dialog).click()
  await expect(dialog.getByRole('alert')).toContainText('请先验证新邮箱')
  await button('发送验证码', dialog).click()
  await expect(dialog.getByText(/验证码已发送/)).toBeVisible()
  await expect(dialog.getByRole('button', { name: /秒后重发/ })).toBeDisabled()
  await expect(codeField).toBeFocused()
  await codeField.fill(latestCode())
  await emailField.fill('')
  await expect(codeField).toHaveCount(0)
  await expect(dialog.getByLabel('当前密码')).toHaveCount(0)
  await emailField.fill('primary@example.org')
  await expect(codeField).toHaveValue('')
  await codeField.fill(latestCode())
  await dialog.getByLabel('当前密码', { exact: true }).fill('BrowserTest82')
  await button('保存', dialog).click()
  await expect(dialog).toHaveCount(0)
  await openProfile(page)
  await expect(emailField).toHaveValue('primary@example.org')
  await expect(dialog.getByText('已验证', { exact: true })).toBeVisible()
  await expect(button('发送验证码', dialog)).toHaveCount(0)
  if (process.env.DSH_SNAPSHOT) await dialog.screenshot({ path: '../.local/profile-verified.png' })
  await emailField.fill('PRIMARY@example.org')
  await expect(button('发送验证码', dialog)).toHaveCount(0)
  await emailField.fill('other@example.org')
  await expect(button('发送验证码', dialog)).toBeVisible()
  await expect(codeField).toHaveCount(0)
  if (process.env.DSH_SNAPSHOT) await dialog.screenshot({ path: '../.local/profile-edit.png' })
  await button('发送验证码', dialog).click()
  await expect(codeField).toBeVisible()
  if (process.env.DSH_SNAPSHOT) await dialog.screenshot({ path: '../.local/profile-code.png' })
  await button('取消', dialog).click()
  await expect(dialog).toHaveCount(0)
  await openProfile(page)
  await expect(emailField).toHaveValue('primary@example.org')
  await expect(codeField).toHaveCount(0)
  await emailField.fill('')
  await expect(dialog.getByText(/原邮箱保持不变/)).toBeVisible()
  await nameField.fill('林晓')
  await button('保存', dialog).click()
  await expect(dialog).toHaveCount(0)
  await expect(page.locator('button.profile')).toContainText('林晓')
  await expect(table.getByText('primary@example.org', { exact: true })).toBeVisible()
  await button('新增').click()
  const previousMail = latestCode()
  await dialog.getByLabel('登录账号', { exact: true }).fill('mailuser')
  await dialog.getByLabel('姓名', { exact: true }).fill('邮件用户')
  await emailField.fill(' PRIMARY@example.org ')
  await expect(dialog.getByRole('alert')).toContainText('邮箱已被占用')
  await expect(button('新增', dialog)).toBeDisabled()
  await emailField.fill('created@example.org')
  await expect(dialog.getByRole('alert')).toHaveCount(0)
  await dialog.getByText('普通用户', { exact: true }).click()
  await page.getByRole('option', { name: '管理员', exact: true }).click()
  await button('新增', dialog).click()
  await expect(dialog.getByText(/已发送邮箱验证码|未能发送验证邮件/)).toHaveCount(0)
  const initialPassword = await dialog
    .getByRole('textbox', { name: '初始密码', exact: true })
    .inputValue()
  expect(latestCode() === previousMail).toBe(true)
  await button('关闭', dialog).click()
  const mailRow = table.getByRole('row').filter({ hasText: 'mailuser' })
  await expect(mailRow).toContainText('created@example.org')
  await expect(mailRow).toContainText('待验证')
  let sentRequests = 0
  page.on('request', (r) => {
    if (r.url().endsWith('/profile/email-codes')) sentRequests++
  })
  await openProfile(page)
  await emailField.fill(' CREATED@Example.org ')
  await expect(dialog.getByRole('alert')).toContainText('该邮箱已被占用，请更换邮箱')
  await expect(emailField).toBeFocused()
  await expect(button('保存', dialog)).toBeDisabled()
  await expect(button('发送验证码', dialog)).toBeDisabled()
  await expect(codeField).toHaveCount(0)
  if (process.env.DSH_SNAPSHOT) await dialog.screenshot({ path: '../.local/profile-duplicate.png' })
  await emailField.fill('available@example.org')
  await expect(dialog.getByRole('alert')).toHaveCount(0)
  await emailField.fill('created@example.org')
  // Click immediately, without waiting for the input debounce.
  await button('发送验证码', dialog).click()
  await expect(dialog.getByRole('alert')).toContainText('邮箱已被占用')
  await expect(button('发送验证码', dialog)).toBeDisabled()
  expect(sentRequests).toBe(0)
  expect(latestCode() === previousMail).toBe(true)
  await button('取消', dialog).click()
  await expect(dialog).toHaveCount(0)
  await button('详情 mailuser').click()
  await expect(dialog.getByText('待验证邮箱')).toBeVisible()
  await expect(button('重发邮件', dialog)).toHaveCount(0)
  await button('关闭', dialog).click()
  await expect(dialog).toHaveCount(0)
  await input.fill('ATED@EXAMPLE')
  await input.blur()
  await expect(table.getByRole('row')).toHaveCount(2)
  await expect(mailRow).toBeVisible()
  await input.fill('PRIMARY@example.org')
  await input.press('Enter')
  await expect(table.getByText('primary@example.org', { exact: true })).toBeVisible()
  await expect(mailRow).toHaveCount(0)
  await button('重置').click()
  await expect(mailRow).toBeVisible()
  if (process.env.DSH_SNAPSHOT) await page.screenshot({ path: '../.local/accounts-email.png' })
  await page.setViewportSize({ width: 390, height: 844 })
  const mobileRow = page.locator('article').filter({ hasText: 'mailuser' })
  await expect(mobileRow).toContainText('created@example.org')
  await expect(mobileRow).toContainText('待验证')
  await picker.click()
  await choices.getByText('邮箱', { exact: true }).click()
  await expect(mobileRow).not.toContainText('created@example.org')
  await choices.getByText('邮箱', { exact: true }).click()
  await picker.click()
  await page.setViewportSize({ width: 1440, height: 960 })
  const home = await browser.newPage({
    locale: 'zh-CN',
    viewport: { width: 390, height: 844 },
    reducedMotion: 'reduce',
  })
  home.setDefaultTimeout(7000)
  home.on('pageerror', (err) => issues.push(err.message))
  await home.goto(url.origin)
  await expect(button('忘记密码', home)).toBeVisible()
  await expect(button('首次设密', home)).toHaveCount(0)
  await button('忘记密码', home).click()
  async function checkUnverified() {
    const address = home.getByLabel('邮箱', { exact: true })
    await address.fill('created@example.org')
    await button('获取验证码', home).click()
    await expect(home.getByRole('alert')).toContainText('邮箱未验证，无法发送验证码')
    await expect(button('获取验证码', home)).toBeEnabled()
    await expect(home.getByText(/验证码已发送|秒后重发/)).toHaveCount(0)
    if (process.env.DSH_SNAPSHOT)
      await home.screenshot({ path: '../.local/recovery-unverified.png' })
    await address.fill('other@example.org')
    await expect(home.getByRole('alert')).toHaveCount(0)
  }
  await checkUnverified()
  await button('返回首页', home).click()
  await home.goto(url.href)
  await button('忘记密码', home).click()
  await checkUnverified()
  await button('返回登录', home).click()
  await home.getByLabel('登录账号', { exact: true }).fill('mailuser')
  await expect(button('首次设密', home)).toHaveCount(0)
  await home.getByLabel('密码', { exact: true }).fill(initialPassword)
  await button('登录', home).click()
  await home.getByLabel('新密码', { exact: true }).fill('CreatedUser82')
  await home.getByLabel('确认密码', { exact: true }).fill('CreatedUser82')
  await button('保存', home).click()
  await openProfile(home)
  const verify = home.getByRole('dialog')
  await expect(verify.getByText(/邮箱待验证/)).toBeVisible()
  await expect(verify.getByLabel('邮箱', { exact: true })).toHaveValue('created@example.org')
  await expect(verify.getByLabel('验证码', { exact: true })).toHaveCount(0)
  await expect(verify.getByLabel('当前密码')).toHaveCount(0)
  expect(
    await home.evaluate(
      () => globalThis.document.documentElement.scrollWidth <= globalThis.innerWidth,
    ),
  ).toBe(true)
  if (process.env.DSH_SNAPSHOT) await home.screenshot({ path: '../.local/email-verify.png' })
  await verify.getByLabel('邮箱', { exact: true }).fill('created@example.org')
  expect(latestCode() === previousMail).toBe(true)
  await button('发送验证码', verify).click()
  await expect(verify.getByText(/验证码已发送/)).toBeVisible()
  await verify.getByLabel('验证码', { exact: true }).fill(latestCode())
  await expect(verify.getByLabel('当前密码')).toHaveCount(0)
  await button('保存', verify).click()
  await expect(verify).toHaveCount(0)
  await openProfile(home)
  await expect(verify.getByText('已验证', { exact: true })).toBeVisible()
  await expect(verify.getByLabel('邮箱', { exact: true })).toHaveValue('created@example.org')
  await home.close()
  await button('刷新').click()
  await expect(mailRow).toContainText('created@example.org')
  await expect(mailRow).not.toContainText('待验证')
  await button('重置密码 mailuser').click()
  await button('重置密码', dialog).click()
  await expect(dialog.getByText(/已发送至已验证邮箱/)).toBeVisible()
  const temporary = dialog.getByRole('textbox', { name: '一次性密码', exact: true })
  expect((await temporary.inputValue()) === latestCode()).toBe(true)
  await checkCopy('一次性密码', 'mailuser')
  await button('关闭', dialog).click()
  await expect(dialog).toHaveCount(0)
  writeFileSync(process.env.DSH_TEST_CODE_FILE + '.fail', '')
  await button('重置密码 mailuser').click()
  await button('重置密码', dialog).click()
  await expect(dialog.getByText(/邮件发送失败，密码已重置/)).toBeVisible()
  expect((await temporary.inputValue()) !== latestCode()).toBe(true)
  await checkCopy('一次性密码', 'mailuser')
  await button('关闭', dialog).click()
  await expect(dialog).toHaveCount(0)
  await page.locator('button.profile').click()
  await page.getByRole('menuitem', { name: '退出登录' }).click()
  await button('忘记密码').click()
  await page.getByLabel('邮箱', { exact: true }).fill('primary@example.org')
  await button('获取验证码').click()
  await expect(page.getByText(/验证码已发送/)).toBeVisible()
  await expect(page.getByRole('button', { name: /秒后重发/ })).toBeDisabled()
  if (process.env.DSH_SNAPSHOT) await page.screenshot({ path: '../.local/email-reset.png' })
  await page.getByLabel('验证码', { exact: true }).fill(latestCode())
  await page.getByLabel('新密码', { exact: true }).fill('ChangedAdmin83')
  await page.getByLabel('确认密码', { exact: true }).fill('ChangedAdmin83')
  await button('保存').click()
  await expect(page.getByText(/密码已设置/)).toBeVisible()
  await page.getByLabel('登录账号', { exact: true }).fill('admin')
  await page.getByLabel('密码', { exact: true }).fill('ChangedAdmin83')
  await button('登录').click()
  await expect(button('详情 mailuser')).toBeVisible()
  expect(issues).toEqual([])
} finally {
  await browser.close()
}
