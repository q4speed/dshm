<script setup lang="ts">
import { computed, onBeforeUnmount, ref, shallowRef } from 'vue'
import { ElDialog, ElMessage } from 'element-plus'
import { ArrowRight, FileText, FolderOpen, FileArchive } from 'lucide-vue-next'
import ActionButton from '@/components/actions/ActionButton.vue'
import DisplayIcon from '@/components/icons/DisplayIcon.vue'
import { defaultIcons } from '../extensions'
import TabLine from '@/components/data/TabLine.vue'
import { publishImport, useCatalog, loadOne } from '../store'
import { findSkill } from './skillRelease'
import { importSkill } from './skill'
import { planSkillRelease, type SkillRelease } from './skillRelease'
import { inspectBundle } from './bundle'
import { planBundleRelease, type BundleRelease } from './bundleRelease'
import BundleSummary from './BundleSummary.vue'
import BundleReview from './BundleReview.vue'
import NativePreview from './NativePreview.vue'

const props = defineProps<{ category: 'skills' | 'plugins' }>()
const tools = useCatalog(),
  saving = ref(false)
let upload: File[] = []
let folderSelected = false
const plugin = props.category === 'plugins'
const kind = plugin ? '插件' : '技能'
const initial = plugin ? '清单变更' : '文件变更'
const open = defineModel<boolean>({ required: true })
const emit = defineEmits<{ imported: [] }>()
const file = ref<HTMLInputElement>()
const folder = ref<HTMLInputElement>()
const pending = shallowRef<SkillRelease | BundleRelease>()
const section = ref(initial)
const unchanged = ref('')
const removed = computed(() =>
  pending.value && 'changes' in pending.value
    ? pending.value.changes.filter((c) => c.action === '移除').length
    : 0,
)
const error = ref('')
const reading = ref(false)
let revision = 0

function clear() {
  revision++
  upload = []
  pending.value = undefined
  section.value = initial
  unchanged.value = ''
  error.value = ''
  reading.value = false
}
onBeforeUnmount(clear)

async function read(input?: HTMLInputElement) {
  if (!input?.files?.length || reading.value) return
  const files = Array.from(input.files)
  input.value = ''
  await inspect(files, input === folder.value)
}
async function inspect(files: File[], isFolder: boolean) {
  clear()
  upload = files
  folderSelected = isFolder
  const current = revision
  reading.value = true
  try {
    if (plugin) {
      const data = await inspectBundle(files[0]!)
      if (revision !== current || !open.value) return
      const plan = planBundleRelease(tools.value, data)
      section.value = plan.previous ? initial : '插件信息'
      pending.value = plan
      return
    }
    const { skill, description } = await importSkill(files, isFolder)
    if (revision !== current || !open.value) return
    const currentSkill = findSkill(tools.value, skill.name)
    if (currentSkill && !currentSkill.builtIn) await loadOne(tools, currentSkill)
    if (revision !== current || !open.value) return
    const plan = planSkillRelease(tools.value, skill, description, isFolder)
    if (plan.previous && !plan.changes.length) {
      unchanged.value =
        '与“' + plan.previous.name + '”当前版本 v' + plan.previous.version + ' 内容一致，无需升级。'
      return
    }
    pending.value = plan
  } catch (e) {
    if (revision === current)
      error.value =
        e instanceof Error && e.name === 'Error'
          ? e.message
          : plugin
            ? '无法解析安装包，请检查压缩格式和清单。'
            : '读取失败，请检查技能文件'
  } finally {
    if (revision === current) reading.value = false
  }
}
async function confirm() {
  const plan = pending.value
  if (!plan || !open.value) return
  if (saving.value) return
  saving.value = true
  const ok = await publishImport(tools, plan.item, upload, folderSelected)
  saving.value = false
  if (!ok) return
  open.value = false
  emit('imported')
  ElMessage.success(
    plan.previous
      ? '“' + plan.item.name + '”已升级到 v' + plan.item.version
      : '已导入' + kind + '“' + plan.item.name + '”',
  )
}
</script>

