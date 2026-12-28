<script setup lang="ts">
import { computed, ref, watch, onUnmounted } from 'vue'
import { ElSelect, ElOption, ElMessage } from 'element-plus'
import {
  UsersRound,
  UserRoundCheck,
  UserRoundX,
  MonitorDot,
  Eye,
  Pencil,
  KeyRound,
  Trash2,
  RefreshCw,
  ArrowUpDown,
  ArrowUp,
  ArrowDown,
} from 'lucide-vue-next'
import { useRouter, onBeforeRouteLeave } from 'vue-router'
import { api, type Account, type List } from '@/api/identity/accounts'
import ActionButton from '@/components/actions/ActionButton.vue'
import IconButton from '@/components/actions/IconButton.vue'
import RowActions from '@/components/actions/RowActions.vue'
import ListPanel from '@/components/data/ListPanel.vue'
import MetricCard from '@/components/data/MetricCard.vue'
import MetricTrend from '@/components/data/MetricTrend.vue'
import ColumnSettings from '@/components/data/ColumnSettings.vue'
import { useTableColumns } from '@/composables/useTableColumns'
import PageHeader from '@/components/data/PageHeader.vue'
import StatusText from '@/components/data/StatusText.vue'
import FilterBar from '@/components/forms/FilterBar.vue'
import AccountDialog from './AccountDialog.vue'
import AccountEmail from './AccountEmail.vue'
import { useIdentity, timestamp } from './session'

defineOptions({ name: 'AccountList' })
const router = useRouter(),
  auth = useIdentity()
const dialog = ref<InstanceType<typeof AccountDialog>>()
const saved = auth.savedList
auth.savedList = undefined
const columns = {
  email: '邮箱',
  role: '角色',
  online: '在线情况',
  createdAt: '创建时间',
  lastLoginAt: '最近登录时间',
}
const visible = useTableColumns('accounts', auth.account?.id, columns)
const dates = ['createdAt', 'lastLoginAt'] as const
type DateField = (typeof dates)[number]
const visibleDates = computed(() => dates.filter((key) => visible.value.includes(key)))
const keyword = ref(saved?.keyword ?? ''),
  applied = ref(keyword.value),
  role = ref<'' | 'admin' | 'user'>(saved?.role ?? ''),
  state = ref(saved?.state ?? ''),
  sortBy = ref<DateField>(saved?.sortBy ?? 'createdAt'),
  sort = ref<'desc' | 'asc'>(saved?.sort ?? 'desc')
const page = ref(saved?.page ?? 1),
  fixed = ref(saved?.fixed ?? 0),
  size = ref(fixed.value || 8),
  result = ref<List>(),
  busy = ref(false),
  failed = ref(false)
