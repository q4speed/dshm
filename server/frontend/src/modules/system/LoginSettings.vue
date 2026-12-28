<script setup lang="ts">
import { computed, ref, onMounted } from 'vue'
import { ElInput, ElMessage } from 'element-plus'
import ActionButton from '@/components/actions/ActionButton.vue'
import PageState from '@/components/feedback/PageState.vue'
import { settings, failure, type LoginView } from '@/api/system/settings'
const choices = [7, 30, 90, 'permanent', 'custom'] as const
type Choice = (typeof choices)[number]
const saved = ref<LoginView>(),
  choice = ref<Choice>(30),
  custom = ref('')
const busy = ref(false),
  failed = ref(false),
  error = ref('')
const days = computed(() =>
  choice.value === 'custom'
    ? Number(custom.value)
    : choice.value === 'permanent'
      ? undefined
      : choice.value,
)
const valid = computed(
  () =>
    choice.value !== 'custom' ||
    (/^[1-9]\d*$/.test(custom.value) && Number(custom.value) <= 2900000),
)
const dirty = computed(() => !!saved.value && (!valid.value || days.value !== saved.value.days))
const shorter = computed(
  () =>
    valid.value &&
    days.value !== undefined &&
    (saved.value?.permanent || days.value < (saved.value?.days ?? 0)),
)
function label(value: number | string) {
  return value === 'permanent' ? '永久' : value === 'custom' ? '自定义' : value + ' 天'
}
function select(item: Choice) {
  choice.value = item
  error.value = ''
}
function reset() {
  const d = saved.value?.days
  choice.value = d === undefined ? 'permanent' : d === 7 || d === 30 || d === 90 ? d : 'custom'
  custom.value = choice.value === 'custom' ? String(d) : ''
  error.value = ''
}
async function load() {
  failed.value = false
  try {
    saved.value = await settings.login()
    reset()
  } catch {
    failed.value = true
  }
}
function check() {
  error.value = valid.value ? '' : '请输入 1 至 2900000 之间的整数天数'
  return valid.value
}
async function save() {
  if (busy.value || !dirty.value || !saved.value || !check()) return
  busy.value = true
  try {
    saved.value = await settings.saveLogin(
      days.value === undefined ? { permanent: true } : { permanent: false, days: days.value },
      saved.value.revision,
    )
    reset()
    ElMessage.success('登录设置已保存')
  } catch (e) {
    error.value = failure(e)
  } finally {
    busy.value = false
  }
}
onMounted(load)
defineExpose({ dirty, busy })
</script>
<template>
  <PageState v-if="!saved" :state="failed ? 'failed' : 'loading'" @retry="load" />
  <form v-else novalidate @submit.prevent="save">
    <h2 id="duration-title">登录保留时长</h2>
    <p>适用于本服务端的所有账号，包括管理员。用户勾选“记住我”后，可在有效期内免登录。</p>
    <div class="duration" role="group" aria-labelledby="duration-title">
      <button
        v-for="item in choices"
        :key="item"
        type="button"
        :aria-pressed="choice === item"
        :disabled="busy"
        @click="select(item)"
      >
        {{ label(item) }}
      </button>
    </div>
    <div v-if="choice === 'custom'" class="custom">
      <ElInput
        v-model="custom"
        inputmode="numeric"
        placeholder="输入正整数"
        aria-label="自定义天数"
        :disabled="busy"
        :aria-invalid="!!error"
        @input="error = ''"
        @blur="check"
      >
        <template #append>天</template>
      </ElInput>
    </div>
    <p v-if="error" role="alert">{{ error }}</p>
    <p v-else-if="shorter" class="warn">保存后立即按新时长检查已有登录，超时的用户需要重新登录。</p>
    <p v-else>
      {{
        choice === 'permanent'
          ? '永久登录仍可通过退出、禁用账号或撤销登录来终止。'
          : '从登录成功时起算，使用期间不自动延长。'
      }}{{ dirty && valid ? '延长时长从下次登录生效。' : '' }}
    </p>
    <footer>
      <span role="status">当前生效 {{ label(saved.days ?? 'permanent') }}</span>
      <div class="actions">
        <ActionButton label="取消" :disabled="!dirty || busy" @click="reset" />
        <ActionButton label="保存" kind="primary" submit :busy="busy" :disabled="!dirty" />
      </div>
    </footer>
  </form>
</template>
<style scoped>
.duration {
  display: inline-flex;
  padding: 2px;
  gap: 2px;
  border: 1px solid var(--el-border-color);
  border-radius: 7px;
  margin: 20px 0 4px;
}
.duration button {
  min-width: 78px;
  padding: 6px 15px;
  border-radius: 5px;
}
.duration button[aria-pressed='true'] {
  background: var(--tint);
  color: var(--primary);
  font-weight: 550;
}
.duration button:hover {
  color: var(--primary);
}
.custom {
  max-width: 208px;
  margin: 12px 0;
}
form p.warn {
  color: #99520b;
}
@media (max-width: 560px) {
  .duration {
    display: flex;
  }
  .duration button {
    min-width: 0;
    flex: auto;
    font-size: 13px;
    padding: 6px 3px;
  }
}
</style>
