<script setup lang="ts">
import { computed, nextTick, reactive, ref, watch } from 'vue'
import { ElInput, ElSelect, ElOption, ElSwitch, ElMessage } from 'element-plus'
import {
  api,
  type ManagedAccount,
  type Create,
  type Issued,
  type Patch,
} from '@/api/identity/accounts'
import { useResetDelivery, deliveryMessage } from './useResetDelivery'
import { message } from '@/shared/identityMessage'
import FormDialog from '@/components/forms/FormDialog.vue'
import ConfirmAction from '@/components/feedback/ConfirmAction.vue'
import ActionButton from '@/components/actions/ActionButton.vue'
import StatusText from '@/components/data/StatusText.vue'
import { displayName, newLoginName } from './validation'
import { useEmailAvailability } from './useEmailAvailability'
import { timestamp, useIdentity } from './session'

const props = defineProps<{ soleAdminId?: string }>()
const emit = defineEmits<{ saved: [] }>()
const auth = useIdentity()
const row = ref<ManagedAccount>(),
  issued = ref<Issued>()
const delivery = useResetDelivery(issued)
const open = ref(false),
  confirming = ref(false),
  busy = ref(false),
  error = ref(''),
  mode = ref('')
const action = ref(''),
  impact = ref(''),
  requireChange = ref(false)