onBeforeRouteLeave((to) => {
  if (to.name === 'system-settings') {
    auth.savedList = {
      keyword: applied.value,
      role: role.value,
      state: state.value,
      sortBy: sortBy.value,
      sort: sort.value,
      page: page.value,
      fixed: fixed.value,
    }
  }
})
const stats = computed(() => result.value?.stats)
const soleAdminId = computed(() => stats.value?.soleAdminId ?? undefined)
function statusRestriction(r: Account) {
  return r.id === soleAdminId.value ? '不能禁用最后一名有效管理员' : undefined
}
const samples = ref<List['stats'][]>([])
const metrics = [
  { label: '账号总数', id: '', icon: UsersRound, tone: 'primary' },
  { label: '已启用', id: 'enabled', icon: UserRoundCheck, tone: 'positive' },
  { label: '已禁用', id: 'disabled', icon: UserRoundX, tone: 'danger' },
  { label: '当前在线', id: 'online', icon: MonitorDot, tone: 'online' },
] as const
const panel = computed(() =>
  busy.value
    ? 'loading'
    : failed.value
      ? 'failed'
      : result.value?.total
        ? undefined
        : stats.value?.total
          ? 'noMatch'
          : 'empty',
)
let active: AbortController | undefined
async function load(quiet = false) {
  active?.abort()
  const controller = new AbortController()
  active = controller
  if (!quiet) busy.value = true
  failed.value = false
  try {
    const data = await api.list(
      {
        page: page.value,
        pageSize: size.value,
        keyword: applied.value || undefined,
        role: role.value || undefined,
        enabled: ['enabled', 'disabled'].includes(state.value)
          ? state.value === 'enabled'
          : undefined,
        online: state.value === 'online' ? true : undefined,
        sortBy: sortBy.value,
        sortOrder: sort.value,
      },
      controller.signal,
    )
    if (controller.signal.aborted) return
    result.value = data
    samples.value = [...samples.value.slice(-13), data.stats]
    if (!data.items.length && page.value > 1)
      page.value = Math.max(1, Math.ceil(data.total / size.value))
  } catch {
    if (!controller.signal.aborted && !quiet) failed.value = true
  } finally {
    if (!controller.signal.aborted) busy.value = false
  }
}
const refresh = ref(0)
function query(value = keyword.value.trim()) {
  if (Array.from(value).length > 254) {
    ElMessage.error('搜索内容最多 254 个字符')
    return
  }
  applied.value = value
  page.value = 1
  refresh.value++
}
function reset() {
  role.value = ''
  state.value = ''
  sortBy.value = 'createdAt'
  sort.value = 'desc'
  query('')
}
function choose(id: string) {
  state.value = id
  query()
}
function order(key: DateField) {
  sort.value = sortBy.value === key && sort.value === 'desc' ? 'asc' : 'desc'
  sortBy.value = key
  query()
}
watch(visible, (next) => {
  if (!next.includes(sortBy.value) && (sortBy.value !== 'createdAt' || sort.value !== 'desc')) {
    sortBy.value = 'createdAt'
    sort.value = 'desc'
    page.value = 1
    refresh.value++
  }
})
watch([page, size, refresh, () => auth.account?.revision], () => load(), { immediate: true })
const polling = window.setInterval(() => {
  if (!document.hidden && !busy.value && !failed.value) void load(true)
}, 15000)
onUnmounted(() => {
  active?.abort()
  window.clearInterval(polling)
})
function actions(r: Account) {
  const self = r.id === auth.account?.id
  return [
    { key: 'detail', label: '详情', icon: Eye },
    { key: 'edit', label: '编辑', icon: Pencil },
    {
      key: 'reset',
      label: '重置密码',
      icon: KeyRound,
      disabledReason: self ? '请在个人菜单修改密码' : !r.enabled ? '请先启用账号' : undefined,
    },
    {
      key: 'remove',
      label: '删除',
      icon: Trash2,
      danger: true,
      disabledReason:
        r.id === soleAdminId.value
          ? '不能删除最后一名有效管理员'
          : self
            ? '不能删除当前登录账号，请由其他管理员操作'
            : undefined,
    },
  ]
}
</script>
<template>
  <PageHeader title="账号管理">
    <ActionButton label="登录设置" @click="router.push('/system-settings?tab=login')" />
    <ActionButton label="邮件设置" @click="router.push('/system-settings?tab=mail')" />
    <ActionButton kind="primary" label="新增" @click="dialog?.edit()" />
  </PageHeader>
  <div class="metrics">
    <MetricCard
      v-for="m in metrics"
      :key="m.id"
      :label="m.label"
      :icon="m.icon"
      :tone="m.tone"
      :value="stats?.[m.id || 'total'] ?? '—'"
      filterable
      :selected="!!state && state === m.id"
      @select="choose(m.id)"
    >
      <MetricTrend :values="samples.map((sample) => sample[m.id || 'total'])" />
    </MetricCard>
  </div>
  <ListPanel
    v-model:page="page"
    v-model:size="size"
    v-model:fixed="fixed"
    :state="panel"
    :min-table-width="visible.includes('email') ? 910 : 790"
    :total="result?.total ?? 0"
    @retry="load()"
  >
    <template #toolbar>
      <FilterBar
        v-model="keyword"
        placeholder="搜索姓名、登录账号或邮箱"
        @query="query"
        @reset="reset"
      >
        <ElSelect v-model="role" placeholder="全部角色" aria-label="角色筛选" @change="query()">
          <ElOption label="全部角色" value="" />
          <ElOption label="普通用户" value="user" />
          <ElOption label="管理员" value="admin" />
        </ElSelect>
        <ElSelect v-model="state" placeholder="全部状态" aria-label="状态筛选" @change="query()">
          <ElOption label="全部状态" value="" />
          <ElOption label="已启用" value="enabled" />
          <ElOption label="已禁用" value="disabled" />
          <ElOption label="当前在线" value="online" />
        </ElSelect>
        <template #tools>
          <IconButton :icon="RefreshCw" label="刷新" @click="load()" />
          <span class="divider" aria-hidden="true"></span>
          <ColumnSettings v-model="visible" :columns="columns" />
        </template>
      </FilterBar>
    </template>
    <table aria-label="账号列表">
      <thead>
        <tr>
          <th>姓名</th>
          <th>登录账号</th>
          <th v-if="visible.includes('email')">{{ columns.email }}</th>
          <th v-if="visible.includes('role')">{{ columns.role }}</th>
          <th v-if="visible.includes('online')">{{ columns.online }}</th>
          <th
            v-for="key in visibleDates"
            :key="key"
            :aria-sort="sortBy !== key ? 'none' : sort === 'desc' ? 'descending' : 'ascending'"
          >
            <button type="button" class="sort" @click="order(key)">
              {{ columns[key] }}
              <component
                :is="sortBy !== key ? ArrowUpDown : sort === 'asc' ? ArrowUp : ArrowDown"
                :size="14"
                aria-hidden="true"
              />
            </button>
          </th>
          <th>账号状态</th>
          <th>操作</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="r in result?.items" :key="r.id">
          <td>
            <button class="person" :title="r.displayName" @click="dialog?.show('detail', r)">
              <b>{{ Array.from(r.displayName)[0] }}</b>
              <strong>{{ r.displayName }}</strong>
              <small v-if="r.id === auth.account?.id" class="muted">本人</small>
            </button>
          </td>
          <td>
            <span class="login" :title="r.loginName">{{ r.loginName }}</span>
          </td>
          <td v-if="visible.includes('email')">
            <AccountEmail :account="r" />
          </td>
          <td v-if="visible.includes('role')">{{ r.role === 'admin' ? '管理员' : '普通用户' }}</td>
          <td v-if="visible.includes('online')">
            <span :class="r.online ? 'online' : 'muted'">{{ r.online ? '在线' : '离线' }}</span>
          </td>
          <td v-for="key in visibleDates" :key="key" class="muted">
            <span class="date">{{ timestamp(r[key]) }}</span>
          </td>
          <td>
            <StatusText
              :enabled="r.enabled"
              :subject="r.loginName"
              :disabled-reason="statusRestriction(r)"
              @request="dialog?.show('toggle', r)"
            />
          </td>
          <td>
            <RowActions
              :items="actions(r)"
              :subject="r.loginName"
              @action="dialog?.show($event, r)"
            />
          </td>
        </tr>
      </tbody>
    </table>
    <template #mobile>
      <article v-for="r in result?.items" :key="r.id">
        <button class="person" @click="dialog?.show('detail', r)">
          <strong>{{ r.displayName }}</strong>
          <small v-if="r.id === auth.account?.id" class="muted">本人</small>
          <span>{{ r.loginName }}</span>
        </button>
        <div v-if="visible.includes('email')" class="summary">
          <span class="muted">{{ columns.email }}</span>
          <AccountEmail :account="r" compact />
        </div>
        <p v-if="visible.includes('role') || visible.includes('online')" class="summary">
          <span v-if="visible.includes('role')">
            {{ r.role === 'admin' ? '管理员' : '普通用户' }}
          </span>
          <span v-if="visible.includes('online')" :class="{ online: r.online }">
            {{ r.online ? '在线' : '离线' }}
          </span>
        </p>
        <p v-for="key in visibleDates" :key="key" class="summary">
          <span>{{ columns[key] }}</span>
          <span>{{ timestamp(r[key]) }}</span>
        </p>
        <div class="controls">
          <StatusText
            :enabled="r.enabled"
            :subject="r.loginName"
            :disabled-reason="statusRestriction(r)"
            @request="dialog?.show('toggle', r)"
          />
          <RowActions
            :items="actions(r)"
            :subject="r.loginName"
            @action="dialog?.show($event, r)"
          />
        </div>
      </article>
    </template>
  </ListPanel>
  <AccountDialog ref="dialog" :sole-admin-id="soleAdminId" @saved="load()" />
