<script setup lang="ts">
import { computed } from 'vue'
import { platformText, type Bundle } from './bundle'

const props = defineProps<{ previous: Bundle; next: Bundle }>()
function fields(b: Bundle) {
  const m = b.manifest
  const versions = (deps?: Record<string, string>) =>
    Object.entries(deps ?? {})
      .sort(([a], [b]) => a.localeCompare(b))
      .map(([name, version]) => name + '@' + version)
      .join('、') || '无'
  return {
    '兼容 DSH': m.engines?.dsh || '未声明',
    '兼容 Node.js': m.engines?.node || '未声明',
    支持平台: platformText(b),
    补丁文件: b.patches.join(' → '),
    依赖: versions(m.dependencies),
    可选依赖: versions(m.optionalDependencies),
    宿主依赖: versions(m.peerDependencies),
    说明: m.description || '未提供',
  }
}
const changes = computed(() => {
  const before = fields(props.previous)
  const after = fields(props.next)
  return (Object.keys(before) as (keyof typeof before)[])
    .filter((k) => before[k] !== after[k])
    .map((label) => ({ label, before: before[label], after: after[label] }))
})
</script>
<template>
  <table v-if="changes.length" class="manifest-diff" aria-label="插件清单变更">
    <thead>
      <tr>
        <th>变更项</th>
        <th>当前版本</th>
        <th>新版本</th>
      </tr>
    </thead>
    <tbody>
      <tr v-for="change in changes" :key="change.label">
        <th scope="row">{{ change.label }}</th>
        <td>{{ change.before }}</td>
        <td>{{ change.after }}</td>
      </tr>
    </tbody>
  </table>
  <p v-else class="subtle">兼容范围、补丁路径、依赖声明和说明均未变化。</p>
  <p class="subtle note">仅比较清单中的上述信息，未运行或比对插件代码。</p>
</template>
<style scoped>
.manifest-diff {
  width: 100%;
  min-width: 0;
  white-space: normal;
  table-layout: fixed;
  border-collapse: collapse;
  font-size: 13px;
}
.manifest-diff th,
.manifest-diff td {
  height: auto;
  vertical-align: top;
  padding: 10px 8px;
  text-align: left;
  overflow-wrap: anywhere;
  line-height: 1.6;
}
th {
  font-weight: 500;
  color: var(--muted);
}
.manifest-diff th:first-child {
  padding-left: 8px;
  width: 24%;
}
tbody th {
  background: transparent;
}
tbody tr {
  border-bottom: 1px solid var(--line);
}
.note {
  font-size: 13px;
  margin: 12px 0;
}
</style>
