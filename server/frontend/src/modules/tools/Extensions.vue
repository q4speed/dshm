<script setup lang="ts">
import { ref, computed, onBeforeUnmount } from 'vue'
import { useRoute, useRouter, onBeforeRouteLeave, onBeforeRouteUpdate } from 'vue-router'
import { api, message } from '@/api/tools/extensions'
import { provideCatalog, fromServer } from './store'
import { categories, type Category } from './extensions'
import Market from './Market.vue'
import ExtensionEditor from './extensions/ExtensionEditor.vue'
import PageState from '@/components/feedback/PageState.vue'
import ConfirmAction from '@/components/feedback/ConfirmAction.vue'
defineOptions({ name: 'ExtensionManagement' })
const tools = provideCatalog(),
  loading = ref(true),
  error = ref('')
const route = useRoute(),
  router = useRouter()
const category = computed<Category>(() =>
  typeof route.query.tab === 'string' && Object.hasOwn(categories, route.query.tab)
    ? (route.query.tab as Category)
    : 'skills',
)
const edit = computed(() =>
  category.value === 'connectors' && typeof route.query.edit === 'string' ? route.query.edit : '',
)
const editor = ref<InstanceType<typeof ExtensionEditor>>()
const controller = new AbortController()
onBeforeUnmount(() => controller.abort())
async function load() {
  loading.value = true
  error.value = ''
  try {
    tools.value = (await api.list(controller.signal)).items.map(fromServer)
  } catch (e) {
    error.value = message(e)
  } finally {
    loading.value = false
  }
}
void load()
const leaving = ref(false)
let resolve: ((ok: boolean) => void) | undefined
function guard() {
  if (editor.value?.busy || resolve) return false
  if (!editor.value?.dirty) return true
  leaving.value = true
  return new Promise<boolean>((r) => (resolve = r))
}
function reply(ok: boolean) {
  leaving.value = false
  if (ok) editor.value?.discard()
  resolve?.(ok)
  resolve = undefined
}
onBeforeRouteLeave(guard)
onBeforeRouteUpdate(guard)
function go(tab: Category, id?: string) {
  void router.push({ query: { tab, edit: id } })
}
</script>
<template>
  <div class="extensions-page">
    <PageState v-if="loading" state="loading" />
    <PageState v-else-if="error" state="failed" :message="error" @retry="load" />
    <PageState
      v-else-if="
        edit && edit !== 'new' && !tools.some((t) => t.id === edit && t.perm === 'connectors')
      "
      state="failed"
      message="未找到此连接器，返回列表重试"
      @retry="go(category)"
    />
    <ExtensionEditor
      v-else-if="edit"
      :id="edit === 'new' ? undefined : edit"
      :key="edit"
      ref="editor"
      @back="go(category)"
    />
    <Market v-else :category="category" @go="go" />
    <ConfirmAction
      :model-value="leaving"
      title="放弃更改？"
      impact="尚未保存的连接器配置将丢失。"
      confirm-label="放弃"
      danger
      @update:model-value="reply(false)"
      @confirm="reply(true)"
    />
  </div>
</template>
