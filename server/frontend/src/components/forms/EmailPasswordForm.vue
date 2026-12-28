<script setup lang="ts">
import { ref } from 'vue'
import { usePasswordValidation } from '@/composables/usePasswordValidation'
import { validEmail, validCode, type CodeRequest, type EmailActions } from '@/shared/email'
import { message } from '@/shared/identityMessage'
import EmailCodeField from './EmailCodeField.vue'
const props = defineProps<EmailActions & { back: string }>()
const emit = defineEmits<{ done: []; cancel: [] }>()
const email = ref(''),
  password = ref(''),
  confirm = ref(''),
  code = ref('')
const field = ref<InstanceType<typeof EmailCodeField>>()
const busy = ref(false),
  error = ref(''),
  sendError = ref(''),
  notice = ref('')
const { passwordError, confirmError, checkPassword, validate } = usePasswordValidation(
  password,
  confirm,
)
function clearCode() {
  code.value = notice.value = sendError.value = ''
}
function deliveryError(status?: string) {
  switch (status) {
    case 'unverified':
      return '邮箱未验证，无法发送验证码。请联系管理员重置密码。'
    case 'unavailable':
      return '该邮箱无法用于找回密码，未发送验证码。请核对邮箱或联系管理员。'
    case 'limited':
      return '未重复发送验证码。请在上次发送 60 秒后重试。'
    case 'locked':
      return '验证码输入错误次数过多，未发送新验证码。请稍后重试。'
    case 'failed':
      return '验证码发送失败，请稍后重试或联系管理员。'
    default:
      return '暂时无法确认验证码是否已发送。若未收到邮件，请联系管理员。'
  }
}
async function submit(sendOnly = false) {
  if (busy.value) return
  const data: CodeRequest = { purpose: 'reset', email: email.value.trim() }
  error.value = sendError.value = notice.value = ''
  if (!validEmail(data.email)) {
    sendError.value = message('invalid_email')
    return
  }
  if (!sendOnly) {
    if (!validCode(code.value)) {
      error.value = '请输入 6 位数字验证码'
      return
    }
    if (!validate()) return
  }
  busy.value = true
  try {
    if (sendOnly) {
      const result = await props.sendCode(data)
      if (result.deliveryStatus !== 'sent') {
        sendError.value = deliveryError(result.deliveryStatus)
        return
      }
      field.value?.sent()
      notice.value = '验证码已发送，请在 10 分钟内填写。'
    } else {
      await props.savePassword({
        ...data,
        code: code.value,
        password: password.value,
        confirmPassword: confirm.value,
      })
      code.value = password.value = confirm.value = ''
      emit('done')
    }
  } catch (e) {
    if (sendOnly) sendError.value = message(e)
    else error.value = message(e)
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <form novalidate @submit.prevent="submit()" @input="error = ''">
    <p>仅限已验证的邮箱。未绑定或无法收信时，请联系管理员重置密码。</p>
    <label>
      邮箱
      <input
        v-model="email"
        :disabled="busy"
        autocomplete="email"
        type="email"
        @input="clearCode"
      />
    </label>
    <EmailCodeField
      :key="email.trim().toLowerCase()"
      ref="field"
      v-model="code"
      :busy="busy"
      @send="submit(true)"
    />
    <small v-if="sendError" role="alert">{{ sendError }}</small>
    <small v-else-if="notice" role="status">{{ notice }}</small>
    <label>
      新密码
      <input
        v-model="password"
        :disabled="busy"
        autocomplete="new-password"
        type="password"
        :aria-invalid="!!passwordError"
        @blur="checkPassword"
        @keydown.enter="checkPassword"
      />
    </label>
    <small :role="passwordError ? 'alert' : undefined">
      {{ passwordError || '8–128 位，至少含一个英文字母和一个数字，可用特殊字符。' }}
    </small>
    <label>
      确认密码
      <input
        v-model="confirm"
        :disabled="busy"
        autocomplete="new-password"
        type="password"
        :aria-invalid="!!confirmError"
        @blur="validate"
        @keydown.enter="validate"
      />
    </label>
    <small v-if="confirmError" role="alert">{{ confirmError }}</small>
    <p v-if="error" role="alert">{{ error }}</p>
    <button class="action" type="submit" :disabled="busy">保存</button>
    <button type="button" :disabled="busy" @click="emit('cancel')">{{ back }}</button>
  </form>
</template>
<style scoped>
form,
label {
  display: grid;
  gap: 6px;
  min-width: 0;
}
form {
  gap: 14px;
}
p,
small {
  color: var(--muted);
}
small {
  margin-top: -8px;
}
[role='alert'] {
  color: var(--danger);
}
input {
  border-radius: 7px;
  height: var(--control);
  padding: 0 10px;
  border: 1px solid var(--line);
  min-width: 0;
  color: var(--ink);
}
button {
  color: var(--primary);
}
button[type='submit'] {
  border-color: var(--primary);
  background: var(--primary);
  color: white;
}
</style>
