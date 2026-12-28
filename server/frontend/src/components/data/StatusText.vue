<script setup lang="ts">
import { ElSwitch, ElTooltip } from 'element-plus'
import { useI18n } from 'vue-i18n'
const props = defineProps<{
  enabled: boolean
  subject?: string
  disabledReason?: string
  busy?: boolean
}>()
const emit = defineEmits<{ request: [next: boolean] }>()
const { t } = useI18n()
// The parent confirms and saves. Never switch optimistically on a click.
function request(): false {
  if (!props.disabledReason && !props.busy) emit('request', !props.enabled)
  return false
}
</script>
<template>
  <ElTooltip
    :disabled="!disabledReason"
    :content="disabledReason"
    :trigger="['hover', 'focus']"
    :trigger-keys="[]"
    :persistent="false"
  >
    <span
      :class="{ off: !enabled, locked: !!disabledReason }"
      :tabindex="disabledReason ? 0 : undefined"
      :aria-label="disabledReason ? subject + '，' + disabledReason : undefined"
    >
      <ElSwitch
        v-if="subject"
        size="small"
        :model-value="enabled"
        :aria-label="subject"
        :disabled="!!disabledReason"
        :loading="busy"
        :before-change="request"
      />
      {{ t(enabled ? 'common.enabled' : 'common.disabled') }}
    </span>
  </ElTooltip>
</template>
<style scoped>
span {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  white-space: nowrap;
  color: var(--positive);
}
span.off {
  color: var(--danger);
}
.locked {
  cursor: not-allowed;
}
.locked :deep(.el-switch) {
  --el-switch-on-color: var(--muted);
  pointer-events: none;
}
</style>