const form = reactive<Create>({
  displayName: '',
  loginName: '',
  role: 'user',
  clientAccess: true,
  email: '',
})
const {
  check: checkEmail,
  problem: emailProblem,
  taken: emailTaken,
} = useEmailAvailability(
  () => (open.value && mode.value === 'create' ? (form.email ?? '') : ''),
  'create',
)
const protectedAdmin = computed(() => !!row.value && row.value.id === props.soleAdminId)
// The periodic refresh can discover that another admin just lost access.
watch(protectedAdmin, (locked) => {
  if (!locked) return
  if (mode.value === 'edit') form.role = 'admin'
  if (confirming.value && (mode.value === 'toggle' || mode.value === 'remove')) {
    confirming.value = false
    ElMessage.warning(message('last_admin'))
  }
})
const title = computed(
  () =>
    ({
      create: '新增账号',
      edit: '编辑账号',
      detail: '账号详情',
      issued: issued.value?.uses === 3 ? '初始密码' : '一次性密码',
    })[mode.value] ?? '',
)
const validity = computed(() => {
  const x = issued.value
  if (!x) return ''
  const limit = x.uses === 3 ? '72 小时内最多使用 3 次' : '24 小时内仅可使用 1 次'
  return limit + '，截止到 ' + timestamp(x.expiresAt) + '。必须先设置新密码才能使用其他功能。'
})
watch(open, (v) => {
  if (!v) {
    issued.value = undefined
    error.value = ''
  }
})
const fallback = ref<HTMLTextAreaElement>()
const notice = computed(() => {
  const x = issued.value
  if (!x) return ''
  return `账号「${x.loginName}」的${title.value}为「${x.password}」。\n${validity.value}请勿转发。`
})
async function copy() {
  const current = issued.value
  if (!current) return
  error.value = ''
  try {
    await navigator.clipboard.writeText(notice.value)
    ElMessage.success('已复制账号、密码和使用说明，请单独交付本人')
  } catch {
    if (issued.value !== current) return
    error.value = '无法访问剪贴板，请手动复制下方的完整通知'
    await nextTick()
    fallback.value?.select()
  }
}
function edit(r?: ManagedAccount) {
  row.value = r
  Object.assign(form, {
    loginName: r?.loginName ?? '',
    displayName: r?.displayName ?? '',
    role: r?.role ?? 'user',
    clientAccess: r?.clientAccess ?? true,
    email: '',
  })
  requireChange.value = r?.mustChangePassword ?? false
  mode.value = r ? 'edit' : 'create'
  error.value = ''
  open.value = true
}
function ask(k: string, r: ManagedAccount) {
  const actions: Record<string, [string, string]> = {
    reset: [
      '重置密码',
      '请先核实本人身份。原密码、旧验证码和全部登录将立即失效。一次性密码在 24 小时内有效，可立即复制。' +
        (r.email || r.emailHint
          ? '系统还会将同一密码发送至已验证邮箱。'
          : '该账号没有已验证邮箱，请单独交给本人。'),
    ],
    remove: [
      '永久删除',
      '永久删除账号及其凭据，所有登录立即失效，无法恢复。历史统计和必要审计保留。如需暂时停止使用，请选择禁用。',
    ],
    toggle: r.enabled
      ? ['禁用', '所有登录和未完成凭据将失效。重新启用不会恢复原登录。']
      : ['启用', '账号将恢复登录资格，原登录不会恢复。'],
    revoke: ['撤销登录', '该账号的所有客户端登录将立即失效，包括已记住的登录。'],
  }
  const value = actions[k]
  if (!value) return
  row.value = r
  open.value = false
  mode.value = k
  action.value = value[0]
  impact.value = value[1]
  confirming.value = true
}
async function show(k: string, r: ManagedAccount) {
  if (busy.value) return
  if (k === 'edit') {
    edit(r)
    return
  }
  if (k !== 'detail') {
    ask(k, r)
    return
  }
  busy.value = true
  try {
    row.value = await api.detail(r)
    mode.value = 'detail'
    open.value = true
  } catch (e) {
    ElMessage.error(message(e))
  } finally {
    busy.value = false
  }
}
defineExpose({ show, edit })
function reveal(x: Issued) {
  issued.value = x
  mode.value = 'issued'
  open.value = true
}
async function apply() {
  const r = row.value
  if (!r || busy.value) return
  busy.value = true
  try {
    switch (mode.value) {
      case 'remove':
        await api.remove(r)
        break
      case 'toggle':
        await api.update(r, { enabled: !r.enabled })
        break
      case 'reset':
        reveal(await api.reset(r))
        break
      case 'revoke':
        await api.revoke(r)
        break
      default:
        return
    }
    confirming.value = false
    if (!issued.value) ElMessage.success(action.value + '成功')
    emit('saved')
    if (r.id === auth.account?.id) await auth.refresh()
  } catch (e) {
    if (
      e instanceof Error &&
      ['last_admin', 'revision_conflict', 'not_found'].includes(e.message)
    ) {
      confirming.value = false
      emit('saved')
    }
    ElMessage.error(message(e))
  } finally {
    busy.value = false
  }
}
async function save() {
  if (mode.value === 'issued') {
    await copy()
    return
  }
  if (mode.value === 'detail') {
    edit(row.value)
    return
  }
  if (busy.value) return
  const r = row.value
  const email = form.email?.trim()
  const problem = displayName(form.displayName).error || (!r && newLoginName(form.loginName).error)
  if (problem) {
    error.value = message(problem)
    return
  }
  busy.value = true
  error.value = ''
  try {
    if (!r) {
      if (!(await checkEmail())) return
      const data: Create = {
        ...form,
        loginName: form.loginName.trim(),
        displayName: form.displayName.trim(),
        email: email || undefined,
      }
      reveal(await api.create(data))
    } else {
      const patch: Patch = {}
      if (form.displayName.trim() !== r.displayName) patch.displayName = form.displayName.trim()
      if (form.role !== r.role) patch.role = form.role
      if (form.clientAccess !== r.clientAccess) patch.clientAccess = form.clientAccess
      if (requireChange.value !== r.mustChangePassword)
        patch.mustChangePassword = requireChange.value
      if (Object.keys(patch).length) await api.update(r, patch)
      open.value = false
      if (r.id === auth.account?.id) await auth.refresh()
      ElMessage.success('已保存')
    }
    emit('saved')
  } catch (e) {
    error.value = message(e)
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <FormDialog
    v-model="open"
    :title="title"
    :busy="busy"
    :confirm-disabled="emailTaken"
    :confirm-label="
      mode === 'detail' ? '编辑' : mode === 'issued' ? '复制' : mode === 'create' ? '新增' : '保存'
    "
    :cancel-label="mode === 'detail' || mode === 'issued' ? '关闭' : '取消'"
    @confirm="save"
  >
    <div class="content">
      <template v-if="mode === 'issued' && issued">
        <div class="summary">
          <strong>账号 · {{ issued.loginName }}</strong>
        </div>
        <input
          class="issued-password"
          :aria-label="title"
          :value="issued.password"
          type="text"
          autocomplete="off"
          spellcheck="false"
          readonly
        />
        <p>{{ validity }}</p>
        <p class="hint">
          点击“复制”可复制账号、密码和使用说明。仅需密码时，请选中上方密码手动复制。
        </p>
        <p class="hint">请核实身份后单独交付本人。关闭后无法再次查看。</p>
        <p
          v-if="issued.uses === 1"
          class="hint"
          :class="{ 'delivery-warning': delivery === 'failed' || delivery === 'unknown' }"
          role="status"
        >
          {{ deliveryMessage[delivery] }}
        </p>
      </template>
      <template v-else-if="mode === 'detail' && row">
        <div class="summary">
          <strong>{{ row.displayName }} · {{ row.loginName }}</strong>
          <StatusText :enabled="row.enabled" />
        </div>
        <dl>
          <dt>账号 ID</dt>
          <dd>{{ row.id }}</dd>
          <dt>角色</dt>
          <dd>{{ row.role === 'admin' ? '管理员' : '普通用户' }}</dd>
          <dt>客户端登录</dt>
          <dd>{{ row.clientAccess ? '允许' : '不允许' }}</dd>
          <dt>登录要求</dt>
          <dd>
            {{
              row.passwordKind !== 'regular'
                ? '先设置正式密码'
                : row.mustChangePassword
                  ? '下次登录修改密码'
                  : '正常登录'
            }}
          </dd>
          <dt>已验证邮箱</dt>
          <dd>{{ row.email || row.emailHint || '未绑定' }}</dd>
          <template v-if="row.pendingEmail || row.pendingHint">
            <dt>待验证邮箱</dt>
            <dd>{{ row.pendingEmail || row.pendingHint }}</dd>
          </template>
          <dt>创建时间</dt>
          <dd>{{ timestamp(row.createdAt) }}</dd>
          <dt>最近登录</dt>
          <dd>{{ timestamp(row.lastLoginAt) }}</dd>
          <dt>在线情况</dt>
          <dd>{{ row.online ? '在线' : '离线' }}</dd>
        </dl>
        <div>
          <ActionButton label="撤销登录" @click="ask('revoke', row)" />
        </div>
      </template>
      <template v-else>
        <label>
          登录账号
          <ElInput
            v-model="form.loginName"
            :disabled="!!row"
            aria-label="登录账号"
            autocomplete="off"
            placeholder="3–64 位，创建后不可修改"
          />
        </label>
        <label>
          姓名
          <ElInput v-model="form.displayName" aria-label="姓名" placeholder="请输入姓名" />
        </label>
        <label v-if="!row">
          邮箱（选填）
          <ElInput
            v-model="form.email"
            aria-label="邮箱"
            :disabled="busy"
            :aria-invalid="!!emailProblem"
            placeholder="用户登录后可自行验证邮箱"
            @blur="checkEmail"
            @keydown.enter="checkEmail"
            @input="error = ''"
          />
          <small v-if="emailProblem" role="alert">{{ emailProblem }}</small>
        </label>
        <label>
          角色
          <ElSelect
            v-model="form.role"
            aria-label="角色"
            :disabled="protectedAdmin"
            @change="!row && (form.clientAccess = form.role === 'user')"
          >
            <ElOption label="普通用户" value="user" />
            <ElOption label="管理员" value="admin" />
          </ElSelect>
          <small v-if="protectedAdmin" class="hint">
            这是最后一名有效管理员，不能改为普通用户。
          </small>
        </label>
        <div class="switch">
          允许登录客户端
          <ElSwitch v-model="form.clientAccess" aria-label="允许登录客户端" />
        </div>
        <div v-if="row?.passwordKind === 'regular'" class="switch">
          下次登录时修改密码
          <ElSwitch v-model="requireChange" aria-label="下次登录时修改密码" />
        </div>
        <p v-if="!row" class="hint">
          系统将生成初始密码，72 小时内最多使用 3 次。用户必须先设置正式密码。
        </p>
      </template>
      <p v-if="error" role="alert">{{ error }}</p>
      <textarea
        v-if="mode === 'issued' && issued && error"
        ref="fallback"
        class="notice"
        aria-label="完整通知"
        :value="notice"
        rows="5"
        autocomplete="off"
        spellcheck="false"
        readonly
      />
    </div>
  </FormDialog>
  <ConfirmAction
    v-if="row"
    v-model="confirming"
    :title="action + '账号「' + row.displayName + '（' + row.loginName + '）」？'"
    :impact="impact"
    :confirm-label="action"
    :busy="busy"
    :danger="mode !== 'toggle' || row.enabled"
    @confirm="apply"
  />
</template>
<style scoped>
.content {
  display: grid;
  gap: 16px;
  color: var(--text);
  overflow-wrap: anywhere;
}
label {
  display: grid;
  gap: 6px;
}
.summary,
.switch {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 12px;
}
.summary {
  padding: 16px;
  background: var(--canvas);
  border-radius: 8px;
}
.notice,
.issued-password {
  width: 100%;
  min-width: 0;
  padding: 10px 12px;
  border: 1px solid var(--line);
  border-radius: 7px;
  font:
    500 clamp(14px, 3.6vw, 17px) / 1.5 ui-monospace,
    monospace;
  color: var(--ink);
  background: var(--surface);
  user-select: text;
  cursor: text;
  caret-color: transparent;
}
.notice {
  font: inherit;
  resize: vertical;
}
.hint,
dt {
  color: var(--muted);
}
dl {
  margin: 0;
  display: grid;
  grid-template-columns: 96px 1fr;
  gap: 14px;
}
dd {
  margin: 0;
}
.delivery-warning,
[role='alert'] {
  color: var(--danger);
}
</style>
