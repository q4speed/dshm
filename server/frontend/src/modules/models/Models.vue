<script setup lang="ts">
import { computed, ref, watch, inject, onBeforeUnmount } from 'vue'
import { ElSelect, ElOption, ElMessage } from 'element-plus'
import {
  Boxes,
  CircleCheck,
  CircleOff,
  Pencil,
  Eye,
  Trash2,
  ArrowDown,
  ArrowUp,
  RefreshCw,
  Info,
} from 'lucide-vue-next'
import PageHeader from '@/components/data/PageHeader.vue'
import ActionButton from '@/components/actions/ActionButton.vue'
import IconButton from '@/components/actions/IconButton.vue'
import RowActions from '@/components/actions/RowActions.vue'
import StatusText from '@/components/data/StatusText.vue'
import MetricCard from '@/components/data/MetricCard.vue'
import MetricTrend from '@/components/data/MetricTrend.vue'
import ColumnSettings from '@/components/data/ColumnSettings.vue'
import FilterBar from '@/components/forms/FilterBar.vue'
import ListPanel from '@/components/data/ListPanel.vue'
import { useTableColumns } from '@/composables/useTableColumns'
import { currentAccountId } from '@/shared/accountContext'
import { api, failure } from '@/api/models/providers'
import { fromServer } from './providerData'
import { useRoute, useRouter, onBeforeRouteLeave, onBeforeRouteUpdate } from 'vue-router'
import ProviderEditor from './ProviderEditor.vue'
import ConfirmAction from '@/components/feedback/ConfirmAction.vue'
import PageState from '@/components/feedback/PageState.vue'
import { title, address, loadCatalog, enabledModels, type Provider } from './profiles'
import ProviderDetails from './ProviderDetails.vue'
defineOptions({ name: 'ModelProviders' })
const dateText = (time: number) =>
  new Date(time).toLocaleString('sv-SE', { hour12: false }).slice(0, 16)
const actorId = inject(currentAccountId)
const route = useRoute(),
  router = useRouter()
const edit = computed(() => (typeof route.query.edit === 'string' ? route.query.edit : ''))
const editor = ref<InstanceType<typeof ProviderEditor>>()
const current = ref<Provider>()
const added = ref<string[]>([])
const changing = ref(false)
let leave: ((ok: boolean) => void) | undefined
function guard() {
  if (editor.value?.busy || leave) return false
  if (!editor.value?.dirty) return true
  changing.value = true
  return new Promise<boolean>((resolve) => {
    leave = resolve
  })
}
function reply(ok: boolean) {
  const next = leave
  leave = undefined
  if (ok) editor.value?.discard()
  next?.(ok)
  changing.value = false
}
watch(changing, (open) => {
  if (!open && leave) reply(false)
})
onBeforeRouteLeave(guard)
onBeforeRouteUpdate(guard)
function openForm(id: string) {
  void router.push({ name: 'models', query: { edit: id } })
}
function back() {
  void router.replace({ name: 'models' })
}
const loading = ref(true),
  failed = ref(false)
const displayed = ref<Provider[]>([])
const total = ref(0)
const summary = ref({ '': 0, enabled: 0, disabled: 0 })
const dialog = ref<InstanceType<typeof ProviderDetails>>()
function action(key: string, p: Provider) {
  if (key === 'edit') openForm(p.providerId!)
  else dialog.value?.show(key, p)
}
const columns = { id: 'Provider ID', url: 'API 地址', key: 'API 密钥', updated: '更新时间' }
const visible = useTableColumns('models', actorId?.value, columns)
const show = (key: keyof typeof columns) => visible.value.includes(key)
const keyword = ref(''),
  applied = ref(''),
  filter = ref(''),
  descending = ref(true)
const page = ref(1),
  size = ref(8),
  fixed = ref(0)
