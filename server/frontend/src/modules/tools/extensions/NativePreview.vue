<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { ElMessage, ElSelect, ElOption } from 'element-plus'
import ActionButton from '@/components/actions/ActionButton.vue'
import { nativeFiles, type Tool } from '../extensions'
const props = defineProps<{ tool: Tool }>()
const files = computed(() => nativeFiles(props.tool))
const current = ref('')
watch(
  files,
  (v) => {
    current.value = Object.keys(v)[0] || ''
  },
  { immediate: true },
)
async function copy() {
  try {
    await navigator.clipboard.writeText(files.value[current.value] ?? '')
    ElMessage.success('已复制')
  } catch {
    ElMessage.info('请手动选择内容复制')
  }
}
</script>
<template>
  <div class="native-view">
    <div class="space-line">
      <ElSelect v-if="Object.keys(files).length > 1" v-model="current" aria-label="预览文件">
        <ElOption v-for="(_, file) in files" :key="file" :label="file" :value="file" />
      </ElSelect>
      <strong v-else>{{ current }}</strong>
      <ActionButton label="复制" kind="link" @click="copy" />
    </div>
    <pre>{{ files[current] }}</pre>
    <p v-if="tool.data?.mode !== 'skillDirectory'" class="subtle">
      {{
        tool.data?.mode === 'mcpServer'
          ? '令牌和密钥仅显示 DSH 凭据引用。凭据来源可在连接器详情中查看。'
          : tool.builtIn && !tool.bytes
            ? '预装的企业插件随客户端更新。此处展示预装信息。'
            : '此处展示插件包的配置摘要，原始清单保留在安装包中。'
      }}
    </p>
  </div>
</template>
<style scoped>
.native-view {
  display: grid;
  gap: 12px;
  min-width: 0;
}
.native-view .el-select {
  width: min(80%, 360px);
}
.native-view pre {
  border: 1px solid var(--line);
  background: #f7f9fc;
  border-radius: 8px;
  padding: 16px;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  max-height: 48vh;
  overflow: auto;
  margin: 0;
  color: var(--text);
  font:
    13px/1.75 ui-monospace,
    Menlo,
    monospace;
  user-select: text;
}
.native-view .space-line {
  margin: 0;
}
</style>
