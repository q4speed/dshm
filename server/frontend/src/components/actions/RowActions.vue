<script setup lang="ts">
import { computed, type Component } from 'vue'
import { ElDropdown, ElDropdownMenu, ElDropdownItem } from 'element-plus'
import { Ellipsis } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import { useMedia } from '@/composables/useMedia'
import IconButton from './IconButton.vue'

interface RowAction {
  key: string
  label: string
  icon: Component
  disabledReason?: string
  danger?: boolean
}

const props = defineProps<{ items: readonly RowAction[]; subject: string }>()
const emit = defineEmits<{ action: [key: string] }>()
const { t } = useI18n()
const compact = useMedia('(max-width: 1100px)')
const count = computed(() => {
  const limit = compact.value ? 3 : 5
  return props.items.length <= limit ? props.items.length : limit - 1
})
const extra = computed(() => props.items.slice(count.value))
function run(key: string) {
  const item = props.items.find((item) => item.key === key)
  if (item && !item.disabledReason) emit('action', key)
}
</script>
<template>
  <div class="actions" role="group" :aria-label="subject + ' ' + t('common.actions')">
    <IconButton
      v-for="item in items.slice(0, count)"
      :key="item.key"
      :icon="item.icon"
      :label="item.label + ' ' + subject"
      :size="16"
      :danger="item.danger"
      :disabled-reason="item.disabledReason"
      @click="run(item.key)"
    />
    <ElDropdown v-if="extra.length" trigger="click" placement="bottom-end" @command="run">
      <button
        type="button"
        :aria-label="t('common.more') + ' ' + subject"
        :title="t('common.more')"
      >
        <Ellipsis :size="16" />
      </button>
      <template #dropdown>
        <ElDropdownMenu>
          <ElDropdownItem
            v-for="item in extra"
            :key="item.key"
            :disabled="!!item.disabledReason"
            :title="item.disabledReason"
            :divided="item.danger"
            :command="item.key"
          >
            <span :class="{ danger: item.danger && !item.disabledReason }">{{ item.label }}</span>
          </ElDropdownItem>
        </ElDropdownMenu>
      </template>
    </ElDropdown>
  </div>
</template>
<style scoped lang="scss">
.actions {
  display: flex;
  justify-content: flex-end;
  gap: 2px;
  align-items: center;
}
button {
  display: grid;
  place-items: center;
  width: 32px;
  height: 32px;
  color: var(--muted);
  border-radius: 6px;
}
button:hover {
  color: var(--primary);
  background: var(--tint);
}
.danger {
  color: var(--danger);
}
@media (max-width: 800px) {
  .actions {
    gap: 4px;
  }
  .actions button {
    width: 36px;
    height: 36px;
  }
}
</style>
