<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { ElDialog, ElInput, ElCheckbox, ElRadioGroup, ElRadioButton } from 'element-plus'
import { X, Plus } from 'lucide-vue-next'
import IconButton from '@/components/actions/IconButton.vue'
import ActionButton from '@/components/actions/ActionButton.vue'
import ConnectionTest from './extensions/ConnectionTest.vue'
import ConnectorAuth from './extensions/ConnectorAuth.vue'
import CredentialInput from './extensions/CredentialInput.vue'
import {
  credentials,
  newCredential,
  newPair,
  readConnection,
  type Pair,
  type Credential,
  type Mcp,
} from './extensions/mcp'

import type { Tool } from './extensions'
const mcp = defineModel<Mcp>('mcp', { required: true })
const props = defineProps<{
  owner: Tool
  errors: Record<string, string>
  locked: boolean
}>()
const emit = defineEmits<{
  load: [value: Mcp, description: undefined, title: string]
  check: [key: string]
}>()
const settings = ref<HTMLElement>()
const local = computed(() => mcp.value.transport === 'stdio')
const rows = computed(() => (local.value ? mcp.value.env : mcp.value.headers))
const rowName = computed(() => (local.value ? '环境变量' : '请求头'))
const importing = ref(false),
  source = ref(''),
  error = ref('')
const admin = computed(() => credentials(mcp.value).some((c) => c.credential.source === 'admin'))

async function showTestErrors(invalid: string[]) {
  invalid.forEach((key) => emit('check', key))
  await nextTick()
  const field = settings.value?.querySelector<HTMLElement>('[data-check="' + invalid[0] + '"]')
  field?.scrollIntoView({ block: 'center' })
  const input =
    field?.querySelector<HTMLInputElement>('input[type=password]:placeholder-shown') ??
    field?.querySelector<HTMLInputElement>('input')
  input?.focus({ preventScroll: true })
}