<template>
  <ElDialog
    v-model="open"
    :title="(pending?.previous ? '升级' : '导入') + kind"
    class="panel-dialog extension-panel"
    :class="plugin ? 'plugin-import' : 'skill-import'"
    width="min(590px,94vw)"
    align-center
    destroy-on-close
    :close-on-click-modal="false"
    @closed="clear"
  >
    <template v-if="!pending">
      <template v-if="plugin">
        <input
          ref="file"
          hidden
          type="file"
          accept=".tgz,.tar.gz"
          aria-label="安装包"
          @change="read(file)"
        />
        <div class="sources package" :aria-busy="reading">
          <button type="button" aria-label="选择安装包" :disabled="reading" @click="file?.click()">
            <FileArchive :size="28" :stroke-width="1.7" />
            <strong>选择安装包</strong>
            <span>npm 打包的 .tgz 或 .tar.gz 文件，最大 32 MB</span>
          </button>
        </div>
        <p class="hint">
          从 package.json 读取包名和版本，并检查 dsh.bundle.patch
          指向的文件。同名插件仅允许升级，确认前不会更改现有版本。
        </p>
      </template>
      <template v-else>
        <input
          ref="file"
          hidden
          type="file"
          accept=".md"
          aria-label="技能文件"
          @change="read(file)"
        />
        <input
          ref="folder"
          hidden
          type="file"
          multiple
          webkitdirectory
          aria-label="技能文件夹"
          @change="read(folder)"
        />
        <div class="sources" :aria-busy="reading">
          <button type="button" aria-label="选择文件" :disabled="reading" @click="file?.click()">
            <FileText :size="28" :stroke-width="1.7" />
            <strong>选择文件</strong>
            <span>单个 Markdown 技能文件</span>
          </button>
          <button
            type="button"
            aria-label="选择文件夹"
            :disabled="reading"
            @click="folder?.click()"
          >
            <FolderOpen :size="28" :stroke-width="1.7" />
            <strong>选择文件夹</strong>
            <span>根目录包含 SKILL.md</span>
          </button>
        </div>
        <p class="hint">
          相同标识的技能会先预览变更，确认后升级。仅支持 UTF-8 文本文件，每次最多 200
          个文件，合计不超过 4 MB。
        </p>
      </template>
      <p v-if="reading" role="status">正在读取{{ kind }}文件…</p>
      <p v-else-if="unchanged" role="status">{{ unchanged }}</p>
      <p v-if="error" role="alert">{{ error }}</p>
    </template>
    <template v-else>
      <div class="summary">
        <DisplayIcon :value="pending.item.icon ?? defaultIcons[category]" />
        <div class="title">
          <strong>{{ pending.item.name }}</strong>
          <span v-if="pending.item.data.mode === 'bundle'">
            {{ pending.previous ? pending.item.data.manifest.name : pending.item.data.filename }} ·
            {{ pending.item.data.size }}
          </span>
          <span v-else>
            {{ pending.item.data.name }} ·
            {{ Object.keys(pending.item.data.files).length + 1 }} 个文件
          </span>
        </div>
        <ActionButton label="重新选择" kind="link" @click="clear" />
      </div>
      <template v-if="pending.previous">
        <div class="release">
          <div>
            {{ plugin ? '包版本' : '分发版本' }}
            <b>v{{ pending.previous.version }}</b>
            <ArrowRight :size="15" aria-label="升级到" />
            <b class="next">v{{ pending.item.version }}</b>
          </div>
        </div>
      </template>
      <template v-if="!('changes' in pending)">
        <TabLine
          v-model="section"
          :labels="pending.previous ? [initial, '当前版本', '新版本'] : ['插件信息', 'DSH 配置']"
        />
        <BundleReview
          v-if="pending.previous && section === initial"
          :previous="pending.previous.data"
          :next="pending.item.data"
        />
        <template v-else-if="section === '插件信息'">
          <p class="description">{{ pending.item.about }}</p>
          <BundleSummary :bundle="pending.item.data" compact />
        </template>
        <NativePreview
          v-else
          :key="section"
          :tool="section === '当前版本' && pending.previous ? pending.previous : pending.item"
        />
        <p v-if="!pending.previous" class="hint">
          确认时服务端将校验安装包和离线依赖，请确保必需依赖已随包提供。
        </p>
      </template>
      <template v-else-if="pending.previous">
        <TabLine v-model="section" :labels="[initial, '当前版本', '新版本']" />
        <template v-if="section === '文件变更'">
          <ul class="changes" aria-label="文件变更">
            <li v-for="change in pending.changes" :key="change.path">
              <span :data-action="change.action">{{ change.action }}</span>
              {{ change.path }}
            </li>
          </ul>
          <p v-if="pending.keptAttachments" class="hint">
            仅更新 SKILL.md，保留原有的 {{ pending.keptAttachments }} 个附件。
          </p>
          <p v-else-if="removed" class="hint removal">
            新文件夹缺少 {{ removed }} 个原有文件，升级后将从新版本中移除。
          </p>
        </template>
        <NativePreview
          v-else
          :key="section"
          :tool="section === '当前版本' ? pending.previous : pending.item"
        />
      </template>
      <template v-else>
        <p class="description">{{ pending.item.about }}</p>
        <NativePreview :tool="pending.item" />
        <p class="hint">确认导入后，符合条件的客户端即可安装此技能。</p>
      </template>
      <p v-if="pending.previous" class="hint">
        {{
          pending.item.enabled
            ? '确认后发布新版本，客户端可获取更新。'
            : '升级后仍保持禁用，重新启用后客户端才能安装或升级。'
        }}
      </p>
    </template>
    <template #footer>
      <ActionButton label="取消" :disabled="saving" @click="open = false" />
      <ActionButton
        :label="pending?.previous ? '升级' : '导入'"
        kind="primary"
        :busy="saving"
        :disabled="!pending || reading"
        @click="confirm"
      />
    </template>
  </ElDialog>
