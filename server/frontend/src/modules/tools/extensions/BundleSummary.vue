<script setup lang="ts">
import { platformText, dependencies, type Bundle } from './bundle'
defineProps<{ bundle: Bundle; compact?: boolean }>()
</script>
<template>
  <dl class="descriptions">
    <template v-if="!compact">
      <dt>安装包</dt>
      <dd>{{ bundle.filename }}</dd>
      <dt>包名</dt>
      <dd>{{ bundle.manifest.name }}</dd>
    </template>
    <dt>包版本</dt>
    <dd>{{ bundle.manifest.version }}</dd>
    <dt>补丁文件</dt>
    <dd>{{ bundle.patches.join('、') || '随客户端提供' }}</dd>
    <dt>兼容 DSH</dt>
    <dd>{{ bundle.manifest.engines?.dsh || '未声明' }}</dd>
    <template v-if="bundle.manifest.engines?.node">
      <dt>兼容 Node.js</dt>
      <dd>{{ bundle.manifest.engines.node }}</dd>
    </template>
    <dt>支持平台</dt>
    <dd>{{ platformText(bundle) }}</dd>
    <dt>依赖声明</dt>
    <dd>{{ dependencies(bundle).join('、') || '清单未声明外部依赖' }}</dd>
  </dl>
</template>
