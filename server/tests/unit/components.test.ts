import FeaturePage from '@/app/FeaturePage.vue'
import PageBoundary from '@/app/PageBoundary.vue'
import ListPanel from '@/components/data/ListPanel.vue'
import { ElInput, ElSelect } from 'element-plus'
import { h } from 'vue'
import { flushPromises } from '@vue/test-utils'
import { it, expect, vi, beforeEach } from 'vitest'
import { mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import zh from '@/locales/zh-CN'
import FilterBar from '@/components/forms/FilterBar.vue'
import EmailPasswordForm from '@/components/forms/EmailPasswordForm.vue'
import StatusText from '@/components/data/StatusText.vue'
import RowActions from '@/components/actions/RowActions.vue'
import FormDialog from '@/components/forms/FormDialog.vue'
import IconPicker from '@/components/icons/IconPicker.vue'
import type { Preset } from '@/components/icons/catalog'
import { Eye } from 'lucide-vue-next'
import { nextTick } from 'vue'

const global = {
  plugins: [createI18n({ legacy: false, locale: 'zh-CN', messages: { 'zh-CN': zh } })],
}
beforeEach(() => {
  vi.stubGlobal('matchMedia', () => ({
    matches: false,
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
  }))
  vi.stubGlobal(
    'ResizeObserver',
    class {
      observe() {}
      unobserve() {}
      disconnect() {}
    },
  )
})
it('starts a resend countdown only when recovery delivery is confirmed for this address', async () => {
  const sendCode = vi.fn()
  const form = mount(EmailPasswordForm, {
    props: { sendCode, savePassword: vi.fn(), back: '返回登录' },
  })
  const email = form.get('input[type="email"]')
  const send = () => form.get('.code-field button')
  await email.setValue('pending@example.org')
  for (const [deliveryStatus, text] of [
    ['unverified', '邮箱未验证，无法发送验证码'],
    ['unavailable', '无法用于找回密码'],
    ['limited', '未重复发送'],
    ['locked', '未发送新验证码'],
    ['failed', '验证码发送失败'],
    [undefined, '无法确认'],
  ] as const) {
    sendCode.mockResolvedValueOnce({ ok: true, deliveryStatus })
    await send().trigger('click')
    await flushPromises()
    expect(form.get('[role="alert"]').text()).toContain(text)
    expect(form.find('[role="status"]').exists()).toBe(false)
    expect(send().attributes('disabled')).toBeUndefined()
  }
  sendCode.mockResolvedValueOnce({ ok: true, deliveryStatus: 'sent' })
  await send().trigger('click')
  await flushPromises()
  expect(form.find('[role="alert"]').exists()).toBe(false)
  expect(form.get('[role="status"]').text()).toContain('验证码已发送')
  expect(send().attributes('disabled')).toBeDefined()
  await email.setValue('other@example.org')
  expect(form.find('[role="status"]').exists()).toBe(false)
  expect(send().attributes('disabled')).toBeUndefined()
  form.unmount()
})
it('only changed search terms query on blur, reset stays separate', async () => {
  const wrapper = mount(FilterBar, {
    props: { placeholder: '搜索', modelValue: '' },
    global,
  })
  await wrapper.get('input').trigger('blur')
  expect(wrapper.emitted('query')).toBeUndefined()
  await wrapper.setProps({ modelValue: ' hello ' })
  await wrapper.get('input').trigger('blur')
  await wrapper.get('input').trigger('blur')
  expect(wrapper.emitted('query')).toEqual([['hello']])
  await wrapper.get('form').trigger('submit')
  expect(wrapper.emitted('query')).toHaveLength(2)
  await wrapper.findAll('button').at(-1)?.trigger('click')
  expect(wrapper.emitted('reset')).toHaveLength(1)
  wrapper.unmount()
})
it('requests a change but waits for its parent to approve', async () => {
  const wrapper = mount(StatusText, {
    props: { enabled: true, subject: '示例' },
    global,
  })
  await wrapper.get('.el-switch').trigger('click')
  expect(wrapper.emitted('request')).toEqual([[false]])
  expect(wrapper.text()).toContain('已启用')
  await wrapper.setProps({ enabled: false })
  expect(wrapper.text()).toContain('已禁用')
  wrapper.unmount()
})
it('blocks disabled actions and keeps their positions', async () => {
  const wrapper = mount(RowActions, {
    props: {
      subject: '示例',
      items: [{ key: 'view', label: '查看', icon: Eye, disabledReason: '受限' }],
    },
    global,
  })
  const button = wrapper.get('button')
  expect(button.attributes('aria-label')).toBe('查看 示例')
  await button.trigger('click')
  expect(wrapper.emitted('action')).toBeUndefined()
  wrapper.unmount()
})
it('keeps each icon draft local until its own confirmation', async () => {
  const fallback: Preset = { type: 'preset', name: 'mail', color: 'sky' }
  const form = mount(
    {
      render: () => [
        h(IconPicker, { id: 'first-icon', fallback }),
        h(IconPicker, { id: 'second-icon', fallback }),
      ],
    },
    { global: { ...global, stubs: { teleport: true } } },
  )
  const [first, second] = form.findAllComponents(IconPicker)
  await form.get('#first-icon').trigger('click')
  await nextTick()
  await form.get('[aria-label="知识库"]').trigger('click')
  await form.get('[aria-label="紫色"]').trigger('click')
  expect(first!.emitted('update:modelValue')).toBeUndefined()
  await form.get('.el-dialog__footer .el-button--primary.action').trigger('click')
  expect(first!.emitted('update:modelValue')).toEqual([
    [{ type: 'preset', name: 'library', color: 'violet' }],
  ])
  expect(second!.emitted('update:modelValue')).toBeUndefined()
  expect(fallback).toEqual({ type: 'preset', name: 'mail', color: 'sky' })
  form.unmount()
})

it('prevents duplicate confirmations while busy', async () => {
  const wrapper = mount(FormDialog, {
    props: { modelValue: true, title: '示例', busy: true },
    global,
  })
  await nextTick()
  const buttons = wrapper.findAll('.el-dialog__footer button')
  expect(buttons).toHaveLength(2)
  for (const button of buttons) expect(button.attributes('disabled')).toBeDefined()
  wrapper.unmount()
})

it('isolates a failed module and retries without recreating the shell', async () => {
  const load = vi
    .fn()
    .mockRejectedValueOnce(new Error('test feature unavailable'))
    .mockResolvedValue({ default: { template: '<p>可用</p>' } })
  const wrapper = mount(PageBoundary, {
    global,
    slots: { default: () => h(FeaturePage, { load }) },
  })
  await flushPromises()
  expect(wrapper.text()).toContain('加载失败')
  await wrapper.get('button').trigger('click')
  await flushPromises()
  expect(wrapper.text()).toContain('可用')
  wrapper.unmount()
})

it('does not repeat an old search value when clearing', async () => {
  const wrapper = mount(FilterBar, {
    props: { placeholder: '搜索', modelValue: 'old' },
    global,
  })
  wrapper.getComponent(ElInput).vm.$emit('clear')
  expect(wrapper.emitted('query')).toEqual([['']])
  wrapper.unmount()
})

it('emits page size and resets the page when a manual size is selected', async () => {
  const wrapper = mount(ListPanel, {
    props: { total: 250, page: 3, size: 8 },
    global,
  })
  wrapper.getComponent(ElSelect).vm.$emit('change', 20)
  await nextTick()
  expect(wrapper.emitted('update:page')).toContainEqual([1])
  expect(wrapper.emitted('update:size')).toContainEqual([20])
  wrapper.unmount()
})
