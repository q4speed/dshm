<script setup lang="ts">
import { ref } from 'vue'
import BrandMark from '@/components/brand/BrandMark.vue'
import EmailPasswordForm from '@/components/forms/EmailPasswordForm.vue'
import { confirmLink, requestCode, confirmPassword } from '@/api/public/confirm'
import { usePasswordValidation } from '@/composables/usePasswordValidation'
import { message } from '@/shared/identityMessage'
const match = /^#account\/(verify_link|reset_link)\/([\w-]{43})$/.exec(location.hash)
if (match) history.replaceState(null, '', location.pathname)
const recovering = ref(false)
function showRecovery(open: boolean) {
  recovering.value = open
  done.value = !open
}
const verify = match?.[1] === 'verify_link'
const password = ref(''),
  confirm = ref(''),
  error = ref(''),
  busy = ref(false),
  done = ref(false)
const { passwordError, confirmError, checkPassword, validate } = usePasswordValidation(
  password,
  confirm,
)
async function submit() {
  if (busy.value || !match?.[2]) return
  error.value = ''
  if (!verify && !validate()) return
  busy.value = true
  try {
    await confirmLink(
      match[2],
      verify ? undefined : password.value,
      verify ? undefined : confirm.value,
    )
    done.value = true
    password.value = confirm.value = match[2] = ''
  } catch (e) {
    error.value = message(e)
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <main>
    <section>
      <h1><BrandMark /></h1>
      <div v-if="!match && !recovering" class="entries">
        <button class="action" type="button" @click="showRecovery(true)">忘记密码</button>
      </div>
      <section v-if="recovering" class="password">
        <h2>忘记密码</h2>
        <EmailPasswordForm
          :send-code="requestCode"
          :save-password="confirmPassword"
          back="返回首页"
          @cancel="recovering = false"
          @done="showRecovery(false)"
        />
      </section>
      <form v-if="match && !done" class="legacy" @submit.prevent="submit">
        <h2>
          {{ verify ? '验证邮箱' : '重置密码' }}
        </h2>
        <template v-if="!verify">
          <label>
            新密码
            <input
              v-model="password"
              type="password"
              autocomplete="new-password"
              :aria-invalid="!!passwordError"
              aria-describedby="password-rule"
              @blur="checkPassword"
              @keydown.enter="checkPassword"
              @input="error = ''"
            />
          </label>
          <p id="password-rule" :role="passwordError ? 'alert' : undefined">
            {{ passwordError || '8–128 位，至少含一个英文字母和一个数字，可用特殊字符。' }}
          </p>
          <label>
            确认密码
            <input
              v-model="confirm"
              type="password"
              autocomplete="new-password"
              :aria-invalid="!!confirmError"
              :aria-describedby="confirmError ? 'password-mismatch' : undefined"
              @blur="validate"
              @keydown.enter="validate"
              @input="error = ''"
            />
          </label>
          <p v-if="confirmError" id="password-mismatch" role="alert">{{ confirmError }}</p>
        </template>
        <p v-if="error" role="alert">{{ error }}</p>
        <button class="action" :disabled="busy">{{ verify ? '确认验证' : '保存' }}</button>
      </form>
      <p v-if="done" role="status">
        {{ verify ? '邮箱已验证。' : '密码已设置，请返回原登录入口重新登录。' }}
      </p>
    </section>
  </main>
</template>
<style scoped>
main {
  display: grid;
  place-items: center;
  min-height: 100dvh;
}
h1 {
  --brand-size: 26px;
  display: flex;
  justify-content: center;
}
.entries {
  display: flex;
  justify-content: center;
  margin-top: 24px;
}
.legacy,
label {
  display: grid;
  gap: 12px;
}
.password h2 {
  margin-bottom: 16px;
}
.password,
.legacy {
  margin-top: 24px;
  padding: 28px;
  background: var(--surface);
  width: min(92vw, 420px);
  border-radius: var(--radius);
  border: 1px solid var(--line);
}
input {
  height: var(--control);
  border-radius: 7px;
  border: 1px solid var(--line);
  padding: 0 10px;
}
button {
  background: var(--primary);
  border-color: var(--primary);
  color: white;
}
p {
  color: var(--muted);
}
[role='alert'] {
  color: var(--danger);
}
[role='status'] {
  margin-top: 24px;
}
</style>
