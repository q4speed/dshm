<script setup lang="ts">
import { computed, ref, nextTick, onBeforeUnmount, watch } from 'vue'
import {
  ElMessage,
  ElInput,
  ElTooltip,
  ElCheckbox,
  ElSwitch,
  ElSelect,
  ElOption,
  ElPagination,
} from 'element-plus'
import { ChevronRight, ChevronDown, Trash2, CircleHelp } from 'lucide-vue-next'
import { failure } from '@/api/models/providers'
import { comparable, type ModelProbe } from './providerData'
import ModelPicker from './ModelPicker.vue'
import ModelTestRow from './ModelTestRow.vue'
import IconButton from '@/components/actions/IconButton.vue'
import ActionButton from '@/components/actions/ActionButton.vue'
import ConfirmAction from '@/components/feedback/ConfirmAction.vue'
import {
  catalog,
  duplicateModelIds,
  capacityText,
  clone,
  inputs,
  levels,
  rowError,
  type Provider,
  type Row,
} from './profiles'
const props = defineProps<{
  provider: Provider
  probe: ModelProbe
  testDisabled: string
  testRevision: number
}>()
const p = computed(() => props.provider)
const custom = computed(() => p.value.kind === 'custom')
const items = computed(() => p.value.models)
const defaults = computed(() => catalog(p.value.id)?.models ?? [])
const modified = computed(
  () =>
    !custom.value &&
    (items.value.length > 0 || !!p.value.providerId) &&
    comparable(items.value) !== comparable(defaults.value),
)
const restoreImpact = computed(() => {
  const ids = new Set(defaults.value.map((m) => m.id))
  const previous = new Map(items.value.map((m) => [m.id, m]))
  const removed = items.value.filter((m) => !ids.has(m.id)).map((m) => m.id)
  const enabled = defaults.value.filter((m) => previous.get(m.id)?.disabled).map((m) => m.id)
  const added = defaults.value.filter((m) => !previous.has(m.id)).map((m) => m.id)
  return [
    '恢复默认模型列表和参数，保存后生效。',
    added.length ? '新增 ' + added.join('、') : '',
    removed.length ? '移除 ' + removed.join('、') : '',
    enabled.length ? '重新启用 ' + enabled.join('、') : '',
  ]
    .filter(Boolean)
    .join(' ')
})
const expanded = ref(true),
  selected = ref(-1),
  touched = ref(false),
  resetting = ref(false)
const page = ref(1),
  pageSize = 10
