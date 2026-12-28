<script setup lang="ts">
import { useId } from 'vue'
import { useEmailCountdown } from '@/composables/useEmailCountdown'
const code = defineModel<string>({ required: true })
defineProps<{ busy: boolean }>()
defineEmits<{ send: [] }>()
const id = useId()
const { remaining, start } = useEmailCountdown()
function sent() {
  code.value = ''
  start()
}
defineExpose({ sent })
</script>
<template>
  <div class="code-field">
    <label :for="id">验证码</label>
    <div class="controls">
      <input
        :id="id"
        v-model="code"
        :disabled="busy"
        autocomplete="one-time-code"
        inputmode="numeric"
        maxlength="6"
        placeholder="6 位数字"
      />
      <button class="action" type="button" :disabled="busy || remaining > 0" @click="$emit('send')">
        {{ remaining ? remaining + ' 秒后重发' : '获取验证码' }}
      </button>
    </div>
  </div>
</template>
<style scoped>
.code-field {
  display: grid;
  gap: 6px;
}
.controls {
  display: flex;
  gap: var(--action-gap);
}
input {
  border: 1px solid var(--line);
  height: var(--control);
  border-radius: 7px;
  background: var(--surface);
  color: var(--ink);
  padding: 0 10px;
  flex: 1;
  min-width: 0;
  width: 100%;
}
button {
  color: var(--primary);
  border-color: var(--el-border-color);
  background: var(--surface);
}
button:disabled {
  color: var(--muted);
}
</style>
