<script setup lang="ts">
import { computed, ref, onMounted, onBeforeUnmount } from 'vue'
import { useRoute, useRouter, onBeforeRouteLeave, onBeforeRouteUpdate } from 'vue-router'
import PageHeader from '@/components/data/PageHeader.vue'
import FormDialog from '@/components/forms/FormDialog.vue'
import LoginSettings from './LoginSettings.vue'
import MailSettings from './MailSettings.vue'
const route = useRoute(),
  router = useRouter()
const tab = computed(() => (route.query.tab === 'mail' ? 'mail' : 'login'))
const panel = ref<{ dirty: boolean; busy: boolean }>()
const dialog = ref(false)
let pending: ((answer: boolean) => void) | undefined
function answer(discard: boolean) {
  pending?.(discard)
  pending = undefined
  dialog.value = false
}
function guard() {
  if (panel.value?.busy || pending) return false
  if (!panel.value?.dirty) return true
  dialog.value = true
  return new Promise<boolean>((resolve) => {
    pending = resolve
  })
}
onBeforeRouteUpdate((to, from) => to.query.tab === from.query.tab || guard())
onBeforeRouteLeave(guard)
function beforeUnload(e: BeforeUnloadEvent) {
  if (panel.value?.dirty) {
    e.preventDefault()
    e.returnValue = ''
  }
}
onMounted(() => window.addEventListener('beforeunload', beforeUnload))
onBeforeUnmount(() => {
  window.removeEventListener('beforeunload', beforeUnload)
  answer(false)
})
</script>
<template>
  <PageHeader title="系统设置" />
  <nav aria-label="设置分类">
    <button
      v-for="t in ['login', 'mail'] as const"
      :key="t"
      type="button"
      :aria-pressed="tab === t"
      @click="tab !== t && router.push({ query: { tab: t } })"
    >
      {{ t === 'login' ? '登录设置' : '邮件设置' }}
    </button>
  </nav>
  <section :aria-label="tab === 'login' ? '登录设置' : '邮件设置'">
    <LoginSettings v-if="tab === 'login'" ref="panel" />
    <MailSettings v-else ref="panel" />
  </section>
  <FormDialog
    :model-value="dialog"
    title="放弃更改"
    confirm-label="放弃更改"
    cancel-label="继续编辑"
    @update:model-value="answer(false)"
    @confirm="answer(true)"
  >
    当前设置尚未保存，离开后将丢失本次修改。
  </FormDialog>
</template>
<style scoped>
nav {
  display: flex;
  gap: 28px;
  border-bottom: 1px solid var(--line);
}
nav button {
  padding: 6px 1px 11px;
  font-size: 15px;
  font-weight: 500;
  color: var(--muted);
  border-bottom: 3px solid transparent;
  margin-bottom: -1px;
}
nav button[aria-pressed='true'] {
  color: var(--primary);
  border-color: var(--primary);
}
section {
  padding: 20px var(--edge);
  background: var(--surface);
  border: 1px solid var(--line);
  border-radius: var(--radius);
  min-width: 0;
}
section :deep(p) {
  line-height: 1.75;
  color: var(--muted);
  margin-top: 8px;
}
section :deep([role='alert']) {
  color: var(--danger);
  font-size: 13px;
}
section :deep(footer),
section :deep(footer .actions) {
  display: flex;
  flex-wrap: wrap;
  justify-content: flex-end;
  gap: var(--action-gap);
  align-items: center;
}
section :deep(footer) {
  margin-top: 24px;
  padding-top: 16px;
  border-top: 1px solid var(--line);
  font-size: 13px;
  color: var(--muted);
}
section :deep(footer > :first-child) {
  margin-right: auto;
}
</style>
