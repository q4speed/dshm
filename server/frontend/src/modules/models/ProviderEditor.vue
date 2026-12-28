<script setup lang="ts">
import { computed, ref, nextTick, watch } from 'vue'
import { ElInput, ElSelect, ElOption, ElMessage, ElRadioButton, ElRadioGroup } from 'element-plus'
import { ChevronDown, ChevronRight, Pencil, Trash2 } from 'lucide-vue-next'
import PageHeader from '@/components/data/PageHeader.vue'
import ActionButton from '@/components/actions/ActionButton.vue'
import IconButton from '@/components/actions/IconButton.vue'
import ConfirmAction from '@/components/feedback/ConfirmAction.vue'
import { api, failure } from '@/api/models/providers'
import { serialize, runProbe } from './providerData'
import {
  newProvider,
  clone,
  catalog,
  title,
  address,
  protocols,
  reservedIds,
  keyHint,
  enabledModels,
  directory,
  type Provider,
} from './profiles'
import ModelGroup from './ModelGroup.vue'
import RetryFields from './RetryFields.vue'
const props = defineProps<{ current?: Provider; added: string[] }>()
const emit = defineEmits<{ back: [] }>()
const current = props.current
const added = new Set(props.added)
const busy = ref(false)
const defaultId = directory.find((x) => !added.has(x.id))?.id ?? ''
const p = ref<Provider>(current ? clone(current) : newProvider(defaultId, !defaultId))
const custom = computed(() => p.value.kind === 'custom')
const key = ref(''),
  editingKey = ref(false),
  advanced = ref(false)