const actions = [
  { key: 'details', label: '详情', icon: Eye },
  { key: 'edit', label: '编辑', icon: Pencil },
  { key: 'delete', label: '删除', icon: Trash2, danger: true },
]
const cards = [
  { label: '提供商总数', icon: Boxes, tone: 'primary', id: '' },
  { label: '已启用', icon: CircleCheck, tone: 'positive', id: 'enabled' },
  { label: '已禁用', icon: CircleOff, tone: 'danger', id: 'disabled' },
] as const
const samples = ref<(typeof summary.value)[]>([])
const minWidth = computed(
  () =>
    390 +
    (show('id') ? 107 : 0) +
    (show('url') ? 100 : 0) +
    (show('key') ? 82 : 0) +
    (show('updated') ? 138 : 0),
)
function query(value = keyword.value.trim()) {
  applied.value = value
  page.value = 1
}
function reset() {
  keyword.value = filter.value = ''
  descending.value = true
  query('')
}
function sort() {
  descending.value = !descending.value
  page.value = 1
}
watch(visible, () => {
  if (!show('updated')) descending.value = true
})
function choose(id: string) {
  filter.value = filter.value === id ? '' : id
  query()
}
let controller: AbortController | undefined
let loaded = false
async function refresh() {
  controller?.abort()
  controller = new AbortController()
  const { signal } = controller
  loading.value = true
  failed.value = false
  try {
    if (!loaded) {
      const data = await api.catalog(signal)
      if (signal.aborted) return
      loadCatalog(data)
      loaded = true
    }
    const target = edit.value
    if (target === 'new') {
      // providerKeys spans all pages. Only the keys are needed for a new draft.
      const list = await api.list({ page: 1, pageSize: 1 }, signal)
      if (signal.aborted) return
      current.value = undefined
      added.value = list.providerKeys
      return
    }
    if (target) {
      const detail = await api.get(target, signal)
      if (!signal.aborted) current.value = fromServer(detail)
      return
    }
    current.value = undefined
    const list = await api.list(
      {
        page: page.value,
        pageSize: Math.min(size.value, 100),
        keyword: applied.value,
        status: filter.value,
        sort: descending.value ? 'desc' : 'asc',
      },
      signal,
    )
    if (signal.aborted) return
    displayed.value = list.items.map(fromServer)
    total.value = list.total
    const counts = {
      '': list.providerCount,
      enabled: list.enabledCount,
      disabled: list.providerCount - list.enabledCount,
    }
    const last = samples.value.at(-1)
    if (!last || cards.some((c) => counts[c.id] !== last[c.id]))
      samples.value = [...samples.value.slice(-13), counts]
    summary.value = counts
    if (page.value > 1 && !list.items.length)
      page.value = Math.max(1, Math.ceil(list.total / size.value))
  } catch (e) {
    if (!signal.aborted) {
      failed.value = true
      ElMessage.error(failure(e))
    }
  } finally {
    if (!signal.aborted) loading.value = false
  }
}
watch([page, size, filter, descending, applied, edit], refresh, { immediate: true })
onBeforeUnmount(() => controller?.abort())
</script>

