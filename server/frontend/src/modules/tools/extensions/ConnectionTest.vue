<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from 'vue'
import { ElDialog, ElInput, ElMessage } from 'element-plus'
import { CircleCheck, CircleX, LoaderCircle, ChevronDown } from 'lucide-vue-next'
import ActionButton from '@/components/actions/ActionButton.vue'
import { authentication, checkMcp, credentials, usesSecretHeader, type Auth, type Mcp } from './mcp'
import { api, message } from '@/api/tools/extensions'
import { connector } from '../store'
import type { Tool } from '../extensions'

type Stage = 'inputs' | 'waiting' | 'running' | 'success' | 'failure'
const props = defineProps<{
  owner: Tool
  mcp: Mcp
  blocked?: boolean
  onInvalid?: (fields: string[]) => void
}>()
const local = computed(() => props.mcp.transport === 'stdio')

const visible = ref(false)
const stage = ref<Stage>('inputs')
const target = ref('')
const auth = ref<Auth>('none')
const labels = ref<string[]>([])
const temporary = ref<string[]>([])
const elapsed = ref(0)
const failure = ref<{ reason: string; retryable: boolean }>()
const names = ref<string[]>([])
let controller: AbortController | undefined

function cancel() {
  controller?.abort()
  temporary.value = []
}
onBeforeUnmount(cancel)

function open() {
  if (local.value || props.blocked) return
  const m = props.mcp
  // Only connection fields are required, even on an unsaved draft.
  const issues = checkMcp(m)
  const invalid = ['key', 'url', 'token', 'pairs', 'timeout'].filter((key) => issues[key])
  if (invalid.length) {
    if (props.onInvalid) props.onInvalid(invalid)
    else ElMessage.warning(issues[invalid[0]!])
    return
  }
  const url = new URL(m.url.trim())
  target.value = url.host + url.pathname
  auth.value = m.auth
  labels.value = credentials(m)
    .filter(({ credential }) => credential.source === 'user')
    .map(({ label }) => label)
  visible.value = true
  start()
}

function start() {
  cancel()
  elapsed.value = 0
  stage.value = 'inputs'
  if (labels.value.length) {
    temporary.value = labels.value.map(() => '')
    stage.value = 'inputs'
  } else run()
}

async function run() {
  if (temporary.value.some((v) => !v.trim()) || stage.value === 'running') return
  const request = new AbortController()
  controller = request
  const data = connector(props.mcp, temporary.value)
  temporary.value = []
  stage.value = 'running'
  const begin = performance.now()
  try {
    const result = await api.test(props.owner.id, props.owner.revision, data, request.signal)
    if (request.signal.aborted) return
    names.value = result.tools
    elapsed.value = Math.round(performance.now() - begin)
    stage.value = result.authorizationRequired ? 'waiting' : 'success'
  } catch (e) {
    if (request.signal.aborted) return
    failure.value = { reason: message(e), retryable: true }
    stage.value = 'failure'
  }
}
</script>
<template>
  <ActionButton
    label="测试连接"
    :disabled="local || blocked"
    :title="local ? '请在客户端测试本地命令' : blocked ? '请先完成认证配置' : undefined"
    @click="open"
  />
  <ElDialog
    v-model="visible"
    append-to-body
    title="测试连接"
    width="min(500px,94vw)"
    class="panel-dialog extension-panel connection-test"
    align-center
    destroy-on-close
    :close-on-click-modal="false"
    @close="cancel"
  >
    <div class="test-body">
      <div class="target">
        <span :title="target">{{ target }}</span>
        <span>
          {{
            usesSecretHeader(mcp) ? '请求头密钥' : auth === 'none' ? '无认证' : authentication[auth]
          }}
        </span>
      </div>
      <template v-if="stage === 'inputs'">
        <p>请为以下用户凭据填写临时测试值。仅本次测试使用，不会保存。</p>
        <div v-for="(label, i) in labels" :key="label" class="test-field">
          <label :for="'probe-field-' + i">{{ label }}</label>
          <ElInput
            :id="'probe-field-' + i"
            v-model="temporary[i]"
            type="password"
            autocomplete="new-password"
            placeholder="请输入临时测试值"
            @keyup.enter="run()"
          />
        </div>
      </template>
      <div v-else role="status" aria-live="polite" class="feedback">
        <template v-if="stage === 'running'">
          <h3 class="running">
            <LoaderCircle :size="19" class="spin" />
            正在测试连接…
          </h3>
        </template>
        <template v-else-if="stage === 'waiting'">
          <h3 class="running">服务可达，等待用户授权</h3>
          <p>已收到认证要求。请在客户端完成 OAuth 授权后查看可用工具。</p>
        </template>
        <template v-else-if="stage === 'success'">
          <h3 class="success">
            <CircleCheck :size="20" />
            连接成功
            <small>耗时 {{ elapsed }} ms</small>
          </h3>
        </template>
        <template v-else>
          <h3 class="failure">
            <CircleX :size="20" />
            测试失败
          </h3>
          <p>{{ failure?.reason }}</p>
        </template>
      </div>
      <details v-if="stage === 'success'">
        <summary>
          可用工具（{{ names.length }}）
          <ChevronDown :size="16" />
        </summary>
        <ul>
          <li v-for="tool in names" :key="tool">
            <code>{{ tool }}</code>
          </li>
        </ul>
      </details>
    </div>
    <template #footer>
      <ActionButton
        :label="['running', 'inputs'].includes(stage) ? '取消' : '关闭'"
        @click="visible = false"
      />
      <ActionButton
        v-if="stage === 'inputs'"
        label="开始测试"
        kind="primary"
        :disabled="temporary.some((value) => !value.trim())"
        @click="run()"
      />

      <ActionButton
        v-else-if="stage === 'failure' && failure?.retryable"
        label="重试"
        kind="primary"
        @click="start"
      />
    </template>
  </ElDialog>
</template>
<style scoped>
.test-body,
.test-field,
.feedback {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 16px;
  color: var(--text);
  overflow-wrap: anywhere;
}
.test-field,
.feedback {
  gap: 8px;
}
.target,
h3,
summary,
li {
  display: flex;
  align-items: center;
  gap: 8px;
}
.target,
summary,
li {
  justify-content: space-between;
}
.target,
small,
li span,
p {
  color: var(--muted);
  font-size: 13px;
}
.target span:first-child {
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.target span:last-child {
  flex: none;
}
h3,
p {
  margin: 0;
}
h3 {
  font-size: 16px;
  font-weight: 600;
}
h3 small {
  font-weight: 400;
  margin-left: auto;
  font-variant-numeric: tabular-nums;
}
.running {
  color: var(--primary);
}
.success {
  color: var(--positive);
}
.failure {
  color: var(--danger);
}
p {
  line-height: 1.7;
}
details {
  border: 1px solid var(--line);
  border-radius: 8px;
  overflow: hidden;
}
summary {
  cursor: pointer;
  list-style: none;
  padding: 10px 14px;
  font-weight: 500;
  background: var(--canvas);
}
summary::-webkit-details-marker {
  display: none;
}
details[open] summary svg {
  transform: rotate(180deg);
}
ul {
  list-style: none;
  padding: 0 14px;
  margin: 0;
}
li {
  padding: 10px 0;
  flex-wrap: wrap;
}
li + li {
  border-top: 1px solid var(--line);
}
code {
  font-size: 13px;
}
@media (prefers-reduced-motion: reduce) {
  .spin {
    animation: none;
  }
}
</style>
