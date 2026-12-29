<script setup lang="ts">
defineOptions({ name: 'ExtensionMarket' })
import { ref, computed, watch } from 'vue'
import { ElDialog, ElMessage, ElInput, ElTooltip } from 'element-plus'
import { Search, Info, SearchX, LockKeyhole } from 'lucide-vue-next'
import { useCatalog, write, loadOne } from './store'
import { api, message } from '@/api/tools/extensions'
const tools = useCatalog(),
  busy = ref(false)
import {
  canEdit,
  canDelete,
  canToggle,
  missingAdminCredential,
  categories,
  defaultIcons,
  displayVersion,
  nativeKey,
  artifactSize,
  access,
  type Tool,
  type Category,
} from './extensions'
import { authentication, credentials, sources, usesSecretHeader } from './extensions/mcp'
import BundleSummary from './extensions/BundleSummary.vue'
import ConnectionTest from './extensions/ConnectionTest.vue'
import ExtensionImport from './extensions/ExtensionImport.vue'
import NativePreview from './extensions/NativePreview.vue'
import ActionButton from '@/components/actions/ActionButton.vue'
import ConfirmAction from '@/components/feedback/ConfirmAction.vue'
import StatusText from '@/components/data/StatusText.vue'
import TabLine from '@/components/data/TabLine.vue'
import DisplayIcon from '@/components/icons/DisplayIcon.vue'
const props = defineProps<{ category: Category }>()
const emit = defineEmits<{ go: [category: Category, id?: string] }>()
const tab = computed({
  get: () => categories[props.category],
  set: (v: string) =>
    emit('go', Object.keys(categories).find((k) => categories[k as Category] === v) as Category),
})
const term = ref('')
const importing = ref(false)
const details = ref(false),
  confirm = ref(false),
  selectedId = ref(''),
  section = ref('基本信息')