const retry = ref<InstanceType<typeof RetryFields>>()
const group = ref<InstanceType<typeof ModelGroup>>()
const original = ref(JSON.stringify(p.value))
const saved = ref(false)
const dirty = computed(
  () =>
    !saved.value &&
    (!!key.value ||
      original.value !== JSON.stringify(p.value) ||
      !!retry.value?.custom ||
      JSON.stringify(retry.value?.policy) !== JSON.stringify(p.value.retryPolicy)),
)
function undoKey() {
  key.value = ''
  p.value.hasKey = true
  editingKey.value = false
}
function discard() {
  saved.value = true
  key.value = ''
}
defineExpose({ dirty, discard, busy })
const seen = ref(new Set<string>())
const errors = computed(() => {
  const v = p.value,
    e: Record<string, string> = {}
  if (custom.value) {
    if (v.id.length > 128 || !/^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$/.test(v.id))
      e.id = '以小写字母开头，使用小写字母、数字和单个短横线分隔'
    else if (!current && (reservedIds.has(v.id) || added.has(v.id)))
      e.id = '此 Provider ID 已被占用，请换一个标识'
  }
  const url = v.baseURL.trim()
  if (!url && custom.value) e.baseURL = '请填写 API 地址'
  if (url) {
    try {
      const parsed = new URL(url)
      if (
        url.length > 2048 ||
        parsed.port === '0' ||
        url.includes('\\') ||
        !/^https?:\/\//i.test(url) ||
        /[?#\s]/.test(url) ||
        parsed.username ||
        parsed.password
      )
        throw Error()
    } catch {
      e.baseURL = '请填写有效的 HTTP 或 HTTPS 地址，不要包含凭据、查询参数或锚点'
    }
  }
  const k = key.value.trim()
  if (k.length > 8192 || (k && (!/^[\x21-\x7E]+$/.test(k) || /^[A-Z][A-Z0-9_]*=[^=]/.test(k))))
    e.key = '请直接输入密钥，不要包含空格或环境变量名'
  if (!v.hasKey && !k && !current && !custom.value) e.key = '请填写 API 密钥'
  if (
    current?.hasKey &&
    v.hasKey &&
    !k &&
    (address(v) !== address(current) || v.api !== current.api)
  )
    e.key = '地址或协议已更改，请重新填写或清除原密钥'
  return e
})
// A revision invalidates stale tests without exposing an entered key to row components.
const testRevision = ref(0)
watch(
  [key, () => p.value.id, () => p.value.hasKey, () => p.value.baseURL, () => p.value.api],
  () => {
    testRevision.value++
  },
)
const testDisabled = computed(() => {
  const { id, baseURL, key: invalidKey } = errors.value
  if (id || baseURL || invalidKey) return id || baseURL || invalidKey || ''
  if (!key.value.trim() && !p.value.hasKey && !custom.value) return '请先填写 API 密钥'
  return ''
})
const confirm = ref(false),
  prompt = ref(''),
  impact = ref(''),
  button = ref('')
let next: () => void = () => {}
function ask(text: string, body: string, label: string, fn: () => void) {
  prompt.value = text
  impact.value = body
  button.value = label
  next = fn
  confirm.value = true
}
function proceed() {
  confirm.value = false
  next()
}
function switchTo(id: string, isCustom = false) {
  const change = () => {
    p.value = newProvider(id, isCustom)
    original.value = JSON.stringify(p.value)
    key.value = ''
    editingKey.value = advanced.value = false
    seen.value.clear()
  }
  if (dirty.value)
    ask('切换提供商？', '当前未保存的内容将丢失，密钥不会带到另一家提供商。', '切换', change)
  else change()
}
const baseHint = computed(() =>
  custom.value ? 'https://gateway.example/v1' : catalog(p.value.id)?.baseURL,
)
const blocked = computed(
  () => !enabledModels(p.value).length || (!p.value.hasKey && !key.value.trim() && !custom.value),
)
function probe(id?: string, signal?: AbortSignal) {
  return runProbe(p.value, key.value, id, signal)
}
async function save() {
  if (busy.value) return
  const data = serialize(
    { ...p.value, enabled: p.value.enabled && !blocked.value, retryPolicy: retry.value?.policy },
    key.value,
    current,
  )
  busy.value = true
  try {
    const result = await api.save(data, current?.providerId, current?.revision)
    discard()
    busy.value = false
    emit('back')
    ElMessage.success(result.enabled ? '提供商已保存' : '已保存，提供商处于禁用状态')
  } catch (e) {
    ElMessage.error(failure(e))
  } finally {
    busy.value = false
  }
}
async function submit() {
  seen.value = new Set(['key', 'id', 'baseURL'])
  if (Object.keys(errors.value).length) {
    if (errors.value.baseURL && !custom.value) advanced.value = true
    await nextTick()
    document.querySelector<HTMLInputElement>('.provider-form input[aria-invalid=true]')?.focus()
    return
  }
  const problem = await group.value?.validate()
  if (problem) {
    ElMessage.warning(problem)
    return
  }
  if (retry.value?.error) {
    advanced.value = true
    await nextTick()
    document.querySelector('.advanced [role=alert]')?.scrollIntoView({ block: 'center' })
    return
  }
  if (current) {
    if (current.hasKey && !p.value.hasKey && !key.value.trim()) {
      ask(
        '清除 API 密钥？',
        '保存后将移除提供商密钥。' +
          (blocked.value ? '该提供商将停用，此配置将从预览移除。' : '此接口将以无密钥方式调用。'),
        '清除密钥',
        save,
      )
      return
    }
    if (current.enabled && dirty.value) {
      ask(
        '更新提供商配置？',
        blocked.value
          ? '没有可下发的模型，保存后将停用该提供商。'
          : '保存后将更新此提供商的配置，仅启用的模型会进入配置预览。',
        '更新配置',
        save,
      )
      return
    }
  }
  save()
}
</script>
<template>
  <div class="model-view provider-form">
    <PageHeader :title="current ? '编辑模型提供商' : '添加模型提供商'">
      <ActionButton label="取消" :disabled="busy" @click="emit('back')" />
      <ActionButton kind="primary" label="保存" :busy="busy" @click="submit" />
    </PageHeader>
    <div class="provider-layout" :inert="busy">
      <div class="settings-stack">
        <section class="block">
          <header v-if="current" class="provider-name">
            <h2>{{ title(current) }}</h2>
            <span>{{ current.id }}</span>
          </header>
          <ElRadioGroup
            v-else
            class="modes"
            :model-value="custom ? 'custom' : 'catalog'"
            aria-label="添加方式"
            @change="switchTo($event === 'custom' ? '' : defaultId, $event === 'custom')"
          >
            <ElRadioButton value="catalog" :disabled="!defaultId">第三方模型提供商</ElRadioButton>
            <ElRadioButton value="custom">自定义模型 API</ElRadioButton>
          </ElRadioGroup>
          <div class="form-stack">
            <p v-if="!current" class="hint">
              {{
                custom
                  ? '连接兼容 OpenAI 协议的自部署服务或中转站。'
                  : '同一提供商下的模型共用一份 API 密钥。'
              }}
            </p>
            <div v-if="!current && !custom" class="field-block">
              <span>提供商</span>
              <ElSelect
                :model-value="p.id"
                aria-label="提供商"
                placeholder="选择提供商"
                @change="switchTo($event)"
              >
                <ElOption
                  v-for="x in directory"
                  :key="x.id"
                  :label="x.name"
                  :value="x.id"
                  :disabled="added.has(x.id)"
                >
                  <span>{{ x.name }}</span>
                  <small v-if="added.has(x.id)" class="option-name">已添加</small>
                </ElOption>
              </ElSelect>
              <span class="hint">{{ p.id }} · {{ protocols[p.api] }}</span>
            </div>
            <template v-if="custom">
              <div class="pairs">
                <label class="field-block">
                  Provider ID
                  <ElInput
                    v-model="p.id"
                    aria-label="Provider ID"
                    :disabled="!!current"
                    placeholder="acme-gateway"
                    :aria-invalid="seen.has('id') && !!errors.id"
                    @blur="seen.add('id')"
                    @keydown.enter.prevent="seen.add('id')"
                  />
                </label>
                <label class="field-block">
                  显示名称
                  <ElInput
                    v-model="p.displayName"
                    maxlength="128"
                    aria-label="提供商显示名称"
                    placeholder="留空使用 Provider ID"
                  />
                </label>
              </div>
              <p v-if="seen.has('id') && errors.id" role="alert">{{ errors.id }}</p>
              <p v-else-if="!current" class="hint">
                Provider ID 以小写字母开头，可用数字和短横线，保存后不可更改。
              </p>
              <div class="field-block">
                <span>API 协议</span>
                <ElSelect v-model="p.api" aria-label="API 协议">
                  <ElOption v-for="(label, k) in protocols" :key="k" :value="k" :label="label" />
                </ElSelect>
              </div>
              <label class="field-block">
                API 地址
                <ElInput
                  v-model="p.baseURL"
                  aria-label="API 地址"
                  :placeholder="baseHint"
                  :aria-invalid="seen.has('baseURL') && !!errors.baseURL"
                  @blur="seen.add('baseURL')"
                  @keydown.enter.prevent="seen.add('baseURL')"
                />
                <small v-if="seen.has('baseURL') && errors.baseURL" role="alert">
                  {{ errors.baseURL }}
                </small>
              </label>
            </template>
            <div class="field-block">
              <span>API 密钥</span>
              <div v-if="p.hasKey && !editingKey" class="compound">
                <span class="masked">••••••••••••••••</span>
                <IconButton label="更换 API 密钥" :icon="Pencil" @click="editingKey = true" />
                <IconButton label="清除 API 密钥" :icon="Trash2" danger @click="p.hasKey = false" />
              </div>
              <div v-else class="compound">
                <ElInput
                  v-model="key"
                  aria-label="API 密钥"
                  type="password"
                  show-password
                  autocomplete="new-password"
                  :aria-invalid="seen.has('key') && !!errors.key"
                  :placeholder="
                    p.hasKey ? '留空保留原密钥' : custom ? '无须鉴权的接口可留空' : '输入 API 密钥'
                  "
                  @blur="seen.add('key')"
                  @keydown.enter.prevent="seen.add('key')"
                />
                <button v-if="current?.hasKey" class="plain" type="button" @click="undoKey">
                  撤销
                </button>
              </div>
              <p v-if="errors.key && (seen.has('key') || current?.hasKey)" role="alert">
                {{ errors.key }}
              </p>
              <p v-if="current?.hasKey && !p.hasKey && !key.trim()" class="caution">
                保存后清除现有密钥。
              </p>
              <p v-if="!custom && catalog(p.id)?.builtin" class="hint">
                DSH 认证变量为 {{ keyHint(p) }}。企业模型统一使用管理员配置的密钥。
              </p>
              <p v-else-if="!custom && p.id === 'qwen'" class="hint">
                使用阿里云百炼 API 密钥。默认连接北京地域，其他地域请在高级设置中修改 API 地址。
              </p>
              <p v-else-if="!custom && p.id === 'zhipu'" class="hint">
                使用智谱开放平台的通用 API 密钥。
              </p>
              <p v-if="!p.hasKey || editingKey" class="hint">密钥加密保存，保存后无法查看明文。</p>
            </div>
          </div>
        </section>
        <section class="block advanced">
          <button
            type="button"
            class="fold"
            :aria-expanded="advanced"
            @click="advanced = !advanced"
          >
            <h2>高级设置</h2>
            <component :is="advanced ? ChevronDown : ChevronRight" :size="16" />
          </button>
          <div v-show="advanced" class="form-stack">
            <label v-if="!custom" class="field-block">
              API 地址
              <ElInput
                v-model="p.baseURL"
                aria-label="API 地址"
                :placeholder="baseHint"
                :aria-invalid="seen.has('baseURL') && !!errors.baseURL"
                @blur="seen.add('baseURL')"
                @keydown.enter.prevent="seen.add('baseURL')"
              />
              <small v-if="seen.has('baseURL') && errors.baseURL" role="alert">
                {{ errors.baseURL }}
              </small>
              <span v-else class="hint">请填写兼容 {{ protocols[p.api] }} 的 API 地址。</span>
            </label>
            <RetryFields ref="retry" :key="custom ? 'custom' : p.id" :value="p.retryPolicy" />
          </div>
        </section>
      </div>
      <ModelGroup
        ref="group"
        :key="custom ? 'custom' : p.id"
        :provider="p"
        :probe="probe"
        :test-disabled="testDisabled"
        :test-revision="testRevision"
      />
    </div>
    <ConfirmAction
      v-model="confirm"
      :title="prompt"
      :impact="impact"
      :confirm-label="button"
      @confirm="proceed"
    />
  </div>
</template>
<style scoped lang="scss">
.provider-form {
  display: grid;
  gap: var(--gap);
  --top: 64px;
  > .heading {
    position: sticky;
    top: var(--top);
    z-index: 3;
    background: var(--canvas);
    padding-block: 10px;
    margin-block: -10px;
  }
  :deep(input),
  :deep(.model-row),
  :deep([role='alert']),
  .model-block {
    scroll-margin-block: calc(var(--top) + 110px) 32px;
  }
  .provider-layout {
    display: grid;
    grid-template-columns: minmax(390px, 2fr) minmax(0, 3fr);
    align-items: start;
    gap: var(--gap);
  }
  .settings-stack,
  .form-stack {
    display: grid;
    gap: 16px;
    grid-template-columns: minmax(0, 1fr);
  }
  :deep(.block) {
    --block-pad: 22px;
    min-width: 0;
    border: 1px solid var(--line);
    border-radius: var(--radius);
    background: var(--surface);
    padding: var(--block-pad);
  }
  .advanced > .fold {
    margin: calc(-1 * var(--block-pad));
    padding: var(--block-pad);
    width: calc(100% + 2 * var(--block-pad));
  }
  :deep(.fold:hover),
  :deep(.fold:hover h2) {
    color: var(--primary);
  }
  :deep(h2) {
    font-size: 16px;
    color: var(--text);
    font-weight: 600;
  }
  .provider-name,
  :deep(.fold),
  :deep(.compound) {
    display: flex;
    align-items: center;
    gap: 8px;
    min-width: 0;
  }
  .provider-name {
    flex-wrap: wrap;
    overflow-wrap: anywhere;
  }
  .provider-name span {
    color: var(--muted);
    font-size: 13px;
  }
  .form-stack {
    margin-top: 16px;
  }
  :deep(.pairs) {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 12px;
  }
  :deep(.field-block) {
    display: grid;
    align-content: start;
    grid-template-columns: minmax(0, 1fr);
    gap: 7px;
    min-width: 0;
    font-size: 14px;
  }
  :deep(.hint),
  :deep(.caution),
  :deep([role='alert']) {
    color: var(--muted);
    font-size: 13px;
    overflow-wrap: anywhere;
    line-height: 1.6;
  }
  :deep(.caution) {
    color: #a35c00;
  }
  :deep([role='alert']) {
    color: var(--danger);
  }
  :deep(.el-input),
  :deep(.el-select) {
    width: 100%;
    min-width: 0;
    --el-component-size: 36px;
  }
  :deep(.el-select__wrapper) {
    min-height: 36px;
  }
  :deep(.plain) {
    color: var(--primary);
    white-space: nowrap;
  }
  .masked {
    letter-spacing: 1px;
    min-width: 0;
    overflow: hidden;
    color: var(--text);
  }
  .modes {
    display: flex;
    flex-wrap: nowrap;
  }
  .modes :deep(.el-radio-button) {
    flex: 1;
    min-width: 0;
  }
  .modes :deep(.el-radio-button__inner) {
    width: 100%;
    padding: 10px 4px;
    font-size: 14px;
  }
  .modes :deep(.el-radio-button.is-active .el-radio-button__inner) {
    color: var(--primary);
    background: var(--tint);
    border-color: var(--primary);
  }
  @media (max-width: 1210px) {
    .provider-layout {
      grid-template-columns: minmax(0, 1fr);
    }
  }
  @media (max-width: 600px) {
    :deep(.block) {
      --block-pad: 14px;
    }
    :deep(.pairs) {
      grid-template-columns: minmax(0, 1fr);
    }
    .modes :deep(.el-radio-button__inner) {
      font-size: 12px;
    }
  }
}
.option-name {
  margin-left: 12px;
  color: var(--muted);
}
</style>
