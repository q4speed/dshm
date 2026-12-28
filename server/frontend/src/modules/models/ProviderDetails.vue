<script setup lang="ts">
import { ref, computed } from 'vue'
import { ElDialog, ElMessage } from 'element-plus'
import ActionButton from '@/components/actions/ActionButton.vue'
import ConfirmAction from '@/components/feedback/ConfirmAction.vue'
import ModelTestRow from './ModelTestRow.vue'
import StatusText from '@/components/data/StatusText.vue'
import { api, failure } from '@/api/models/providers'
import { fromServer, runProbe } from './providerData'
import {
  address,
  title,
  protocols,
  settings,
  enabledModels,
  inputs,
  type Provider,
} from './profiles'

const emit = defineEmits<{ edit: [p: Provider]; changed: [] }>()
const active = ref<Provider>()
const details = ref(false),
  config = ref(false),
  confirming = ref(false),
  deleting = ref(false)
const providers = ref<Provider[]>([])
const busy = ref(false)
async function show(key: string, p?: Provider) {
  if (busy.value) return
  if (key === 'config') {
    busy.value = true
    try {
      const all: Provider[] = []
      for (let page = 1; ; page++) {
        const part = await api.list({ page, pageSize: 100, status: 'enabled' })
        all.push(...part.items.map(fromServer))
        if (all.length >= part.total || !part.items.length) break
      }
      providers.value = all
    } catch (e) {
      ElMessage.error(failure(e))
      return
    } finally {
      busy.value = false
    }
  }
  active.value = p
  if (key === 'config') config.value = true
  else if (key === 'details') details.value = true
  else if (p) {
    deleting.value = key === 'delete'
    if (
      !deleting.value &&
      !p.enabled &&
      (!enabledModels(p).length || (!p.hasKey && p.kind !== 'custom'))
    ) {
      ElMessage.warning('请先编辑提供商，检查密钥并启用至少一个模型')
      return
    }
    confirming.value = true
  }
}
defineExpose({ show })
const action = computed(() =>
  deleting.value ? '删除提供商' : active.value?.enabled ? '禁用提供商' : '启用提供商',
)
const impact = computed(() => {
  const p = active.value!
  const size = enabledModels(p).length
  if (deleting.value)
    return (
      '永久删除此提供商、关联密钥和 ' + p.models.length + ' 个模型的配置，无法恢复。历史用量保留。'
    )
  return p.enabled
    ? '将停用该提供商下的 ' + size + ' 个可用模型。配置和密钥仍保留在服务端。'
    : '将启用此提供商及其 ' + size + ' 个可用模型。'
})
async function apply() {
  const p = active.value
  if (!p?.providerId || !p.revision || busy.value) return
  busy.value = true
  try {
    if (deleting.value) await api.remove(p.providerId, p.revision)
    else await api.toggle(p.providerId, p.revision, !p.enabled)
    ElMessage.success(deleting.value ? '提供商已删除' : p.enabled ? '提供商已禁用' : '提供商已启用')
  } catch (e) {
    ElMessage.error(failure(e))
  } finally {
    busy.value = false
    confirming.value = false
    emit('changed')
  }
}
</script>
<template>
  <ElDialog
    v-model="details"
    title="提供商详情"
    width="min(680px,94vw)"
    align-center
    destroy-on-close
  >
    <div v-if="active" class="provider-facts">
      <header>
        <strong>{{ title(active) }}</strong>
        <span>{{ active.id }}</span>
        <StatusText :enabled="active.enabled" />
      </header>
      <dl>
        <dt>API 密钥</dt>
        <dd>{{ active.hasKey ? '••••••••••••' : '未配置' }}</dd>
        <dt>API 协议</dt>
        <dd>{{ protocols[active.api] }}</dd>
        <dt>API 地址</dt>
        <dd>{{ address(active) || '按提供商配置' }}</dd>
        <dt>重试策略</dt>
        <dd>
          {{
            !active.retryPolicy
              ? '默认（仅临时错误）'
              : active.retryPolicy.mode === 'always'
                ? '所有错误'
                : '仅临时错误'
          }}
        </dd>
      </dl>
      <h3>模型（{{ active.models.length }}）</h3>
      <div class="provider-items">
        <article v-for="m in active.models" :key="m.id">
          <ModelTestRow
            :model="m"
            :probe="(id, signal) => runProbe(active!, '', id, signal)"
            :disabled-reason="
              !active.hasKey && active.kind !== 'custom' ? '请先编辑提供商并填写 API 密钥' : ''
            "
          >
            <div class="model-name">
              {{ m.id }}
              <small>{{ m.name }}</small>
              <p>
                {{ inputs(m).includes('text') ? '文本' : '' }}
                {{ inputs(m).includes('image') ? '图片' : '' }}
              </p>
            </div>
            <template #before><StatusText :enabled="active.enabled && !m.disabled" /></template>
          </ModelTestRow>
        </article>
      </div>
    </div>
    <template #footer>
      <ActionButton label="关闭" @click="details = false" />
      <ActionButton label="编辑" kind="primary" @click="active && emit('edit', active)" />
    </template>
  </ElDialog>
  <ElDialog
    v-model="config"
    title="DSH 配置预览"
    width="min(740px,94vw)"
    align-center
    destroy-on-close
  >
    <p>仅展示已启用的模型。API 密钥只显示凭据引用。</p>
    <pre>{{ JSON.stringify(settings(providers), null, 2) }}</pre>
    <template #footer><ActionButton label="关闭" @click="config = false" /></template>
  </ElDialog>
  <ConfirmAction
    v-if="active"
    v-model="confirming"
    :busy="busy"
    :title="action + '「' + title(active) + '」？'"
    :impact="impact"
    :danger="deleting || active.enabled"
    :confirm-label="deleting ? '永久删除' : action"
    @confirm="apply"
  />
</template>
<style scoped>
.provider-facts {
  display: grid;
  gap: 16px;
  overflow-wrap: anywhere;
}
header {
  display: flex;
  gap: 12px;
  align-items: center;
  justify-content: space-between;
}
header {
  flex-wrap: wrap;
}
.model-name {
  min-width: 0;
}
header strong {
  font-size: 16px;
}
header > span:first-of-type {
  margin-right: auto;
  color: var(--muted);
}
dl {
  display: grid;
  grid-template-columns: 88px 1fr;
  gap: 10px;
}
dt,
small,
article p {
  color: var(--muted);
}
article p {
  font-size: 12px;
  margin-top: 4px;
}
article {
  padding: 12px 14px;
  border-bottom: 1px solid var(--line);
}
article:last-child {
  border: 0;
}
.provider-items {
  overflow: auto;
  max-height: 32vh;
  border-radius: 9px;
  border: 1px solid var(--line);
}
pre {
  padding: 16px;
  background: var(--canvas);
  line-height: 1.7;
  font-size: 13px;
  border-radius: 9px;
  overflow: auto;
  max-height: 54vh;
}
</style>
