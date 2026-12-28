<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { CircleCheck, CirclePlay, CircleX, LoaderCircle } from 'lucide-vue-next'
import IconButton from '@/components/actions/IconButton.vue'
import { failure } from '@/api/models/providers'
import type { Row } from './profiles'

const props = defineProps<{
  model: Row
  probe: (id: string, signal: AbortSignal) => Promise<{ elapsedMs: number }>
  disabledReason?: string
  revision?: number
  editing?: boolean
}>()
const state = ref<'idle' | 'running' | 'success' | 'failed'>('idle')
const running = computed(() => state.value === 'running')
const elapsed = ref(0),
  reason = ref('')
let pending: AbortController | undefined
function reset() {
  pending?.abort()
  pending = undefined
  state.value = 'idle'
}
watch([() => props.model, () => props.revision, () => props.disabledReason], reset, { deep: true })
onBeforeUnmount(reset)
async function test() {
  if (running.value || props.disabledReason) return
  const controller = new AbortController()
  pending = controller
  state.value = 'running'
  try {
    const result = await props.probe(props.model.id.trim(), controller.signal)
    if (pending !== controller) return
    elapsed.value = result.elapsedMs
    state.value = 'success'
  } catch (e) {
    if (pending !== controller) return
    reason.value = failure(e)
    state.value = 'failed'
  }
}
</script>

<template>
  <div class="model-test-row">
    <div class="row-top">
      <slot />
      <div class="row-tools" :class="{ editing }">
        <slot name="before" />
        <IconButton
          class="test-model"
          :icon="running ? LoaderCircle : CirclePlay"
          :label="'测试模型 ' + (model.id.trim() || '（未填写 ID）')"
          :disabled-reason="running ? '正在测试，请稍候' : disabledReason"
          :aria-busy="running"
          title="从服务端发送一次简短请求，可能产生费用"
          @click="test"
        />
        <slot name="after" />
      </div>
    </div>
    <div role="status" aria-live="polite" aria-atomic="true">
      <div v-if="state !== 'idle'" class="test-result" :class="state">
        <template v-if="running">正在测试…</template>
        <template v-else-if="state === 'success'">
          <CircleCheck :size="15" aria-hidden="true" />
          测试成功
          <span class="message">{{ elapsed }} ms</span>
        </template>
        <template v-else>
          <CircleX :size="15" aria-hidden="true" />
          测试失败
          <span class="message">{{ reason }}</span>
          <button type="button" class="retry" :aria-label="'重试 ' + model.id" @click="test">
            重试
          </button>
        </template>
      </div>
    </div>
  </div>
</template>
<style scoped>
.model-test-row {
  min-width: 0;
}
.row-top,
.row-tools,
.test-result {
  display: flex;
  align-items: center;
}
.row-top {
  gap: 10px;
}
.row-tools {
  flex: none;
  margin-left: auto;
  gap: 2px;
}
.row-tools.editing {
  align-self: flex-start;
  margin-top: 24px;
}
.row-tools :deep(.el-switch) {
  margin-right: 6px;
}
.row-tools :deep(.test-model:not([aria-disabled='true'])) {
  color: var(--primary);
}
.row-tools :deep(.test-model[aria-busy='true'] svg) {
  animation: spin 1s linear infinite;
}
@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}
@media (prefers-reduced-motion: reduce) {
  .row-tools :deep(.test-model[aria-busy='true'] svg) {
    animation: none;
  }
}
.test-result {
  gap: 6px;
  flex-wrap: wrap;
  margin-top: 8px;
  font-size: 13px;
  line-height: 20px;
  color: var(--primary);
}
.test-result.success {
  color: var(--positive);
}
.test-result.failed {
  color: var(--danger);
}
.message {
  color: var(--text);
  margin-left: 4px;
  font-variant-numeric: tabular-nums;
}
.test-result small {
  font-size: 12px;
  color: var(--muted);
  margin-left: auto;
}
.retry {
  color: var(--primary);
  margin-left: 4px;
}
.retry:hover {
  text-decoration: underline;
}
@media (max-width: 740px) {
  .model-row .row-top {
    flex-wrap: wrap;
  }
  .row-tools.editing {
    margin-top: 0;
  }
}
</style>
