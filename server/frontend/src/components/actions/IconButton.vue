<script setup lang="ts">
import { ElTooltip } from 'element-plus'
import type { Component } from 'vue'
defineOptions({ inheritAttrs: false })
defineProps<{
  label: string
  icon: Component
  disabledReason?: string
  tooltipDisabled?: boolean
  danger?: boolean
  size?: number
}>()
const emit = defineEmits<{ click: [event: MouseEvent] }>()
</script>
<template>
  <ElTooltip
    :content="disabledReason || label"
    :disabled="tooltipDisabled"
    :show-after="250"
    :hide-after="0"
    :trigger="['hover', 'focus']"
    :trigger-keys="[]"
    :enterable="false"
    :persistent="false"
  >
    <!-- Let the tooltip manage its own trigger without overwriting the button's ARIA state. -->
    <span class="icon-trigger">
      <button
        v-bind="$attrs"
        type="button"
        class="icon-button"
        :class="{ danger }"
        :aria-label="label"
        :aria-disabled="!!disabledReason"
        :aria-description="disabledReason"
        @click="!disabledReason && emit('click', $event)"
      >
        <component :is="icon" :size="size ?? 18" aria-hidden="true" />
      </button>
    </span>
  </ElTooltip>
</template>
<style scoped lang="scss">
.icon-trigger {
  display: inline-flex;
}
.icon-button {
  display: inline-grid;
  place-items: center;
  color: var(--muted);
  border-radius: 6px;
  width: 32px;
  height: 32px;
  flex: none;
  &[aria-disabled='true'] {
    opacity: 0.48;
  }
  &:where(:hover, :focus-visible):not([aria-disabled='true']) {
    color: var(--primary);
    background: var(--tint);
  }
  &.danger:where(:hover, :focus-visible):not([aria-disabled='true']) {
    color: var(--danger);
    background: color-mix(in srgb, var(--danger) 8%, white);
  }
}
</style>