const selected = computed(() => tools.value.find((t) => t.id === selectedId.value))
const action = ref<'删除' | '启用' | '禁用'>('删除')
watch(tab, () => {
  term.value = ''
  importing.value = details.value = confirm.value = false
})
const list = computed(() =>
  tools.value.filter(
    (t) =>
      t.perm === props.category &&
      [t.name, nativeKey(t), t.about].some((v) =>
        v.toLowerCase().includes(term.value.trim().toLowerCase()),
      ),
  ),
)
async function show(t: Tool) {
  if (t.perm === 'skills') {
    try {
      await loadOne(tools, t)
    } catch (e) {
      ElMessage.error(message(e))
      return
    }
  }
  selectedId.value = t.id
  section.value = '基本信息'
  details.value = true
}
function edit(t?: Tool) {
  if (props.category !== 'connectors' || (t && !canEdit(t))) return
  emit('go', props.category, t?.id ?? 'new')
}
function ask(t: Tool, remove = false) {
  if (remove ? !canDelete(t) : !canToggle(t)) return
  selectedId.value = t.id
  action.value = remove ? '删除' : t.enabled ? '禁用' : '启用'
  confirm.value = true
}
async function apply() {
  const t = selected.value
  if (!t || busy.value) return
  busy.value = true
  const ok = await write(tools, () =>
    api.change(t.id, t.revision, action.value === '删除' ? undefined : action.value === '启用'),
  )
  busy.value = false
  confirm.value = false
  if (ok) {
    details.value = false
    ElMessage.success(t.kind + action.value + '成功')
  }
}
</script>
<template>
  <div class="content extension-management">
    <div class="heading">
      <h1>扩展管理</h1>
      <ActionButton
        v-if="category !== 'connectors'"
        label="导入"
        kind="primary"
        @click="importing = true"
      />
      <ActionButton v-else label="新增" kind="primary" @click="edit()" />
    </div>
    <ExtensionImport
      v-if="category !== 'connectors'"
      :key="category"
      v-model="importing"
      :category="category"
      @imported="term = ''"
    />
    <div class="space-line market-bar">
      <TabLine v-model="tab" :labels="Object.values(categories)" />
      <ElInput
        v-model="term"
        clearable
        :placeholder="'搜索' + tab + '名称、标识或说明'"
        :aria-label="'搜索' + tab"
        :prefix-icon="Search"
      />
    </div>
    <div v-if="list.length" class="market-grid">
      <section
        v-for="t in list"
        :key="t.id"
        class="list-panel product"
        :class="{ builtin: t.builtIn }"
      >
        <div class="space-line">
          <div class="unit">
            <DisplayIcon :value="t.icon ?? defaultIcons[t.perm]" />
            <div class="names">
              <h2 :title="t.name">{{ t.name }}</h2>
              <p class="subtle">{{ t.kind }} · {{ displayVersion(t) }}</p>
            </div>
          </div>
          <span class="extension-status">
            <StatusText :enabled="t.enabled" />
          </span>
        </div>
        <p class="product-copy" :title="t.about">{{ t.about }}</p>
        <dl class="product-meta">
          <div>
            <template v-if="t.data?.mode === 'bundle'">
              <dt>兼容 DSH</dt>
              <dd>{{ t.data.manifest.engines?.dsh || '未声明' }}</dd>
            </template>
            <template v-else>
              <dt>适用客户端</dt>
              <dd>{{ t.clientRange }}</dd>
            </template>
          </div>
          <div v-if="t.kind === '连接器'">
            <dt>连接方式</dt>
            <dd>{{ access(t) }}</dd>
          </div>
          <div v-else>
            <dt>{{ t.kind === '技能' ? '文件大小' : '安装包大小' }}</dt>
            <dd>{{ artifactSize(t) }}</dd>
          </div>
        </dl>
        <footer class="button-line">
          <span v-if="t.builtIn" class="builtin-label">
            <LockKeyhole v-if="!canEdit(t)" :size="14" aria-hidden="true" />
            系统内置
          </span>
          <span v-else-if="t.perm !== 'connectors'" class="builtin-label">本地导入</span>
          <ActionButton label="详情" @click="show(t)" />
          <ActionButton v-if="canEdit(t)" label="编辑" @click="edit(t)" />
          <ElTooltip
            v-if="!t.enabled && missingAdminCredential(t)"
            content="请先编辑连接器，补全管理员凭据后再启用"
            placement="top"
          >
            <span class="blocked-action" tabindex="0">
              <ActionButton label="启用" disabled />
            </span>
          </ElTooltip>
          <ActionButton
            v-else-if="canToggle(t)"
            :label="t.enabled ? '禁用' : '启用'"
            @click="ask(t)"
          />
          <ActionButton v-if="canDelete(t)" label="删除" class="remove" @click="ask(t, true)" />
        </footer>
      </section>
    </div>
    <div v-else class="list-panel empty">
      <SearchX :size="32" />
      <b>{{ term ? '没有匹配的' : '暂无' }}{{ tab }}</b>
      <ActionButton v-if="term" kind="link" label="重置筛选" @click="term = ''" />
      <span v-else-if="category === 'skills'" class="subtle">
        点击右上角“导入”选择技能文件或文件夹
      </span>
      <span v-else-if="category === 'plugins'" class="subtle">点击右上角“导入”选择插件安装包</span>
      <span v-else class="subtle">点击右上角“新增”添加{{ tab }}</span>
    </div>
    <p class="footnote">
      <Info :size="16" />
      <span>
        <template v-if="tab === '连接器'">
          连接配置变更后，保存时版本号自动加 1。仅修改显示名称、用途说明或图标，版本号保持不变。
        </template>
        <template v-else-if="tab === '技能'">
          再次导入相同标识的技能即可检查更新。删除技能不会卸载客户端上的已有副本。
        </template>
        <template v-else>导入同名的更高版本安装包即可升级。系统内置插件随客户端更新。</template>
      </span>
    </p>
    <template v-if="selected">
      <ElDialog
        v-model="details"
        :title="selected.name"
        align-center
        width="min(650px,94vw)"
        class="panel-dialog extension-panel"
        destroy-on-close
      >
        <template #header="{ titleId, titleClass }">
          <div class="detail-heading">
            <DisplayIcon :value="selected.icon ?? defaultIcons[selected.perm]" />
            <span :id="titleId" :class="titleClass" role="heading" aria-level="2">
              {{ selected.name }}
            </span>
            <span class="extension-status">
              <StatusText :enabled="selected.enabled" />
            </span>
          </div>
        </template>
        <TabLine v-model="section" :labels="['基本信息', 'DSH 配置']" />
        <template v-if="section === '基本信息'">
          <p class="product-copy">{{ selected.about }}</p>
          <dl class="descriptions">
            <dt>类型与版本</dt>
            <dd>{{ selected.kind }} · {{ displayVersion(selected) }}</dd>
            <template v-if="selected.builtIn || selected.perm !== 'connectors'">
              <dt>来源</dt>
              <dd>{{ selected.builtIn ? '系统内置' : '本地导入' }}</dd>
            </template>
            <template v-if="selected.perm !== 'plugins'">
              <dt>适用客户端</dt>
              <dd>{{ selected.clientRange }}</dd>
            </template>
            <template v-if="selected.kind === '连接器'">
              <dt>连接方式</dt>
              <dd>
                {{ access(selected) }}
                <span
                  v-if="selected.data?.mode === 'mcpServer' && selected.data.transport === 'stdio'"
                  class="subtle"
                >
                  （仅支持在客户端测试）
                </span>
              </dd>
            </template>
            <template v-if="artifactSize(selected)">
              <dt>{{ selected.kind === '技能' ? '文件大小' : '安装包大小' }}</dt>
              <dd>{{ artifactSize(selected) }}</dd>
            </template>
          </dl>
          <template v-if="selected.data?.mode === 'skillDirectory'">
            <h3>技能信息</h3>
            <dl class="descriptions">
              <dt>技能标识</dt>
              <dd>{{ selected.data.name }}</dd>
              <dt>使用场景</dt>
              <dd>{{ selected.data.whenToUse || '未填写' }}</dd>
              <dt>允许模型调用</dt>
              <dd>{{ selected.data.modelInvocable ? '是' : '否' }}</dd>
              <dt>允许用户调用</dt>
              <dd>{{ selected.data.userInvocable ? '是' : '否' }}</dd>
              <dt>附带资源</dt>
              <dd>{{ Object.keys(selected.data.files).join('、') || '无' }}</dd>
            </dl>
          </template>
          <template v-else-if="selected.data?.mode === 'mcpServer'">
            <h3>MCP 配置</h3>
            <dl class="descriptions">
              <dt>名称</dt>
              <dd>{{ selected.data.serverName }}</dd>
              <template v-if="selected.data.transport === 'streamable-http'">
                <dt>URL</dt>
                <dd>{{ selected.data.url }}</dd>
                <dt>认证</dt>
                <dd>
                  {{
                    selected.data.auth === 'oauth'
                      ? 'OAuth（用户在客户端授权）'
                      : usesSecretHeader(selected.data)
                        ? '请求头密钥'
                        : authentication[selected.data.auth]
                  }}
                </dd>
                <template v-if="selected.data.auth === 'oauth' && selected.data.clientId">
                  <dt>Client ID</dt>
                  <dd>{{ selected.data.clientId }}</dd>
                </template>
                <template v-if="selected.data.auth === 'oauth' && selected.data.scope">
                  <dt>Scope</dt>
                  <dd>{{ selected.data.scope }}</dd>
                </template>
              </template>
              <template v-else>
                <dt>启动命令</dt>
                <dd>{{ selected.data.command }}</dd>
                <dt>工作目录</dt>
                <dd>{{ selected.data.cwd || '默认' }}</dd>
              </template>
              <template v-if="credentials(selected.data).length">
                <dt>凭据来源</dt>
                <dd>
                  <div
                    v-for="entry in credentials(selected.data)"
                    :key="entry.ref"
                    class="credential-origin"
                  >
                    <span>{{ entry.label }}</span>
                    <span>{{ sources[entry.credential.source] }}</span>
                  </div>
                </dd>
              </template>
            </dl>
          </template>
          <template v-else-if="selected.data">
            <h3>插件信息</h3>
            <BundleSummary :bundle="selected.data" />
          </template>
        </template>
        <NativePreview v-else-if="section === 'DSH 配置'" :tool="selected" />
        <template #footer>
          <ActionButton label="关闭" @click="details = false" />
          <ConnectionTest
            v-if="selected.data?.mode === 'mcpServer'"
            :mcp="selected.data"
            :owner="selected"
            :blocked="missingAdminCredential(selected)"
          />
          <ActionButton
            v-if="canEdit(selected)"
            label="编辑"
            kind="primary"
            @click="edit(selected)"
          />
        </template>
      </ElDialog>
      <ConfirmAction
        v-if="canToggle(selected) || canDelete(selected)"
        v-model="confirm"
        :title="action + selected.kind + '“' + selected.name + '”？'"
        :confirm-label="action"
        :busy="busy"
        :impact="action === '删除' ? '此操作无法撤销。' : '确认更改扩展状态。'"
        :danger="action !== '启用'"
        @confirm="apply"
      >
        <template v-if="action === '删除'">
          <template v-if="selected.perm === 'connectors'">此连接器的当前配置及管理员凭据</template>
          <template v-else>此{{ selected.kind }}及其全部版本</template>
          将被永久删除。客户端已有副本不会被卸载。如需暂时停用，请选择禁用。
        </template>
        <template v-else-if="action === '禁用'">
          禁用后，客户端将无法安装或升级此{{ selected.kind }}。已有副本不会被卸载。
        </template>
        <template v-else>启用后，符合版本与客户端权限要求的员工可安装或升级。</template>
      </ConfirmAction>
    </template>
  </div>
