<script setup lang="ts">
import { useId } from 'vue'
import { ElInput } from 'element-plus'
import { usePasswordValidation } from '@/composables/usePasswordValidation'
const password = defineModel<string>('password', { required: true })
const confirm = defineModel<string>('confirm', { required: true })
const id = useId()
const { passwordError, confirmError, checkPassword, validate } = usePasswordValidation(
  password,
  confirm,
)
defineExpose({ validate })
</script>
<template>
  <label>
    新密码
    <ElInput
      v-model="password"
      type="password"
      show-password
      autocomplete="new-password"
      aria-label="新密码"
      :aria-invalid="!!passwordError"
      :aria-describedby="id + '-rule'"
      @blur="checkPassword"
      @keydown.enter="checkPassword"
    />
    <small :id="id + '-rule'" :role="passwordError ? 'alert' : undefined">
      {{ passwordError || '8–128 位，至少含一个英文字母和一个数字，可用特殊字符。' }}
    </small>
  </label>
  <label>
    确认密码
    <ElInput
      v-model="confirm"
      type="password"
      show-password
      autocomplete="new-password"
      aria-label="确认密码"
      :aria-invalid="!!confirmError"
      :aria-describedby="confirmError ? id + '-mismatch' : undefined"
      @blur="validate"
      @keydown.enter="validate"
    />
    <small v-if="confirmError" :id="id + '-mismatch'" role="alert">{{ confirmError }}</small>
  </label>
</template>
<style scoped>
small {
  color: var(--muted);
}
small[role='alert'] {
  color: var(--danger);
}
label {
  display: grid;
  gap: 6px;
}
</style>
