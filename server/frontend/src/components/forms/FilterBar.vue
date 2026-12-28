<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElInput } from 'element-plus'
import { Search } from 'lucide-vue-next'
import ActionButton from '@/components/actions/ActionButton.vue'
defineProps<{ placeholder: string; busy?: boolean }>()
const text = defineModel<string>({ required: true })
const emit = defineEmits<{ query: [keyword: string]; reset: [] }>()
const { t } = useI18n()
const controls = ref<HTMLElement>()
let applied = text.value.trim()
function submit() {
  applied = text.value.trim()
  emit('query', applied)
}
function blur(event: FocusEvent) {
  if (event.relatedTarget instanceof Node && controls.value?.contains(event.relatedTarget)) return
  if (applied !== text.value.trim()) submit()
}
function clear() {
  // Element Plus emits clear before the parent model has rendered its new value.
  applied = ''
  emit('query', '')
}
function reset() {
  applied = ''
  text.value = ''
  emit('reset')
}
</script>
<template>
  <form role="search" @submit.prevent="submit">
    <ElInput
      v-model="text"
      :placeholder="placeholder"
      :aria-label="placeholder"
      :disabled="busy"
      clearable
      @blur="blur"
      @clear="clear"
    >
      <template #prefix><Search :size="16" /></template>
    </ElInput>
    <slot />
    <div ref="controls" @mousedown.prevent>
      <ActionButton :label="t('common.search')" kind="primary" :busy="busy" submit />
      <ActionButton :label="t('common.reset')" :disabled="busy" @click="reset" />
    </div>
    <div v-if="$slots.tools" class="tools"><slot name="tools" /></div>
  </form>
</template>
<style scoped>
form,
div {
  display: flex;
  align-items: center;
  gap: var(--action-gap);
  flex-wrap: wrap;
}
form {
  padding: 16px 20px;
}
form > .el-input {
  width: min(100%, 330px);
}
.tools {
  margin-left: auto;
}
@media (min-width: 801px) and (max-width: 1280px) {
  form > .el-input {
    width: 22vw;
  }
}
</style>