const pageRows = computed(() => {
  const offset = (page.value - 1) * pageSize
  return items.value.slice(offset, offset + pageSize).map((row, i) => ({ row, i: offset + i }))
})
const wrap = ref<HTMLDivElement>()
const fetchedIds = ref<string[]>()
const fetching = ref(false)
let pending: AbortController | undefined
function resetProbe() {
  pending?.abort()
  pending = undefined
  fetching.value = false
  fetchedIds.value = undefined
}
watch(() => props.testRevision, resetProbe)
onBeforeUnmount(resetProbe)
async function fetchModels() {
  if (fetching.value || props.testDisabled) return
  const controller = new AbortController()
  pending = controller
  fetching.value = true
  try {
    const result = await props.probe(undefined, controller.signal)
    if (pending !== controller) return
    if (!result.items?.length) {
      ElMessage.warning('未获取到可用模型，可手动添加')
      return
    }
    fetchedIds.value = result.items
  } catch (e) {
    if (pending === controller) ElMessage.error(failure(e))
  } finally {
    if (pending === controller) fetching.value = false
  }
}
function adopt(rows: Row[]) {
  p.value.models = clone(rows)
  selected.value = -1
  expanded.value = true
  page.value = 1
}
function reset() {
  p.value.models = clone(defaults.value)
  selected.value = -1
  page.value = 1
  resetting.value = false
}
function change(i: number, patch: Partial<Row>) {
  const row = items.value[i]
  if (row) Object.assign(row, patch)
}
async function go(i: number, focus = false) {
  expanded.value = true
  selected.value = i
  page.value = Math.floor(i / pageSize) + 1
  touched.value = false
  await nextTick()
  const node = wrap.value?.querySelector<HTMLElement>('.opened')
  node?.scrollIntoView({ block: 'nearest' })
  if (focus) node?.querySelector('input')?.focus({ preventScroll: true })
}
function add() {
  items.value.push({ id: '' })
  go(items.value.length - 1, true)
}
function remove(i: number) {
  items.value.splice(i, 1)
  selected.value =
    selected.value === i ? -1 : selected.value > i ? selected.value - 1 : selected.value
  page.value = Math.max(1, Math.min(page.value, Math.ceil(items.value.length / pageSize)))
}
function changeInput(i: number, mode: string) {
  const next = new Set(inputs(items.value[i]!))
  if (next.has(mode)) next.delete(mode)
  else next.add(mode)
  if (next.size) change(i, { input: [...next] })
}
function changeLevel(i: number, from: string, to?: string) {
  const entries = Object.entries(items.value[i]?.reasoningEfforts || {})
  const idx = entries.findIndex(([key]) => key === from)
  if (to) {
    const wire = entries[idx]?.[1]
    const carry = wire && wire !== from && from !== 'off'
    entries.splice(idx < 0 ? entries.length : idx, idx < 0 ? 0 : 1, [
      to,
      to === 'off' ? null : carry ? wire : to,
    ])
  } else if (idx >= 0) entries.splice(idx, 1)
  change(i, { reasoningEfforts: Object.fromEntries(entries) })
  touched.value = true
}
function addLevel(i: number, m: Row) {
  const used = Object.keys(m.reasoningEfforts ?? {})
  const highest = Math.max(-1, ...used.map((l) => levels.indexOf(l)))
  const next =
    levels.find((l, index) => index > highest && !used.includes(l)) ??
    levels.find((l) => !used.includes(l))
  if (next) changeLevel(i, '', next)
}
function settleWire(i: number, m: Row, level: string) {
  const value = m.reasoningEfforts?.[level]?.trim()
  change(i, { reasoningEfforts: { ...m.reasoningEfforts, [level]: value || level } })
  touched.value = true
}
const duplicates = computed(() => duplicateModelIds(items.value))
function message(i: number) {
  return rowError(items.value[i]!, duplicates.value)
}
async function validate() {
  if (!items.value.length) {
    expanded.value = true
    wrap.value?.scrollIntoView({ block: 'nearest' })
    return '请至少选择或手动添加一个模型'
  }
  const i = items.value.findIndex((_, i) => !!message(i))
  if (i < 0) return ''
  await go(i, true)
  touched.value = true
  return message(i)
}
defineExpose({ validate })
</script>
<template>
  <section ref="wrap" class="block model-block">
    <header class="group-heading">
      <button type="button" class="fold" :aria-expanded="expanded" @click="expanded = !expanded">
        <h2>模型</h2>
        <component :is="expanded ? ChevronDown : ChevronRight" :size="16" />
      </button>
      <template v-if="modified">
        <span class="hint">已自定义</span>
        <button class="plain" type="button" @click="resetting = true">恢复默认</button>
      </template>
      <ActionButton
        label="获取可用模型"
        :disabled="!!testDisabled"
        :busy="fetching"
        @click="fetchModels"
      />
    </header>
    <div v-show="expanded" class="group-body">
      <p v-if="!items.length" class="empty-note">
        {{ custom ? '' : '填写 API 密钥后，' }}点击“获取可用模型”并勾选需要的模型，也可以手动添加。
      </p>
      <article
        v-for="{ row: m, i } in pageRows"
        :key="i"
        class="model-row"
        :class="{ opened: i === selected }"
      >
        <ModelTestRow
          :model="m"
          :probe="probe"
          :revision="testRevision"
          :disabled-reason="message(i) || testDisabled"
          :editing="i === selected"
        >
          <button v-if="i !== selected" class="row-name" type="button" @click="go(i)">
            <strong>{{ m.id || '未填写模型 ID' }}</strong>
            <span>{{ m.name }}</span>
          </button>
          <div v-else class="pairs">
            <label class="field-block">
              模型 ID
              <ElInput
                :model-value="m.id"
                aria-label="模型 ID"
                placeholder="模型 ID"
                @update:model-value="change(i, { id: $event })"
                @blur="touched = true"
                @keydown.enter.prevent="touched = true"
              />
            </label>
            <label class="field-block">
              显示名称
              <ElInput
                :model-value="m.name"
                aria-label="模型显示名称"
                placeholder="留空使用模型 ID"
                @update:model-value="change(i, { name: $event })"
              />
            </label>
          </div>
          <template #before>
            <ElSwitch
              size="small"
              :aria-label="'启用模型 ' + (m.id || i + 1)"
              :model-value="!m.disabled"
              @change="change(i, { disabled: !$event })"
            />
          </template>
          <template #after>
            <IconButton
              :icon="selected === i ? ChevronDown : ChevronRight"
              :label="'模型选项 ' + (m.id || i + 1)"
              @click="selected === i ? (selected = -1) : go(i)"
            />
            <IconButton
              :icon="Trash2"
              :label="'删除模型 ' + (m.id || i + 1)"
              danger
              @click="remove(i)"
            />
          </template>
        </ModelTestRow>
        <div v-if="i === selected" class="options">
          <div class="pairs">
            <label class="field-block">
              上下文窗口
              <ElInput
                :model-value="capacityText(m.contextWindow)"
                aria-label="上下文窗口"
                placeholder="1M"
                @update:model-value="change(i, { contextWindow: $event })"
                @blur="touched = true"
                @keydown.enter.prevent="touched = true"
              />
            </label>
            <label class="field-block">
              最大输出 token 数
              <ElInput
                :model-value="capacityText(m.maxTokens)"
                aria-label="最大输出 token 数"
                placeholder="128K"
                @update:model-value="change(i, { maxTokens: $event })"
                @blur="touched = true"
                @keydown.enter.prevent="touched = true"
              />
            </label>
          </div>
          <div class="field-block">
            <span>输入类型</span>
            <div>
              <ElCheckbox
                v-for="(label, mode) in { text: '文本', image: '图片' }"
                :key="mode"
                :model-value="inputs(m).includes(mode)"
                :disabled="inputs(m).length === 1 && inputs(m).includes(mode)"
                @change="changeInput(i, mode)"
              >
                {{ label }}
              </ElCheckbox>
            </div>
          </div>
          <div class="compound reasoning">
            <div class="compound">
              推理等级
              <ElTooltip
                content="档位对应请求中的推理强度。API 参数值默认与档位同名，可按提供商要求修改。只有支持关闭思考的模型才添加 off。"
                :show-after="180"
                placement="top"
                :popper-style="{ maxWidth: 'min(320px,85vw)' }"
              >
                <button type="button" class="reason-help" aria-label="推理等级说明">
                  <CircleHelp :size="15" />
                </button>
              </ElTooltip>
            </div>
            <ElSwitch
              :model-value="!!m.reasoningEfforts"
              aria-label="推理等级"
              @change="
                change(i, {
                  reasoningEfforts: $event
                    ? { low: 'low', medium: 'medium', high: 'high' }
                    : undefined,
                })
              "
            />
          </div>
          <div v-if="m.reasoningEfforts" class="level-list">
            <div class="level-head">
              <span>档位</span>
              <span>API 参数值</span>
            </div>
            <div v-for="(wire, level) in m.reasoningEfforts" :key="level" class="level-fields">
              <ElSelect
                :model-value="level"
                aria-label="档位"
                @change="changeLevel(i, String(level), $event)"
              >
                <ElOption
                  v-for="l in levels"
                  :key="l"
                  :disabled="l !== level && Object.hasOwn(m.reasoningEfforts, l)"
                  :value="l"
                  :label="l"
                />
              </ElSelect>
              <ElInput
                :model-value="wire ?? ''"
                aria-label="API 参数值"
                :disabled="level === 'off'"
                :placeholder="level === 'off' ? '关闭思考' : level"
                @input="change(i, { reasoningEfforts: { ...m.reasoningEfforts, [level]: $event } })"
                @blur="settleWire(i, m, level)"
                @keydown.enter.prevent="settleWire(i, m, level)"
              />
              <IconButton
                :icon="Trash2"
                :label="'删除档位 ' + level"
                danger
                @click="changeLevel(i, String(level))"
              />
            </div>
            <button
              type="button"
              class="plain"
              :disabled="levels.every((l) => Object.hasOwn(m.reasoningEfforts!, l))"
              @click="addLevel(i, m)"
            >
              添加档位
            </button>
          </div>
          <p v-if="touched && message(i)" role="alert">{{ message(i) }}</p>
        </div>
      </article>
      <ElPagination
        v-if="items.length > pageSize"
        v-model:current-page="page"
        :page-size="pageSize"
        :total="items.length"
        layout="prev,pager,next"
        :pager-count="5"
        size="small"
      />
      <div><ActionButton label="添加模型" @click="add" /></div>
    </div>
    <ModelPicker
      v-if="fetchedIds"
      :ids="fetchedIds"
      :current="items"
      :defaults="defaults"
      :probe="probe"
      :test-disabled="testDisabled"
      :test-revision="testRevision"
      @confirm="adopt"
      @close="fetchedIds = undefined"
    />
    <ConfirmAction
      v-model="resetting"
      title="恢复默认模型？"
      :impact="restoreImpact"
      confirm-label="恢复默认"
      @confirm="reset"
    />
  </section>
