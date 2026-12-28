<script setup lang="ts">
import { computed, onMounted, onUnmounted, provide, ref } from 'vue'
import { currentAccountId } from '@/shared/accountContext'
import { ElInput, ElCheckbox } from 'element-plus'
import BrandMark from '@/components/brand/BrandMark.vue'
import ActionButton from '@/components/actions/ActionButton.vue'
import EmailPasswordForm from '@/components/forms/EmailPasswordForm.vue'
import { api, type Session, type PublicPasswordActions } from '@/api/identity/accounts'
import { useIdentity, timestamp } from './session'
import { message } from '@/shared/identityMessage'
import PasswordFields from './PasswordFields.vue'
defineProps<PublicPasswordActions>()
const auth = useIdentity()
provide(
  currentAccountId,
  computed(() => auth.account?.id),
)
const fields = ref<InstanceType<typeof PasswordFields>>()
const loading = ref(!auth.preview),
  busy = ref(false)
const mode = ref<'登录' | '忘记密码' | '设置密码'>('登录')
const name = ref(''),
  password = ref(''),
  confirm = ref(''),
  remember = ref(false)
const setup = ref<Session>()
const error = ref(''),
  notice = ref('')
function change(next: typeof mode.value, info = '') {
  mode.value = next
  password.value = confirm.value = error.value = ''
  notice.value = info
}
function expire() {
  auth.account = undefined
  change('登录')
}
onMounted(async () => {
  if (auth.preview) return
  window.addEventListener('dsh:unauthorized', expire)
  try {
    await auth.refresh()
  } catch (e) {
    if (!(e instanceof Error && e.message === 'unauthorized')) error.value = message(e)
  } finally {
    loading.value = false
  }
})
onUnmounted(() => window.removeEventListener('dsh:unauthorized', expire))
async function submit() {
  if (busy.value) return
  error.value = notice.value = ''
  const loginName = name.value.trim()
  if (mode.value !== '设置密码' && !/^[A-Za-z0-9._-]{3,64}$/.test(loginName)) {
    error.value = message('invalid_login_name')
    return
  }
  busy.value = true
  try {
    if (mode.value === '设置密码') {
      if (!fields.value?.validate()) return
      await api.setup({ password: password.value, confirmPassword: confirm.value })
      password.value = confirm.value = ''
      try {
        await auth.refresh()
      } catch {
        change('登录', '密码已保存，未能恢复登录状态，请使用新密码登录。')
        return
      }
      change('登录')
      setup.value = undefined
      name.value = ''
      remember.value = false
    } else {
      if (!password.value) {
        error.value = '请输入密码'
        return
      }
      const r = await api.login({ loginName, password: password.value, rememberMe: remember.value })
      password.value = ''
      if (r.state === 'setup') {
        setup.value = r
        change('设置密码')
      } else {
        auth.account = r.account
        name.value = ''
        remember.value = false
      }
    }
  } catch (e) {
    error.value =
      mode.value === '设置密码' && e instanceof Error && e.message === 'unauthorized'
        ? '设密会话已失效，请重新登录'
        : message(e)
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <slot v-if="auth.account || auth.preview" />
  <main v-else class="access">
    <div v-if="!loading" class="card">
      <BrandMark />
      <h1>{{ mode === '登录' ? '登录管理控制台' : mode }}</h1>
      <EmailPasswordForm
        v-if="mode === '忘记密码'"
        :send-code="sendCode"
        :save-password="savePassword"
        back="返回登录"
        @cancel="change('登录')"
        @done="change('登录', '密码已设置，请使用新密码登录。')"
      />
      <form v-else @submit.prevent="submit">
        <template v-if="mode === '设置密码'">
          <p>
            请在 {{ timestamp(setup?.expiresAt ?? null) }} 前设置新密码。
            <span v-if="setup?.remainingUses !== undefined">
              临时密码剩余 {{ setup.remainingUses }} 次，可在本页完成设密。
            </span>
          </p>
          <PasswordFields
            ref="fields"
            v-model:password="password"
            v-model:confirm="confirm"
            @update:password="error = ''"
            @update:confirm="error = ''"
          />
        </template>
        <template v-else>
          <label class="field">
            登录账号
            <ElInput
              v-model="name"
              aria-label="登录账号"
              placeholder="请输入登录账号"
              autocomplete="username"
            />
          </label>
          <template v-if="mode === '登录'">
            <label class="field">
              密码
              <ElInput
                v-model="password"
                aria-label="密码"
                placeholder="请输入密码"
                type="password"
                autocomplete="current-password"
                show-password
              />
            </label>
            <div class="extra">
              <ElCheckbox v-model="remember">记住我</ElCheckbox>
              <button type="button" :disabled="busy" @click="change('忘记密码')">忘记密码</button>
            </div>
          </template>
        </template>
        <p v-if="notice" role="status">{{ notice }}</p>
        <p v-if="error" role="alert">{{ error }}</p>
        <ActionButton
          kind="primary"
          :label="mode === '登录' ? '登录' : '保存'"
          submit
          :busy="busy"
        />
        <button v-if="mode === '设置密码'" type="button" :disabled="busy" @click="change('登录')">
          返回登录
        </button>
      </form>
    </div>
  </main>
</template>
<style scoped lang="scss">
.access {
  min-height: 100dvh;
  display: grid;
  place-items: center;
  padding: 18px;
  background: radial-gradient(ellipse at top, var(--tint), var(--canvas) 70%);
}
form,
.card {
  display: grid;
  gap: 18px;
}
.card {
  width: min(416px, 100%);
  padding: clamp(20px, 4vw, 36px);
  border-radius: 16px;
  border: 1px solid var(--line);
  background: var(--surface);
  box-shadow: 0 16px 46px #1822390a;
}
.extra {
  display: flex;
  align-items: center;
  gap: 10px;
  justify-content: space-between;
  margin: -6px 0;
}
.field {
  display: grid;
  gap: 6px;
}
button[type='button'] {
  color: var(--primary);
}
p {
  color: var(--muted);
}
[role='alert'] {
  color: var(--danger);
}
</style>
