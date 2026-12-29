<script setup lang="ts">
import { computed, ref, nextTick } from 'vue'
import { ElDialog, ElMessage, ElInput } from 'element-plus'
import ActionButton from '@/components/actions/ActionButton.vue'
import { useCatalog, connector, write } from '../store'
import { api } from '@/api/tools/extensions'
import { blankTool, defaultIcons, nativeKey, type Tool } from '../extensions'
import { type Mcp, checkMcp, credentialKey, connectionChanged } from './mcp'
import IconPicker from '@/components/icons/IconPicker.vue'
import ConnectorSettings from '../ConnectorSettings.vue'
import NativePreview from './NativePreview.vue'
import ConfirmAction from '@/components/feedback/ConfirmAction.vue'
const props = defineProps<{ id?: string }>()
const emit = defineEmits<{ back: [] }>()
const tools = useCatalog(),
  busy = ref(false)
const current = tools.value.find((t) => t.id === props.id && t.perm === 'connectors')
const draft = ref<Tool>(current ? JSON.parse(JSON.stringify(current)) : blankTool('connectors'))
const initial = JSON.stringify(draft.value)
const submitted = ref(false),
  preview = ref(false),
  saved = ref(false)
const seen = ref(new Set<string>())
const dirty = computed(() => !saved.value && JSON.stringify(draft.value) !== initial)
function discard() {
  saved.value = true
}
defineExpose({ dirty, discard, busy })
const action = ref(''),
  prompt = ref(false)
let accept = () => {}
function replace(title: string, fn: () => void) {
  if (dirty.value) {
    action.value = title
    accept = () => {
      prompt.value = false
      fn()
    }
    prompt.value = true
  } else fn()
}
function loadData(data: Mcp, description?: string, title?: string) {
  const update = () => {
    draft.value.data = data
    if (!draft.value.name.trim()) draft.value.name = title || nativeKey(draft.value)
    if (description !== undefined && !draft.value.about) draft.value.about = description
    submitted.value = false
    seen.value.clear()
  }
  replace('替换当前配置', update)
}
const nextVersion = computed(() => {
  if (!current) return '1'
  const m = draft.value.data
  if (m?.mode !== 'mcpServer' || current.data?.mode !== 'mcpServer') return current.version
  return connectionChanged(m, current.data) ? String(BigInt(current.version) + 1n) : current.version
})
const issues = computed(() => {
  const t = draft.value,
    d = t.data
  const e: Record<string, string> = {}
  if (!t.name.trim()) e.name = '请输入显示名称'
  if (!t.about.trim()) e.about = '请填写用途说明'
  if (d?.mode !== 'mcpServer') return { ...e, key: '请检查连接器配置' }
  Object.assign(e, checkMcp(d))
  const key = nativeKey(t)
  if (current && key !== nativeKey(current)) e.key = '更新时标识必须保持为 ' + nativeKey(current)
  else if (key) {
    const conflict = tools.value.find(
      (x) =>
        x.id !== t.id &&
        x.data?.mode === 'mcpServer' &&
        credentialKey(nativeKey(x)) === credentialKey(key),
    )
    if (conflict?.builtIn)
      e.key = '该标识已由系统内置' + conflict.kind + '“' + conflict.name + '”使用'
    else if (conflict) e.key = '该标识已存在或与现有标识冲突'
  }
  return e
})
const errors = computed(() =>
  Object.fromEntries(
    Object.entries(issues.value).filter(([key]) => submitted.value || seen.value.has(key)),
  ),
)
function visited(e: FocusEvent) {
  const key = (e.target as HTMLElement)?.closest<HTMLElement>('[data-check]')?.dataset.check
  if (key) seen.value.add(key)
}
async function validate() {
  submitted.value = true
  if (!Object.keys(issues.value).length) return true
  const msg = Object.values(issues.value)[0]
  await nextTick()
  const error = document.querySelector<HTMLElement>('.extension-editor [role="alert"]')
  if (error) error.scrollIntoView({ block: 'center' })
  else ElMessage.error(msg)
  return false
}
async function inspect() {
  if (await validate()) preview.value = true
}
async function save() {
  if (props.id && !current) return emit('back')
  if (!(await validate())) return
  const t = draft.value
  t.name = t.name.trim()
  t.about = t.about.trim()
  if (t.data?.mode !== 'mcpServer' || busy.value) return
  const body = { displayName: t.name, description: t.about, icon: t.icon, ...connector(t.data) }
  busy.value = true
  const ok = await write(tools, () => api.save(t.id, t.revision, body))
  busy.value = false
  if (!ok) return
  discard()
  ElMessage.success(current ? '已保存更改' : '已新增连接器，启用后即可使用')
  emit('back')
}
</script>
<template>
  <div class="content extension-editor" @focusout="visited">
    <div class="heading">
      <div class="connector-heading">
        <h1>{{ current ? '编辑' : '新增' }}{{ draft.kind }}</h1>
        <span v-if="current" class="subtle" title="版本">
          {{ current.version }}
          <template v-if="nextVersion !== current.version">→ {{ nextVersion }}</template>
        </span>
      </div>
      <div class="button-line">
        <ActionButton label="查看配置" @click="inspect" />
        <ActionButton label="取消" @click="emit('back')" />
        <ActionButton label="保存" :busy="busy" kind="primary" @click="save" />
      </div>
    </div>
    <div class="extension-layout">
      <div class="edit-stack">
        <section class="list-panel edit-block">
          <h2 class="connector-title">基本信息</h2>
          <div class="input-block">
            <label for="extension-icon">图标</label>
            <IconPicker
              id="extension-icon"
              v-model="draft.icon"
              :fallback="defaultIcons[draft.perm]"
            />
          </div>
          <div class="input-block" data-check="name">
            <label for="ext-name" class="required">显示名称</label>
            <ElInput
              id="ext-name"
              v-model="draft.name"
              maxlength="128"
              placeholder="例如企业知识库"
              :aria-invalid="!!errors.name"
            />
            <small v-if="errors.name" role="alert">{{ errors.name }}</small>
          </div>
          <div class="input-block" data-check="about">
            <label for="ext-about" class="required">用途说明</label>
            <ElInput
              id="ext-about"
              v-model="draft.about"
              maxlength="2048"
              type="textarea"
              :rows="3"
              placeholder="说明这项扩展可以完成什么任务"
            />
            <small v-if="errors.about" role="alert">{{ errors.about }}</small>
          </div>
        </section>
      </div>
      <div class="edit-stack">
        <ConnectorSettings
          v-if="draft.data?.mode === 'mcpServer'"
          v-model:mcp="draft.data"
          :owner="draft"
          :locked="!!current"
          :errors="errors"
          @check="seen.add($event)"
          @load="loadData"
        />
      </div>
    </div>
    <ElDialog
      v-model="preview"
      title="DSH 配置"
      width="min(720px,94vw)"
      align-center
      class="panel-dialog extension-panel"
      destroy-on-close
    >
      <NativePreview :tool="draft" />
      <template #footer><ActionButton label="关闭" @click="preview = false" /></template>
    </ElDialog>
    <ConfirmAction
      v-model="prompt"
      :title="action + '？'"
      confirm-label="确定"
      impact="当前表单内容将被替换。"
      danger
      @confirm="accept()"
    ></ConfirmAction>
  </div>
</template>
