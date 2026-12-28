<script setup lang="ts">
import { nextTick, ref, shallowRef } from 'vue'
import { ElDropdown, ElDropdownMenu, ElDropdownItem, ElInput, ElMessage } from 'element-plus'
import { ChevronDown } from 'lucide-vue-next'
import FormDialog from '@/components/forms/FormDialog.vue'
import { api } from '@/api/identity/accounts'
import { message } from '@/shared/identityMessage'
import PasswordFields from './PasswordFields.vue'
import type ProfileDialog from './ProfileDialog.vue'
import { useIdentity } from './session'

const auth = useIdentity()
const fields = ref<InstanceType<typeof PasswordFields>>()
const profileComponent = shallowRef<typeof ProfileDialog>()
const profile = ref<InstanceType<typeof ProfileDialog>>()
const open = ref(false),
  busy = ref(false),
  password = ref(''),
  confirm = ref(''),
  current = ref(''),
  error = ref('')

function clear() {
  password.value = confirm.value = current.value = error.value = ''
}

async function select(key: string) {
  if (key === '个人信息') {
    try {
      if (!profileComponent.value) {
        profileComponent.value = (await import('./ProfileDialog.vue')).default
        await nextTick()
      }
      await profile.value?.show()
    } catch {
      ElMessage.error('无法加载个人信息，请刷新页面后重试')
    }
    return
  }
  if (key === '退出登录') {
    try {
      await api.logout()
      auth.account = undefined
    } catch (e) {
      ElMessage.error(message(e))
    }
    return
  }
  clear()
  open.value = true
}

async function save() {
  if (busy.value || !fields.value?.validate()) return
  if (!current.value) {
    error.value = '请输入当前密码'
    return
  }
  if (password.value.normalize() === current.value.normalize()) {
    error.value = message('password_reused')
    return
  }
  busy.value = true
  try {
    await api.password({
      currentPassword: current.value,
      password: password.value,
      confirmPassword: confirm.value,
    })
    open.value = false
    clear()
    auth.account = undefined
    ElMessage.success('修改成功，请重新登录')
  } catch (e) {
    error.value = message(e)
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <span v-if="auth.preview">布局预览</span>
  <ElDropdown v-else trigger="click" @command="select">
    <button class="profile">
      <b>{{ auth.account?.displayName.slice(0, 1) }}</b>
      <span>{{ auth.account?.displayName }}</span>
      <ChevronDown :size="14" />
    </button>
    <template #dropdown>
      <ElDropdownMenu>
        <ElDropdownItem
          v-for="v in ['个人信息', '修改密码', '退出登录']"
          :key="v"
          :command="v"
          :divided="v === '退出登录'"
        >
          {{ v }}
        </ElDropdownItem>
      </ElDropdownMenu>
    </template>
  </ElDropdown>
  <component :is="profileComponent" v-if="profileComponent" ref="profile" />
  <FormDialog
    v-model="open"
    title="修改密码"
    :busy="busy"
    @confirm="save"
    @update:model-value="clear"
  >
    <div class="profile-form">
      <label>
        当前密码
        <ElInput
          v-model="current"
          aria-label="当前密码"
          :disabled="busy"
          type="password"
          autocomplete="current-password"
          show-password
          @input="error = ''"
        />
      </label>
      <PasswordFields
        ref="fields"
        v-model:password="password"
        v-model:confirm="confirm"
        @update:password="error = ''"
        @update:confirm="error = ''"
      />
      <p v-if="error" role="alert">{{ error }}</p>
    </div>
  </FormDialog>
</template>
<style scoped>
.profile {
  display: flex;
  align-items: center;
  gap: 8px;
}
.profile b {
  display: grid;
  place-items: center;
  border-radius: 50%;
  width: 30px;
  height: 30px;
  background: var(--primary);
  color: white;
}
.profile span {
  max-width: 130px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.profile-form {
  display: grid;
  gap: 16px;
}
.profile-form label {
  display: grid;
  gap: 6px;
}
[role='alert'] {
  color: var(--danger);
}
@media (max-width: 800px) {
  .profile span {
    display: none;
  }
}
</style>