</template>

<style scoped>
.sources {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 14px;
}
.sources.package {
  grid-template-columns: 1fr;
}

.summary + .tab-line {
  margin-top: 12px;
}
:deep(.descriptions) {
  margin-bottom: 0;
}
.sources button {
  border: 1px dashed #c2cfe6;
  border-radius: 10px;
  background: #fafbfe;
  display: grid;
  justify-items: center;
  align-content: center;
  gap: 6px;
  padding: 24px 10px;
}
.sources button:not(:disabled):hover,
.sources button:focus-visible {
  border-color: var(--primary);
  background: var(--tint);
}
.sources svg {
  color: var(--primary);
  margin-bottom: 6px;
}
.sources strong,
.title strong {
  color: var(--ink);
  font-size: 15px;
  font-weight: 600;
}
.sources span,
.title span,
.hint {
  color: var(--muted);
  font-size: 13px;
  line-height: 1.65;
}
.hint,
p[role] {
  margin-top: 14px;
}
[role='alert'] {
  color: var(--danger);
  overflow-wrap: anywhere;
}
.summary {
  display: flex;
  align-items: center;
  gap: 12px;
}
.title {
  display: grid;
  gap: 2px;
  flex: 1;
  min-width: 0;
  overflow-wrap: anywhere;
}
.release,
.release div {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
}
.release {
  justify-content: space-between;
  background: var(--canvas);
  border-radius: 8px;
  padding: 12px 14px;
  margin: 18px 0;
  color: var(--muted);
  font-size: 13px;
}
.release b {
  color: var(--ink);
  font-weight: 600;
}
.release .next,
.changes span {
  color: var(--primary);
}
.changes {
  list-style: none;
  padding: 0;
  margin: 0;
  max-height: min(31vh, 228px);
  overflow: auto;
}
.changes li {
  display: flex;
  align-items: baseline;
  gap: 14px;
  padding: 9px 0;
  color: var(--text);
  overflow-wrap: anywhere;
}
.changes li + li {
  border-top: 1px solid var(--line);
}
.changes span {
  flex: none;
  font-weight: 500;
  font-size: 13px;
}
.changes [data-action='新增'],
[role='status'] {
  color: var(--success, #07845d);
}
.changes [data-action='移除'],
.removal {
  color: var(--danger);
}
.description {
  margin: 14px 0 18px;
  line-height: 1.65;
  overflow-wrap: anywhere;
}
:deep(.native-view pre) {
  max-height: min(32vh, 255px);
}
@media (max-width: 510px) {
  .sources {
    grid-template-columns: 1fr;
    gap: 10px;
  }
  .sources button {
    grid-template-columns: 32px 1fr;
    gap: 3px 12px;
    justify-items: start;
    text-align: left;
    padding: 14px;
  }
  .sources svg {
    grid-row: span 2;
    align-self: center;
    margin: 0;
  }
  .summary {
    --icon-size: 36px;
    gap: 8px;
  }
}
</style>
