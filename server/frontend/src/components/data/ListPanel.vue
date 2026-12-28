<script setup lang="ts">
import { ElPagination, ElSelect, ElOption } from 'element-plus'
import { useI18n } from 'vue-i18n'
import { computed, ref, onMounted, onUnmounted, watch } from 'vue'
import { useMedia } from '@/composables/useMedia'
import PageState from '@/components/feedback/PageState.vue'

const props = defineProps<{
  total: number
  minTableWidth?: number
  state?: 'empty' | 'noMatch' | 'loading' | 'failed' | 'forbidden'
}>()
const page = defineModel<number>('page', { required: true })
const size = defineModel<number>('size', { required: true })
defineEmits<{ retry: [] }>()
const { t } = useI18n()
const mobile = useMedia('(max-width: 800px)')
const width = ref(0)
const compact = computed(
  () => mobile.value || (width.value > 0 && width.value < (props.minTableWidth ?? 0)),
)
const fixed = defineModel<number>('fixed', { default: 0 })
const capacity = ref(8)
const top = ref<HTMLElement>()
const footer = ref<HTMLElement>()
const effective = computed(() => fixed.value || capacity.value)
function measure() {
  if (!top.value || !footer.value) return
  const bounds = top.value.getBoundingClientRect()
  width.value = bounds.width
  const y = bounds.bottom + window.scrollY
  const space = window.innerHeight - y - footer.value.offsetHeight - 24 - 44
  capacity.value = compact.value ? 8 : Math.max(5, Math.floor(space / 52))
}
function select(value: number) {
  page.value = 1
  fixed.value = value
}
watch(effective, (next) => {
  size.value = next
  if (!props.state) page.value = Math.min(page.value, Math.max(1, Math.ceil(props.total / next)))
})
watch([() => props.total, () => props.state], ([count]) => {
  if (!props.state)
    page.value = Math.max(1, Math.min(page.value, Math.ceil(count / effective.value)))
})
let observer: ResizeObserver | undefined
onMounted(() => {
  observer = new ResizeObserver(measure)
  if (top.value) observer.observe(top.value)
  if (footer.value) observer.observe(footer.value)
  window.addEventListener('resize', measure)
  measure()
  size.value = effective.value
})
onUnmounted(() => {
  observer?.disconnect()
  window.removeEventListener('resize', measure)
})
</script>
<template>
  <section>
    <div ref="top"><slot name="toolbar" /></div>
    <PageState v-if="state" :state="state" @retry="$emit('retry')" />
    <div v-else class="body">
      <slot v-if="compact && $slots.mobile" name="mobile" />
      <slot v-else />
    </div>
    <footer v-show="state !== 'forbidden' && state !== 'failed'" ref="footer">
      <span>{{ t('common.total', { count: total }) }}</span>
      <ElSelect
        :model-value="fixed"
        :aria-label="t('common.pageSize')"
        size="small"
        @change="select"
      >
        <ElOption :value="0" :label="t('common.auto', { count: capacity })" />
        <ElOption v-for="n in [10, 20, 50, 100]" :key="n" :value="n" :label="String(n)" />
      </ElSelect>
      <ElPagination
        v-model:current-page="page"
        :page-size="effective"
        :total="total"
        :layout="compact ? 'prev,pager,next' : 'prev,pager,next,jumper'"
        :pager-count="5"
        size="small"
        background
      />
    </footer>
  </section>
</template>
<style scoped lang="scss">
section {
  min-width: 0;
  border: 1px solid var(--line);
  border-radius: var(--radius);
  background: var(--surface);
  overflow: hidden;
}
.body {
  overflow-x: auto;
  :deep(table) {
    width: 100%;
    border-spacing: 0;
    text-align: left;
  }
  :deep(th) {
    height: 44px;
    background: var(--canvas);
    color: var(--muted);
    font-size: 13px;
  }
  :deep(td) {
    height: 52px;
    border-bottom: 1px solid var(--line);
  }
  :deep(th),
  :deep(td) {
    padding: 0 var(--cell-padding, 16px);
    white-space: nowrap;
  }
}
footer {
  display: flex;
  align-items: center;
  gap: 14px;
  flex-wrap: wrap;
  padding: 14px 20px;
  color: var(--muted);
  font-size: 13px;
}
footer > span {
  margin-right: auto;
}
.el-select {
  width: 130px;
}
</style>