</template>
<style scoped lang="scss">
.metrics {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: var(--gap);
}
.divider {
  width: 1px;
  height: 16px;
  background: var(--line);
}
.summary {
  display: flex;
  gap: 12px;
}
.el-select {
  width: 156px;
}
th:last-child {
  width: 166px;
}
th:nth-last-child(2) {
  width: 140px;
}
tr:hover td {
  background: var(--canvas);
}
.person,
.sort,
.controls {
  display: flex;
  gap: 6px;
  align-items: center;
}
.person {
  gap: 10px;
}
.person small {
  flex: none;
  font-size: 12px;
}
.person b {
  width: 30px;
  height: 30px;
  background: var(--tint);
  border-radius: 50%;
  display: grid;
  place-items: center;
  color: var(--primary);
  font-weight: 500;
}
.person strong,
.login {
  display: block;
  text-overflow: ellipsis;
  white-space: nowrap;
  overflow: hidden;
  max-width: min(16vw, 250px);
}
.person:hover strong {
  color: var(--primary);
}
.online {
  color: var(--positive);
}
.muted,
article p {
  color: var(--muted);
}
article {
  display: grid;
  gap: 8px;
  border-bottom: 1px solid var(--line);
  padding: 14px 16px;
}
.controls {
  justify-content: space-between;
}
@media (min-width: 801px) and (max-width: 1519px) {
  table {
    --cell-padding: 10px;
  }
  th:last-child {
    width: 154px;
  }
  th:nth-last-child(2) {
    width: 116px;
  }
  .login {
    max-width: 9em;
  }
  .person strong {
    max-width: 6em;
  }
  .el-select {
    width: min(12vw, 156px);
  }
}
@media (min-width: 801px) and (max-width: 1320px) {
  table {
    --cell-padding: 7px;
    font-size: 13px;
  }
  th:nth-last-child(2) {
    width: 104px;
  }
  .login {
    max-width: 7em;
  }
  .date {
    display: block;
    max-width: 7em;
    white-space: normal;
    word-break: keep-all;
  }
  .person {
    gap: 5px;
  }
}
@media (min-width: 801px) and (max-width: 1100px) {
  th:last-child {
    width: 116px;
  }
}
@media (max-width: 900px) {
  .metrics {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .el-select {
    width: calc(50% - 6px);
  }
  .person strong,
  .person span {
    max-width: 36vw;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
}
</style>
