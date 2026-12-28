<script setup lang="ts">
import { ref } from 'vue'
import { ElCheckbox, ElCheckboxGroup, ElPopover } from 'element-plus'
import { Columns3 } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import IconButton from '@/components/actions/IconButton.vue'

defineProps<{ columns: Record<string, string> }>()
const visible = defineModel<string[]>({ required: true })
const { t } = useI18n()
const open = ref(false)
const reset = ref<HTMLButtonElement>()
</script>
<template>
  <ElPopover
    trigger="click"
    :trigger-keys="[]"
    placement="bottom-end"
    :width="184"
    :hide-after="0"
    @before-enter="open = true"
    @after-enter="reset?.focus({ preventScroll: true })"
    @after-leave="open = false"
  >
    <template #reference>
      <span class="trigger">
        <IconButton
          :icon="Columns3"
          :label="t('common.columns')"
          :aria-expanded="open"
          :tooltip-disabled="open"
        />
      </span>
    </template>
    <div class="heading">
      <strong>{{ t('common.showColumns') }}</strong>
      <button ref="reset" type="button" @click="visible = Object.keys(columns)">
        {{ t('common.reset') }}
      </button>
    </div>
    <ElCheckboxGroup v-model="visible" :aria-label="t('common.showColumns')">
      <ElCheckbox v-for="(label, key) in columns" :key="key" :value="key">{{ label }}</ElCheckbox>
    </ElCheckboxGroup>
  </ElPopover>
</template>
<style scoped>
.trigger {
  display: inline-flex;
}
.heading {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 6px;
}
button {
  color: var(--primary);
}
.el-checkbox-group {
  display: grid;
}
.el-checkbox {
  margin-right: 0;
}
</style>
