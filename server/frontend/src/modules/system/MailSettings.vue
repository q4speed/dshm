<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { ElInput, ElSelect, ElOption, ElMessage } from 'element-plus'
import ActionButton from '@/components/actions/ActionButton.vue'
import PageState from '@/components/feedback/PageState.vue'
import { settings, failure, type MailView, type MailInput } from '@/api/system/settings'
const saved = ref<MailView>()
function draft(m?: MailView) {
  return {
    host: m?.host ?? '',
    // Older servers may return a suggested port even before SMTP is configured.
    port: m?.host && m.port > 0 ? String(m.port) : '',
    encryption: m?.encryption ?? 'STARTTLS',
    sender: m?.sender ?? '',
    username: m?.username ?? '',
    password: '',
  }
}
const form = ref(draft()),
  task = ref<'save' | 'test'>(),
  failed = ref(false),
  error = ref('')
const busy = computed(() => !!task.value)
const dirty = computed(
  () => !!saved.value && JSON.stringify(form.value) !== JSON.stringify(draft(saved.value)),
)
const retain = computed(
  () =>
    saved.value?.passwordSet &&
    form.value.host.trim().toLowerCase() === saved.value.host &&
    Number(form.value.port) === saved.value.port &&
    form.value.encryption === saved.value.encryption &&
    form.value.username.trim() === saved.value.username,
)
function reset() {
  form.value = draft(saved.value)
  error.value = ''
}
async function load() {
  failed.value = false
  try {
    saved.value = await settings.mail()
    reset()
  } catch {
    failed.value = true
  }
}
function validate(): MailInput | undefined {
  const f = form.value
  const host = f.host.trim().toLowerCase(),
    sender = f.sender.trim(),
    username = f.username.trim()
  const port = Number(f.port)
  function problem(text: string) {
    error.value = text
    return undefined
  }
  if (!host || host.length > 253) return problem('请输入有效的 SMTP 主机名或 IP 地址')
  if (host.includes(':')) {
    try {
      new URL('https://[' + host + ']/')
    } catch {
      return problem('请输入有效的 IPv6 地址')
    }
  } else if (!host.split('.').every((v) => /^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$/.test(v)))
    return problem('请输入有效的 SMTP 主机名或 IP 地址')
  if (!f.port.trim()) return problem('请输入 SMTP 端口')
  if (!/^[0-9]+$/.test(f.port) || port < 1 || port > 65535)
    return problem('端口应为 1 至 65535 的整数')
  if (!/^[^\s@<>]+@[^\s@<>]+$/.test(sender) || sender.length > 254)
    return problem('请输入有效的发件邮箱')
  if (!username && f.password) return problem('请填写认证账号，或同时清空账号和密码')
  if (username && !f.password && !retain.value)
    return problem('首次配置或更改服务器、端口、加密方式、认证账号后，请重新输入认证密码')
  if (username.length > 254 || f.password.length > 1024) return problem('认证账号或密码过长')
  return { host, port, sender, username, encryption: f.encryption, password: f.password }
}
async function submit(test = false) {
  if (!saved.value || busy.value || (!test && !dirty.value)) return
  error.value = ''
  const data = validate()
  if (!data) return
  task.value = test ? 'test' : 'save'
  try {
    if (test) {
      await settings.testMail(data, saved.value.revision)
      ElMessage.success(
        saved.value.mailpit ? '测试邮件已送达 Mailpit' : '测试邮件已发送至发件邮箱，配置未保存',
      )
    } else {
      saved.value = await settings.saveMail(data, saved.value.revision)
      reset()
      ElMessage.success('邮件设置已保存')
    }
  } catch (e) {
    error.value =
      test && saved.value?.mailpit && e instanceof Error && e.message === 'mail_unavailable'
        ? 'Mailpit 投递失败，请检查开发环境的 dev.mail 配置和收件服务'
        : failure(e)
  } finally {
    task.value = undefined
  }
}
onMounted(load)
defineExpose({ dirty, busy })
</script>
<template>
  <PageState v-if="!saved" :state="failed ? 'failed' : 'loading'" @retry="load" />
  <form v-else autocomplete="off" novalidate @submit.prevent="submit()" @input="error = ''">
    <h2>邮件服务</h2>
    <p v-if="saved.mailpit">
      <strong class="dev-label">开发环境</strong>
      设置可以正常保存。所有邮件（含测试邮件）仅发送到 Mailpit，不使用此处的 SMTP 配置。
    </p>
    <p v-else>
      内网 SMTP
      用于用户主动验证邮箱、找回密码，以及管理员重置密码后向已验证邮箱发送一次性密码。测试邮件将发送至发件邮箱，不会保存当前配置。
    </p>
    <div class="fields">
      <div class="field">
        <label class="required" for="smtp-host">服务器</label>
        <ElInput
          id="smtp-host"
          v-model="form.host"
          :disabled="busy"
          placeholder="SMTP 主机名或 IP"
        />
      </div>
      <div class="field">
        <label class="required" for="smtp-port">端口</label>
        <ElInput
          id="smtp-port"
          v-model="form.port"
          :disabled="busy"
          inputmode="numeric"
          placeholder="请输入端口"
        />
      </div>
      <div class="field">
        <label for="smtp-tls">传输加密</label>
        <ElSelect
          id="smtp-tls"
          v-model="form.encryption"
          aria-label="传输加密"
          :disabled="busy"
          @change="error = ''"
        >
          <ElOption value="TLS" />
          <ElOption value="STARTTLS" />
        </ElSelect>
      </div>
      <div class="field">
        <label class="required" for="sender">发件邮箱</label>
        <ElInput id="sender" v-model="form.sender" :disabled="busy" />
      </div>
      <div class="field">
        <label for="smtp-user">认证账号</label>
        <ElInput
          id="smtp-user"
          v-model="form.username"
          :disabled="busy"
          placeholder="无需认证时留空"
        />
      </div>
      <div class="field">
        <label for="smtp-password">认证密码</label>
        <ElInput
          id="smtp-password"
          v-model="form.password"
          :disabled="busy"
          type="password"
          :placeholder="retain ? '已设置，留空不修改' : '请输入认证密码'"
          autocomplete="new-password"
        />
      </div>
    </div>
    <p v-if="error" role="alert">{{ error }}</p>
    <footer>
      <ActionButton
        label="测试发送"
        :busy="task === 'test'"
        :disabled="busy"
        @click="submit(true)"
      />
      <div class="actions">
        <ActionButton label="取消" :disabled="!dirty || busy" @click="reset" />
        <ActionButton
          label="保存"
          kind="primary"
          submit
          :busy="task === 'save'"
          :disabled="!dirty || busy"
        />
      </div>
    </footer>
  </form>
</template>
<style scoped>
.dev-label {
  color: var(--primary);
  margin-right: 6px;
}
.fields {
  display: grid;
  margin-top: 24px;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 16px 32px;
  max-width: 1080px;
}
.field {
  display: grid;
  grid-template-columns: 76px minmax(0, 1fr);
  gap: 6px 12px;
  align-items: center;
}
label {
  font-weight: 500;
}
.required::before {
  content: '*';
  color: var(--danger);
  margin-right: 5px;
}
@media (max-width: 1024px) {
  .fields {
    grid-template-columns: minmax(0, 1fr);
    max-width: 580px;
  }
}
@media (max-width: 560px) {
  .field {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
