<script setup lang="ts">
import { computed, nextTick, ref, useId, watch } from 'vue'
import { ElInput, ElMessage } from 'element-plus'
import { api, type Profile, type ProfilePatch } from '@/api/identity/accounts'
import ActionButton from '@/components/actions/ActionButton.vue'
import FormDialog from '@/components/forms/FormDialog.vue'
import { useEmailCountdown } from '@/composables/useEmailCountdown'
import { validCode } from '@/shared/email'
import { message } from '@/shared/identityMessage'
import { displayName } from './validation'
import { useEmailAvailability } from './useEmailAvailability'
import { useIdentity } from './session'

const auth = useIdentity()
const open = ref(false),
  busy = ref(false),
  sending = ref(false)
const profile = ref<Profile>()
const name = ref(''),
  email = ref(''),
  code = ref(''),
  current = ref('')
const sentTo = ref(''),
  error = ref(''),
  nameError = ref(''),
  emailError = ref('')
const id = useId()
const codeInput = ref<InstanceType<typeof ElInput>>()
const { remaining, start, reset } = useEmailCountdown()
const address = computed(() => email.value.trim().toLowerCase())
const verified = computed(
  () => !!address.value && address.value === profile.value?.email.toLowerCase(),
)
const pending = computed(
  () =>
    !!address.value &&
    !profile.value?.email &&
    address.value === profile.value?.pendingEmail.toLowerCase(),
)
const verifying = computed(
  () => !!address.value && !verified.value && address.value === sentTo.value,
)
const {
  check: checkAddress,
  problem,
  taken,
} = useEmailAvailability(
  () => (open.value && !verified.value && !pending.value ? email.value : ''),
  'profile',
)
const locked = computed(() => busy.value || sending.value)

watch(address, () => {
  code.value = current.value = emailError.value = error.value = ''
})
function clear() {
  profile.value = undefined
  name.value = email.value = sentTo.value = code.value = current.value = ''
  error.value = emailError.value = nameError.value = ''
  reset()
}
async function show() {
  if (busy.value) return
  clear()
  busy.value = true
  try {
    const data = await api.profile()
    profile.value = data
    name.value = data.displayName
    email.value = data.email || data.pendingEmail
    open.value = true
  } catch (e) {
    ElMessage.error(message(e))
  } finally {
    busy.value = false
  }
}
defineExpose({ show })

function checkName() {
  const result = displayName(name.value)
  nameError.value = result.error ? message(result.error) : ''
  return result.value
}
async function send() {
  if (locked.value || remaining.value || !address.value || verified.value || taken.value) return
  sending.value = true
  error.value = ''
  try {
    if (!(await checkAddress())) return
    emailError.value = ''
    await api.profileCode({ email: email.value.trim() })
    sentTo.value = address.value
    code.value = ''
    start()
  } catch (e) {
    emailError.value = message(e)
  } finally {
    sending.value = false
  }
  if (verifying.value) {
    await nextTick()
    codeInput.value?.focus()
  }
}

async function save() {
  if (!profile.value || locked.value) return
  const value = checkName()
  if (!value || taken.value) return
  const data: ProfilePatch = {}
  if (value !== profile.value.displayName) data.displayName = value
  if (verifying.value) {
    if (!validCode(code.value)) {
      error.value = '请输入 6 位数字验证码'
      return
    }
    if (!pending.value && !current.value) {
      error.value = '请输入当前密码'
      return
    }
    data.email = email.value.trim()
    data.code = code.value
    if (!pending.value) data.currentPassword = current.value
  } else if (address.value && !verified.value && !pending.value) {
    emailError.value = '请先验证新邮箱，或清空邮箱后只保存姓名'
    return
  }
  if (!data.displayName && !data.email) {
    open.value = false
    clear()
    return
  }
  busy.value = true
  error.value = ''
  try {
    if (data.email && !(await checkAddress())) return
    const saved = await api.updateProfile(profile.value.revision, data)
    if (auth.account) {
      auth.account.displayName = saved.displayName
      auth.account.revision = saved.revision
    }
    open.value = false
    clear()
    ElMessage.success('个人信息已保存')
    await auth.refresh().catch((e) => ElMessage.error(message(e)))
  } catch (e) {
    error.value =
      e instanceof Error && e.message === 'revision_conflict'
        ? '个人信息已变更，请关闭后重新打开'
        : message(e)
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <FormDialog
    v-model="open"
    title="个人信息"
    :busy="locked"
    :confirm-disabled="taken"
    @confirm="save"
    @update:model-value="clear"
  >
    <div class="profile-fields">
      <label>
        姓名
        <ElInput
          v-model="name"
          aria-label="姓名"
          :disabled="locked"
          :aria-invalid="!!nameError"
          autocomplete="name"
          @input="nameError = ''"
          @blur="checkName"
          @keydown.enter="checkName"
        />
        <small v-if="nameError" role="alert">{{ nameError }}</small>
      </label>
      <div class="field">
        <label :for="id">邮箱（选填）</label>
        <div class="email-row">
          <ElInput
            :id="id"
            v-model="email"
            type="email"
            aria-label="邮箱"
            autocomplete="email"
            placeholder="请输入邮箱地址"
            :disabled="locked"
            :aria-invalid="!!(problem || emailError)"
            @blur="checkAddress"
            @keydown.enter="checkAddress"
          />
          <span v-if="verified" class="verified">已验证</span>
          <ActionButton
            v-else-if="address"
            :label="remaining ? remaining + ' 秒后重发' : '发送验证码'"
            :busy="sending"
            :disabled="locked || !!remaining || taken"
            @click="send"
          />
        </div>
        <small v-if="problem || emailError" role="alert">{{ problem || emailError }}</small>
        <small v-else-if="verifying" role="status">验证码已发送，10 分钟内有效。</small>
        <small v-else-if="pending">邮箱待验证，可直接保存姓名。</small>
        <small v-else-if="!address && (profile?.email || profile?.pendingEmail)">
          留空只保存姓名，原邮箱保持不变。
        </small>
        <small v-else-if="!verified && profile?.email">
          {{ profile.email }} 已验证，验证新邮箱前仍然有效。
        </small>
      </div>
      <template v-if="verifying">
        <label>
          验证码
          <ElInput
            ref="codeInput"
            v-model="code"
            aria-label="验证码"
            inputmode="numeric"
            autocomplete="one-time-code"
            :maxlength="6"
            placeholder="6 位数字"
            :disabled="locked"
            @input="error = ''"
          />
        </label>
        <label v-if="!pending">
          当前密码
          <ElInput
            v-model="current"
            aria-label="当前密码"
            type="password"
            show-password
            autocomplete="current-password"
            :placeholder="profile?.email ? '更换邮箱需要验证当前密码' : '绑定邮箱需要验证当前密码'"
            :disabled="locked"
            @input="error = ''"
          />
        </label>
      </template>
      <small v-if="error" role="alert">{{ error }}</small>
    </div>
  </FormDialog>
</template>
<style scoped>
.profile-fields,
.field,
.profile-fields > label {
  display: grid;
  min-width: 0;
  gap: 6px;
}
.profile-fields {
  gap: 16px;
}
.email-row {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}
.email-row .el-input {
  flex: 1;
  min-width: 0;
}
.verified {
  color: var(--positive);
  margin-inline: 4px;
}
small {
  color: var(--muted);
  overflow-wrap: anywhere;
  font-size: 13px;
}
[role='alert'] {
  color: var(--danger);
}
</style>