</template>
<style scoped>
.group-heading,
.row-name {
  display: flex;
  gap: 10px;
  align-items: center;
}
.group-heading {
  position: relative;
  flex-wrap: wrap;
  min-height: 36px;
}
/* Extend the native toggle across the header, behind the separate actions. */
.group-heading .fold::after {
  content: '';
  position: absolute;
  inset: calc(-1 * var(--block-pad)) calc(-1 * var(--block-pad)) -12px;
}
.group-heading .plain,
.group-heading :deep(.action) {
  position: relative;
}
.group-heading :deep(.action) {
  margin-left: auto;
}
.group-body,
.options {
  display: grid;
  gap: 14px;
  grid-template-columns: minmax(0, 1fr);
  margin-top: 16px;
}
.model-row,
.empty-note {
  padding: 12px 14px;
  border: 1px solid var(--line);
  border-radius: 9px;
}
.empty-note {
  padding: 16px;
  color: var(--muted);
  border-style: dashed;
  line-height: 1.7;
}
.model-row.opened {
  border-color: #bfd0fc;
  background: #f8faff;
  padding-block: 16px;
}
.row-top > .pairs,
.row-name {
  flex: 1;
  min-width: 0;
}
.row-name {
  text-align: left;
  flex-wrap: wrap;
  gap: 4px 12px;
  overflow-wrap: anywhere;
}
.row-name span {
  font-size: 13px;
  color: var(--muted);
}
.reason-help {
  display: inline-flex;
  color: var(--muted);
}
.reason-help:hover,
.reason-help:focus-visible {
  color: var(--primary);
}
.level-list {
  display: grid;
  gap: 8px;
  grid-template-columns: minmax(0, 1fr);
}
.level-fields,
.level-head {
  display: grid;
  gap: 10px;
  grid-template-columns: repeat(2, minmax(0, 1fr)) 32px;
  align-items: center;
}
.level-head {
  color: var(--muted);
  font-size: 13px;
}
.level-list .plain {
  justify-self: start;
  margin-top: 4px;
}
.level-list .plain:disabled {
  color: var(--muted);
  cursor: not-allowed;
}
@media (max-width: 375px) {
  .level-fields,
  .level-head {
    grid-template-columns: minmax(0, 1.12fr) minmax(0, 1fr) 32px;
    gap: 4px;
  }
  .level-fields :deep(.el-select__wrapper),
  .level-fields :deep(.el-input__wrapper) {
    padding-inline: 6px;
  }
  .level-fields :deep(.el-select__selection),
  .level-fields :deep(.el-input__inner) {
    font-size: 13px;
  }
}
.reasoning {
  justify-content: space-between;
}
.plain {
  color: var(--primary);
  text-align: left;
}
@media (max-width: 740px) {
  .row-top > .pairs,
  .row-name {
    flex: 1 0 100%;
  }
  .model-row {
    padding: 12px;
  }
}
</style>
