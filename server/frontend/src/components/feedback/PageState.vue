<script setup lang="ts">
import type { Component } from 'vue'
import { useI18n } from 'vue-i18n'
import { Inbox, SearchX, LockKeyhole, LoaderCircle, CircleAlert } from 'lucide-vue-next'
import ActionButton from '@/components/actions/ActionButton.vue'
const icons = {
  empty: Inbox,
  noMatch: SearchX,
  forbidden: LockKeyhole,
  loading: LoaderCircle,
  failed: CircleAlert,
}
defineProps<{ state: keyof typeof icons; message?: string; icon?: Component }>()
defineEmits<{ retry: [] }>()
const { t } = useI18n()
</script>
<template>
  <div class="state" :role="state === 'failed' ? 'alert' : 'status'">
    <div class="icon">
      <component
        :is="icon ?? icons[state]"
        :size="32"
        :class="{ spin: state === 'loading' }"
        aria-hidden="true"
      />
    </div>
    <p>{{ message ?? t('common.' + state) }}</p>
    <ActionButton v-if="state === 'failed'" :label="t('common.retry')" @click="$emit('retry')" />
    <slot />
  </div>
</template>
<style scoped>
.state {
  display: flex;
  align-items: center;
  justify-content: center;
  flex-direction: column;
  gap: 14px;
  min-height: 240px;
  color: var(--muted);
}
.icon {
  display: grid;
  place-items: center;
  width: 68px;
  height: 68px;
  border-radius: 20px;
  color: var(--primary);
  background: var(--tint);
}
.spin {
  animation: rotate 1s linear infinite;
}
@keyframes rotate {
  to {
    transform: rotate(360deg);
  }
}
</style>
