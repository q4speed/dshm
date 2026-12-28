<script setup lang="ts">
import { TriangleAlert } from 'lucide-vue-next'
import FormDialog from '@/components/forms/FormDialog.vue'
const open = defineModel<boolean>({ required: true })
defineProps<{
  title: string
  impact: string
  confirmLabel: string
  danger?: boolean
  busy?: boolean
}>()
defineEmits<{ confirm: [] }>()
</script>
<template>
  <FormDialog
    v-model="open"
    :title="title"
    :confirm-label="confirmLabel"
    :danger="danger"
    :busy="busy"
    @confirm="$emit('confirm')"
  >
    <p>
      <TriangleAlert :size="19" aria-hidden="true" />
      {{ impact }}
    </p>
    <slot />
  </FormDialog>
</template>
<style scoped>
p {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  overflow-wrap: anywhere;
}
svg {
  color: var(--danger);
}
</style>