<template>
  <template v-if="edit">
    <PageState v-if="loading" state="loading" />
    <div v-else-if="failed">
      <PageState state="failed" @retry="refresh" />
      <ActionButton label="返回" @click="back" />
    </div>
    <ProviderEditor
      v-else
      :key="edit"
      ref="editor"
      :current="current"
      :added="added"
      @back="back"
    />
    <ConfirmAction
      v-model="changing"
      title="放弃未保存的修改？"
      impact="离开页面将丢失本次修改。"
      confirm-label="放弃"
      danger
      @confirm="reply(true)"
    />
  </template>
  <div v-else class="model-view">
    <PageHeader title="模型管理">
      <ActionButton label="查看配置" @click="dialog?.show('config')" />
      <ActionButton kind="primary" label="新增" @click="openForm('new')" />
    </PageHeader>
    <div class="model-metrics">
      <MetricCard
        v-for="card in cards"
        :key="card.id"
        :label="card.label"
        :icon="card.icon"
        :tone="card.tone"
        :value="summary[card.id]"
        filterable
        :selected="!!filter && filter === card.id"
        @select="choose(card.id)"
      >
        <MetricTrend :values="samples.map((s) => s[card.id])" />
      </MetricCard>
    </div>
    <ListPanel
      v-model:page="page"
      v-model:size="size"
      v-model:fixed="fixed"
      :total="total"
      :state="
        failed
          ? 'failed'
          : loading
            ? 'loading'
            : total
              ? undefined
              : summary['']
                ? 'noMatch'
                : 'empty'
      "
      :min-table-width="minWidth"
      aria-label="模型提供商"
      @retry="refresh"
    >
      <template #toolbar>
        <FilterBar
          v-model="keyword"
          placeholder="搜索提供商、模型或 API 地址"
          @query="query"
          @reset="reset"
        >
          <ElSelect
            v-model="filter"
            aria-label="提供商状态"
            placeholder="全部状态"
            @change="query()"
          >
            <ElOption value="" label="全部状态" />
            <ElOption value="enabled" label="已启用" />
            <ElOption value="disabled" label="已禁用" />
          </ElSelect>
          <template #tools>
            <IconButton label="刷新" :icon="RefreshCw" @click="refresh" />
            <span class="model-divider"></span>
            <ColumnSettings v-model="visible" :columns="columns" />
          </template>
        </FilterBar>
      </template>
      <table class="model-table" aria-label="提供商列表">
        <thead>
          <tr>
            <th>提供商</th>
            <th v-if="show('id')">Provider ID</th>
            <th v-if="show('url')" class="url-col">API 地址</th>
            <th v-if="show('key')" class="key-col">API 密钥</th>
            <th class="count-col">模型数</th>
            <th
              v-if="show('updated')"
              class="date-col"
              :aria-sort="descending ? 'descending' : 'ascending'"
            >
              <button class="model-sort" @click="sort">
                更新时间
                <component :is="descending ? ArrowDown : ArrowUp" :size="14" />
              </button>
            </th>
            <th class="status-col">提供商状态</th>
            <th class="operations-col">操作</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="m in displayed" :key="m.id">
            <td>
              <button :title="title(m)" class="model-title" @click="action('details', m)">
                <strong>{{ title(m) }}</strong>
              </button>
            </td>
            <td v-if="show('id')">
              <span class="trim" :title="m.id">{{ m.id }}</span>
            </td>
            <td v-if="show('url')">
              <span class="trim" :title="address(m)">{{ address(m) || '按提供商配置' }}</span>
            </td>
            <td v-if="show('key')">{{ m.hasKey ? '已配置' : '未配置' }}</td>
            <td>
              <button
                class="count"
                :title="'已启用 ' + enabledModels(m).length + ' 个模型'"
                @click="action('details', m)"
              >
                {{ m.models.length }}
              </button>
            </td>
            <td v-if="show('updated')" class="updated">{{ dateText(m.updated) }}</td>
            <td>
              <StatusText
                :enabled="m.enabled"
                :subject="(m.enabled ? '禁用提供商 ' : '启用提供商 ') + title(m)"
                @request="action('toggle', m)"
              />
            </td>
            <td>
              <RowActions :items="actions" :subject="title(m)" @action="action($event, m)" />
            </td>
          </tr>
        </tbody>
      </table>
      <template #mobile>
        <article v-for="m in displayed" :key="m.id" class="model-mobile">
          <button class="model-title" @click="action('details', m)">
            <strong>{{ title(m) }}</strong>
          </button>
          <p v-if="show('id')">
            Provider ID
            <span>{{ m.id }}</span>
          </p>
          <p v-if="show('url')">
            API 地址
            <span>{{ address(m) || '按提供商配置' }}</span>
          </p>
          <p v-if="show('key')">
            API 密钥
            <span>{{ m.hasKey ? '已配置' : '未配置' }}</span>
          </p>
          <p>
            模型数
            <span>{{ m.models.length }}</span>
          </p>
          <p v-if="show('updated')">
            更新时间
            <span>{{ dateText(m.updated) }}</span>
          </p>
          <div>
            <StatusText
              :enabled="m.enabled"
              :subject="(m.enabled ? '禁用提供商 ' : '启用提供商 ') + title(m)"
              @request="action('toggle', m)"
            />
            <RowActions :items="actions" :subject="title(m)" @action="action($event, m)" />
          </div>
        </article>
      </template>
    </ListPanel>
    <p class="model-note">
      <Info :size="15" />
      同一提供商下的模型共用 API 地址和密钥。配置预览仅展示已启用的提供商和模型。
    </p>
    <ProviderDetails ref="dialog" @changed="refresh" @edit="action('edit', $event)" />
  </div>
