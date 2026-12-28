<script setup lang="ts">
import { ElDialog } from 'element-plus'
import { useI18n } from 'vue-i18n'
import { ref } from 'vue'
import ActionButton from '@/components/actions/ActionButton.vue'
const open = defineModel<boolean>({ required: true })
defineProps<{
  title: string
  busy?: boolean
  confirmLabel?: string
  confirmDisabled?: boolean
  cancelLabel?: string
  danger?: boolean
}>()
defineEmits<{ confirm: [] }>()
const { t } = useI18n()
const body = ref<HTMLElement>()
function focus(error = false) {
  const root = body.value
  if (!root || (!error && root.contains(document.activeElement))) return
  root
    .querySelector<HTMLElement>(
      error
        ? '[aria-invalid=true], .is-error input'
        : 'input:not(:disabled),textarea:not(:disabled)',
    )
    ?.focus()
}
defineExpose({ focusError: () => focus(true) })
</script>
<template>
  <ElDialog
    v-model="open"
    :title="title"
    align-center
    width="min(520px,94vw)"
    :close-on-click-modal="false"
    destroy-on-close
    :show-close="!busy"
    :close-on-press-escape="!busy"
    @opened="focus()"
  >
    <div ref="body" class="fields"><slot /></div>
    <template #footer>
      <ActionButton
        :label="cancelLabel ?? t('common.cancel')"
        :disabled="busy"
        @click="open = false"
      />
      <ActionButton
        :label="confirmLabel ?? t('common.save')"
        :kind="danger ? 'danger' : 'primary'"
        :busy="busy"
        :disabled="confirmDisabled"
        @click="$emit('confirm')"
      />
    </template>
  </ElDialog>
</template>
<style scoped>
.fields {
  max-height: calc(100dvh - 190px);
  overflow: auto;
  padding: 4px 8px;
}
</style>
