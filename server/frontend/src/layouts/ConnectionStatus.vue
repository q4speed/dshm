<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { checkReadiness } from '@/api/health'
const { t } = useI18n()
const state = ref<'waiting' | 'connected' | 'offline'>('waiting')
const abort = new AbortController()
let timer: number | undefined
async function check() {
  try {
    await checkReadiness(abort.signal)
    state.value = 'connected'
  } catch {
    state.value = 'offline'
  }
  if (!abort.signal.aborted) timer = window.setTimeout(check, 30000)
}
onMounted(check)
onUnmounted(() => {
  abort.abort()
  window.clearTimeout(timer)
})
</script>
<template>
  <span role="status" :class="state">{{ t('shell.' + state) }}</span>
</template>
<style scoped lang="scss">
span {
  font-size: 12px;
  display: flex;
  align-items: center;
  gap: 9px;
  padding-left: 28px;
  color: var(--muted);
}
span:before {
  content: '';
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: currentColor;
  box-shadow: 0 0 0 4px var(--tint);
}
.connected:before {
  color: var(--primary);
}
.offline:before {
  color: var(--danger);
}
</style>