</template>

<style scoped>
.model-metrics {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: var(--gap);
}
.model-metrics :deep(button > span) {
  white-space: nowrap;
}
.url-col {
  width: 21%;
}
.key-col {
  width: 100px;
}
.count-col {
  width: 76px;
}
.count {
  color: var(--primary);
  min-width: 24px;
  text-align: left;
}
.status-col {
  width: 124px;
}
.date-col {
  width: 166px;
}
.operations-col {
  width: 132px;
}
.updated {
  color: var(--muted);
}
.el-select {
  width: 156px;
}
@media (max-width: 1300px) {
  .status-col {
    width: 114px;
  }
  .key-col {
    width: 88px;
  }
  .date-col {
    width: 146px;
  }
  .url-col {
    width: 18%;
  }
  .operations-col {
    width: 120px;
  }
}
@media (min-width: 801px) and (max-width: 1200px) {
  .model-metrics :deep(button) {
    padding-inline: 14px;
  }
  .key-col {
    width: 83px;
  }
  .status-col {
    width: 104px;
  }
  .date-col {
    width: 141px;
  }
  .operations-col {
    width: 114px;
  }
  .url-col {
    width: 16%;
  }
  .count-col {
    width: 62px;
  }
}
@media (max-width: 600px) {
  .model-metrics {
    gap: 6px;
  }
  .model-metrics :deep(button) {
    grid-template-columns: 1fr;
    min-height: 76px;
    padding: 10px 6px;
    justify-items: center;
  }
  .model-metrics :deep(button > div) {
    display: none;
  }
  .el-select {
    width: 100%;
  }
}
.model-view {
  display: grid;
  gap: var(--gap);
  min-width: 0;
  --cell-padding: 16px;
}
.model-view .model-table {
  table-layout: fixed;
}
.model-view .model-table tr:hover td {
  background: var(--canvas);
}
.model-table .trim,
.model-title strong {
  display: block;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.model-title {
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;
  text-align: left;
}
.model-title:hover strong,
.model-sort:hover {
  color: var(--primary);
}
.model-divider {
  height: 16px;
  width: 1px;
  background: var(--line);
}
.model-sort,
.model-note {
  display: flex;
  align-items: center;
  gap: 6px;
}
.model-note {
  align-items: flex-start;
  font-size: 13px;
  line-height: 1.65;
  color: var(--muted);
}
.model-note svg {
  margin-top: 3px;
}
.model-mobile {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 8px;
  padding: 14px 16px;
  border-bottom: 1px solid var(--line);
}
.model-mobile p {
  display: grid;
  grid-template-columns: 85px minmax(0, 1fr);
  color: var(--muted);
}
.model-mobile p span {
  color: var(--text);
  overflow-wrap: anywhere;
}
.model-mobile > div {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
}
.model-mobile .model-title strong {
  white-space: normal;
  overflow-wrap: anywhere;
}
@media (max-width: 1519px) {
  .model-view {
    --cell-padding: 10px;
  }
}
@media (min-width: 801px) and (max-width: 1200px) {
  .model-view {
    --cell-padding: 7px;
  }
}
@media (max-width: 600px) {
  .model-view form[role='search'] {
    padding: 14px 16px;
  }
  .model-view form[role='search'] > .el-input {
    width: 100%;
  }
}
</style>
