<script setup lang="ts">
import { ref, computed } from 'vue'
import { ElInput, ElSelect, ElOption, ElCheckbox, ElCheckboxGroup, ElMessage } from 'element-plus'
import ActionButton from '@/components/actions/ActionButton.vue'
import type { Retry } from './profiles'
const props = defineProps<{ value?: Retry }>()
const initial = props.value
const mode = ref(initial?.mode ?? '')
const choices: Record<string, string> = {
  EMPTY_RESPONSE: '空响应',
  INVALID_TOOL_ARGUMENTS: '工具参数无效',
  RATE_LIMIT: '请求限流',
  SERVER: '服务器错误',
  TIMEOUT: '超时',
  TRANSPORT: '网络错误',
  STREAM_CLOSED: '流提前结束',
  MALFORMED_RESPONSE: '响应格式错误',
  QUOTA: '配额已用尽',
}
const standard = Object.keys(choices).slice(0, 6)
const list = ref([...(initial?.retryableCodes || standard)])
const custom = ref('')
const more = ref(list.value.filter((c) => !Object.hasOwn(choices, c)))
const backoff = ref({
  initialDelayMs: initial?.backoff?.initialDelayMs?.toString() ?? '',
  maxDelayMs: initial?.backoff?.maxDelayMs?.toString() ?? '',
  jitterRatio: initial?.backoff?.jitterRatio?.toString() ?? '',
})
const fields = [
  ['initialDelayMs', '初始延迟 (ms)', '500'],
  ['maxDelayMs', '最大延迟 (ms)', '10000'],
  ['jitterRatio', '抖动比例', '0.1'],
] as const
const limit = ref(initial?.maxRetries?.toString() ?? '')
const number = (text: string) =>
  text.trim() === '' ? undefined : /^(?:\d+\.?\d*|\.\d+)$/.test(text.trim()) ? Number(text) : NaN
const error = computed(() => {
  if (!mode.value) return ''
  if (mode.value === 'normal') {
    const n = number(limit.value)
    if (n !== undefined && (!Number.isSafeInteger(n) || n < 0)) return '最大重试次数须为非负整数'
    if (!list.value.length) return '请至少选择一个错误码'
    if (custom.value.trim()) return '请先添加或清空自定义错误码'
  }
  const a = number(backoff.value.initialDelayMs) ?? 500,
    b = number(backoff.value.maxDelayMs) ?? 10000,
    j = number(backoff.value.jitterRatio) ?? 0.1
  if (!(a > 0 && b > 0 && Math.max(a, b) <= 2147483647))
    return '延迟须为大于 0 且不超过 2147483647 的数字'
  if (a > b) return '初始延迟不能大于最大延迟'
  return j >= 0 && j <= 1 ? '' : '抖动比例须在 0 到 1 之间'
})
function add() {
  const code = custom.value.trim()
  if (!code) return
  if (list.value.includes(code)) {
    ElMessage.warning('错误码已存在')
    return
  }
  if (!more.value.includes(code) && !Object.hasOwn(choices, code)) more.value.push(code)
  list.value.push(code)
  custom.value = ''
}
const policy = computed<Retry | undefined>(() => {
  if (!mode.value) return
  const result: Retry = { mode: mode.value === 'always' ? 'always' : 'normal' }
  if (result.mode === 'normal') {
    if (limit.value.trim()) result.maxRetries = number(limit.value)
    if (
      list.value.length !== standard.length ||
      standard.some((code) => !list.value.includes(code))
    )
      result.retryableCodes = list.value
  }
  for (const [key] of fields)
    if (backoff.value[key].trim()) (result.backoff ??= {})[key] = number(backoff.value[key])
  return result
})
defineExpose({ policy, error, custom })
</script>
<template>
  <div class="field-block">
    <span>重试策略</span>
    <ElSelect v-model="mode" aria-label="重试策略" placeholder="默认（仅临时错误）">
      <ElOption value="" label="默认（仅临时错误）" />
      <ElOption value="normal" label="仅临时错误" />
      <ElOption value="always" label="所有错误" />
    </ElSelect>
  </div>
  <template v-if="mode === 'normal'">
    <label class="field-block">
      最大重试次数
      <ElInput v-model="limit" aria-label="最大重试次数" placeholder="5" />
    </label>
    <div class="field-block">
      错误码
      <ElCheckboxGroup v-model="list" class="codes">
        <ElCheckbox v-for="(name, code) in choices" :key="code" :value="code">
          {{ name }}
        </ElCheckbox>
        <ElCheckbox v-for="code in more" :key="code" :value="code">{{ code }}</ElCheckbox>
      </ElCheckboxGroup>
      <div class="compound">
        <ElInput
          v-model="custom"
          aria-label="自定义错误码"
          placeholder="自定义错误码"
          @keydown.enter.prevent="add"
        />
        <ActionButton label="添加" :disabled="!custom.trim()" @click="add" />
      </div>
    </div>
  </template>
  <p v-if="mode === 'always'" class="caution">请求失败后会持续重试，直到成功或本轮被停止。</p>
  <details v-if="mode" :open="!!error || !!initial?.backoff">
    <summary>退避</summary>
    <label v-for="[key, label, hint] of fields" :key="key" class="field-block">
      {{ label }}
      <ElInput v-model="backoff[key]" :aria-label="label" :placeholder="hint" />
    </label>
  </details>
  <p v-if="error" role="alert">{{ error }}</p>
</template>
<style scoped>
.codes {
  display: flex;
  flex-wrap: wrap;
  gap: 0 16px;
}
.codes :deep(.el-checkbox) {
  margin-right: 0;
  max-width: 100%;
}
summary {
  cursor: pointer;
}
details label {
  margin-top: 12px;
}
</style>