</template>
<style scoped>
.detail-heading {
  display: flex;
  align-items: center;
  gap: 10px;
  --icon-size: 30px;
  overflow-wrap: anywhere;
}
@media (max-width: 1300px) {
  .product .unit {
    --icon-size: 40px;
  }
}

.names {
  min-width: 0;
}
.names h2 {
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.product .product-copy {
  display: -webkit-box;
  -webkit-line-clamp: 3;
  -webkit-box-orient: vertical;
  overflow: hidden;
}
.extension-status {
  display: inline-flex;
  flex: none;
}
.extension-status :deep(span) {
  gap: 6px;
  padding: 3px 10px;
  border-radius: 20px;
  font-size: 12px;
  font-weight: 500;
  line-height: 18px;
  background: color-mix(in srgb, currentColor 9%, white);
}
.extension-status :deep(span)::before {
  content: '';
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: currentColor;
}

.product footer {
  justify-content: flex-end;
  flex-wrap: wrap;
}
@media (max-width: 340px) {
  .extension-management .product {
    padding-inline: 14px;
  }
}
.builtin-label {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  margin-right: auto;
  font-size: 13px;
  color: var(--muted);
}
.blocked-action {
  display: inline-flex;
  cursor: not-allowed;
}
.blocked-action button {
  pointer-events: none;
}
.product .remove {
  color: var(--danger);
}
.product .remove:hover {
  background: #fff4f5;
  border-color: #ffc3ca;
}
.product-meta dt {
  flex: none;
}
.extension-panel :deep(.descriptions) {
  grid-template-columns: 100px minmax(0, 1fr);
}
.extension-panel .descriptions:last-child {
  border: 0;
  padding: 0;
}
.credential-origin {
  display: flex;
  flex-wrap: wrap;
  gap: 2px 12px;
  overflow-wrap: anywhere;
}
.credential-origin + .credential-origin {
  margin-top: 6px;
}
.credential-origin span:last-child {
  color: var(--muted);
}
.extension-panel h3 {
  margin: 20px 0 14px;
  font-size: 15px;
  font-weight: 600;
}
</style>
