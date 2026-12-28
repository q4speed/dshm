<script setup lang="ts">
import { computed, ref } from 'vue'
import { ElDialog, ElInput } from 'element-plus'
import { Search } from 'lucide-vue-next'
import ActionButton from '@/components/actions/ActionButton.vue'
import ModelTestRow from './ModelTestRow.vue'
import type { Row } from './profiles'
import type { ModelProbe } from './providerData'

const props = defineProps<{
  ids: string[]
  current: Row[]
  defaults: Row[]
  probe: ModelProbe
  testDisabled: string
  testRevision: number
}>()
const emit = defineEmits<{ confirm: [rows: Row[]]; close: [] }>()
const open = ref(true)
const query = ref('')

// Restrict this selection to the latest API response. Keep existing edits before using defaults.
const known = new Map(props.current.map((m) => [m.id, m]))
const preset = new Map(props.defaults.map((m) => [m.id, m]))
const choices = props.ids.map((id) => known.get(id) ?? preset.get(id) ?? { id })
const picked = ref(new Set(props.ids.filter((id) => known.has(id))))
const filtered = computed(() => {
  const term = query.value.trim().toLowerCase()
  if (!term) return choices
  return choices.filter((m) => (m.id + ' ' + (m.name || '')).toLowerCase().includes(term))
})
const allVisible = computed(
  () => filtered.value.length > 0 && filtered.value.every((m) => picked.value.has(m.id)),
)
function togglePage() {
  const remove = allVisible.value
  for (const row of filtered.value) {
    if (remove) picked.value.delete(row.id)
    else picked.value.add(row.id)
  }
}
function confirm() {
  emit(
    'confirm',
    choices.filter((m) => picked.value.has(m.id)),
  )
  open.value = false
}
</script>
<template>
  <ElDialog
    v-model="open"
    title="选择模型"
    width="min(580px,94vw)"
    align-center
    @closed="emit('close')"
  >
    <p class="hint" style="margin-bottom: 14px">
      列表来自本次 API 查询。点击“确定”后，未勾选或未返回的模型将从草稿中移除。
    </p>
    <ElInput
      v-model="query"
      clearable
      placeholder="搜索模型"
      aria-label="搜索模型"
      :prefix-icon="Search"
    />
    <div class="selection">
      <button type="button" class="plain" @click="togglePage">
        {{ allVisible ? '取消全选' : '全选' }}
      </button>
      <span>已选择 {{ picked.size }} 个</span>
    </div>
    <div class="choices">
      <ModelTestRow
        v-for="m in filtered"
        :key="m.id"
        :model="m"
        :probe="probe"
        :revision="testRevision"
        :disabled-reason="testDisabled"
      >
        <label>
          <input v-model="picked" type="checkbox" :value="m.id" />
          <span>{{ m.id }}</span>
          <small>{{ m.name }}</small>
        </label>
      </ModelTestRow>
      <p v-if="!filtered.length">没有匹配的模型</p>
    </div>
    <template #footer>
      <ActionButton label="取消" @click="open = false" />
      <ActionButton kind="primary" label="确定" :disabled="!picked.size" @click="confirm" />
    </template>
  </ElDialog>
</template>
<style scoped>
.selection {
  display: flex;
  gap: 10px;
  align-items: center;
  justify-content: space-between;
  padding: 14px 0 8px;
}
.choices small {
  font-size: 13px;
  color: var(--muted);
}
.choices {
  max-height: 40vh;
  overflow: auto;
}
.choices .model-test-row {
  border-bottom: 1px solid var(--line);
  padding: 5px 0;
}
.choices label {
  display: flex;
  flex: 1;
  min-width: 0;
  gap: 12px;
  align-items: center;
  padding-block: 6px;
  cursor: pointer;
  overflow-wrap: anywhere;
}
.choices input {
  accent-color: var(--primary);
}
.plain {
  color: var(--primary);
  text-align: left;
}
</style>