function toggleSecret(row: Pair, checked: boolean) {
  row.value = ''
  row.secret = checked ? newCredential() : undefined
}
function invalidate(c?: Credential) {
  // New input belongs to the draft. A saved credential must be re-entered for a new target.
  if (c?.configured) c.configured = false
}
watch(
  () => mcp.value.url.trim(),
  () => {
    invalidate(mcp.value.token)
    mcp.value.headers.forEach((r) => invalidate(r.secret))
  },
)
watch(
  () =>
    JSON.stringify([
      mcp.value.command.trim(),
      mcp.value.args.map((a) => a.trim()).filter(Boolean),
      mcp.value.cwd.trim(),
    ]),
  () => {
    mcp.value.env.forEach((r) => invalidate(r.secret))
  },
)
function startImport() {
  source.value = ''
  error.value = ''
  importing.value = true
}
function read() {
  try {
    const m = readConnection(source.value)
    if (props.locked && m.serverName !== mcp.value.serverName)
      throw Error('请导入与当前 MCP 名称一致的配置')
    emit('load', m, undefined, m.serverName)
    importing.value = false
  } catch (e) {
    error.value = e instanceof Error ? e.message : '无法解析输入'
  }
}
</script>
<template>
  <section ref="settings" class="list-panel edit-block mcp-settings">
    <div class="space-line block-title">
      <h2>MCP 配置</h2>
      <div class="button-line">
        <ActionButton label="导入配置" @click="startImport" />
        <ConnectionTest :owner="owner" :mcp="mcp" @invalid="showTestErrors" />
      </div>
    </div>
    <div class="input-block" data-check="key">
      <label for="connector-name" class="required">名称</label>
      <ElInput
        id="connector-name"
        v-model="mcp.serverName"
        placeholder="例如 corp-kb"
        :readonly="locked"
        :aria-invalid="!!errors.key"
      />
      <small v-if="errors.key" role="alert">{{ errors.key }}</small>
      <small v-else>
        {{
          locked ? 'DSH 使用此名称标识服务，创建后不可修改。' : 'DSH 中的唯一名称，创建后不可修改。'
        }}
      </small>
    </div>
    <div class="input-block">
      <label>连接方式</label>
      <ElRadioGroup v-model="mcp.transport" aria-label="连接方式" class="transport">
        <ElRadioButton value="stdio">本地命令</ElRadioButton>
        <ElRadioButton value="streamable-http">URL</ElRadioButton>
      </ElRadioGroup>
    </div>
    <template v-if="local">
      <div class="input-block" data-check="command">
        <label for="connector-command" class="required">启动命令</label>
        <ElInput id="connector-command" v-model="mcp.command" placeholder="例如 node" />
        <small v-if="errors.command" role="alert">{{ errors.command }}</small>
        <small v-else>本地命令仅支持在客户端测试，请确保用户设备已安装所需程序。</small>
      </div>
      <div class="input-block">
        <label>参数</label>
        <div v-for="(_, index) in mcp.args" :key="index" class="argument">
          <ElInput
            v-model="mcp.args[index]"
            :aria-label="'参数 ' + (index + 1)"
            placeholder="每行一个参数"
          />
          <IconButton
            :size="16"
            :icon="X"
            :label="'删除参数 ' + (index + 1)"
            danger
            @click="mcp.args.splice(index, 1)"
          />
        </div>
        <button class="add-row" type="button" @click="mcp.args.push('')">
          <Plus :size="16" />
          添加参数
        </button>
      </div>
    </template>
    <template v-else>
      <div class="input-block" data-check="url">
        <label for="connector-url" class="required">URL</label>
        <ElInput id="connector-url" v-model="mcp.url" placeholder="https://" autocomplete="off" />
        <small v-if="errors.url" role="alert">{{ errors.url }}</small>
      </div>
      <ConnectorAuth v-model:mcp="mcp" :errors="errors" />
    </template>
    <div :key="rowName" class="input-block" data-check="pairs">
      <label>{{ rowName }}</label>
      <div v-for="(row, index) in rows" :key="index" class="pair">
        <ElInput
          v-model="row.key"
          :aria-label="rowName + '名称 ' + (index + 1)"
          placeholder="名称"
          @input="invalidate(row.secret)"
        />
        <CredentialInput
          v-if="row.secret"
          v-model:credential="row.secret"
          :label="rowName + ' ' + (index + 1) + ' '"
        />
        <ElInput
          v-else
          v-model="row.value"
          :aria-label="rowName + '值 ' + (index + 1)"
          placeholder="值"
          autocomplete="off"
        />
        <ElCheckbox :model-value="!!row.secret" @change="toggleSecret(row, !!$event)">
          作为密钥
        </ElCheckbox>
        <IconButton
          :size="16"
          :icon="X"
          :label="'删除' + rowName + ' ' + (index + 1)"
          danger
          @click="rows.splice(index, 1)"
        />
      </div>
      <button type="button" class="add-row" @click="rows.push(newPair())">
        <Plus :size="16" />
        添加{{ rowName }}
      </button>
      <small v-if="errors.pairs" role="alert">{{ errors.pairs }}</small>
    </div>
    <div v-if="local" class="input-block">
      <label for="connector-cwd">工作目录（可选）</label>
      <ElInput id="connector-cwd" v-model="mcp.cwd" placeholder="客户端上的工作目录" />
    </div>
    <p v-if="admin" class="edit-note">管理员凭据加密保存在服务端，保存后不再显示原值。</p>
  </section>
  <ElDialog
    v-model="importing"
    title="导入配置"
    width="min(600px,94vw)"
    class="panel-dialog extension-panel"
    align-center
    :close-on-click-modal="false"
    @closed="source = ''"
  >
    <div class="input-block">
      <p>
        粘贴单条 DSH 配置、config 对象或 mcpServers
        条目。请先移除明文密钥。导入的凭据引用默认由用户填写。
      </p>
      <ElInput
        v-model="source"
        type="textarea"
        class="code-text"
        aria-label="服务配置"
        :rows="10"
        :placeholder="
          JSON.stringify(
            {
              mcpServers: {
                'docs-search': {
                  transport: 'streamable-http',
                  url: 'https://docs.example.invalid/mcp',
                },
              },
            },
            null,
            2,
          )
        "
        @input="error = ''"
      />
      <small v-if="error" role="alert">{{ error }}</small>
    </div>
    <template #footer>
      <ActionButton label="取消" @click="importing = false" />
      <ActionButton label="确定" kind="primary" @click="read" />
    </template>
  </ElDialog>
</template>

<style scoped>
.mcp-settings {
  container-type: inline-size;
}
.transport {
  width: min(100%, 216px);
}
.pair,
.argument {
  display: grid;
  gap: 8px;
  align-items: start;
}
.argument {
  grid-template-columns: minmax(0, 1fr) 32px;
}
.pair {
  grid-template-columns: minmax(0, 2fr) minmax(160px, 3fr) auto 32px;
}
.pair :deep(.el-checkbox) {
  margin: 0 0 0 4px;
  height: 36px;
  white-space: nowrap;
}
.pair :deep(.icon-trigger),
.argument :deep(.icon-trigger) {
  margin-top: 2px;
}
.add-row {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 5px;
  border: 1px dashed var(--el-border-color);
  color: var(--text);
  border-radius: 6px;
  height: 36px;
}
.add-row:hover,
.add-row:focus-visible {
  color: var(--primary);
  border-color: var(--primary);
  background: var(--tint);
}
@container (max-width: 455px) {
  .pair {
    grid-template-columns: minmax(0, 1fr) auto 32px;
    align-items: center;
  }
  .pair > :nth-child(2) {
    grid-area: 2/1/3/-1;
  }
  .pair + .pair {
    border-top: 1px solid var(--line);
    padding-top: 10px;
  }
}
</style>
