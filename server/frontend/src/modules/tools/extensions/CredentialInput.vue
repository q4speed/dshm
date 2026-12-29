<script setup lang="ts">
import { ElSelect, ElOption, ElInput } from 'element-plus'
import { sources, type Credential } from './mcp'
const credential = defineModel<Credential>('credential', { required: true })
defineProps<{ label: string; token?: boolean }>()
</script>

<template>
  <div class="credential-input">
    <div class="credential-fields" :class="{ personal: credential.source === 'user' }">
      <ElSelect
        v-model="credential.source"
        :aria-label="label + '凭据来源'"
        @change="credential.input = undefined"
      >
        <ElOption v-for="(text, value) in sources" :key="value" :label="text" :value="value" />
      </ElSelect>
      <ElInput
        v-if="credential.source === 'admin'"
        v-model="credential.input"
        type="password"
        autocomplete="new-password"
        :aria-label="label + '值'"
        :placeholder="
          credential.configured
            ? '已配置，留空不变'
            : credential.configured === false
              ? '请重新输入'
              : token
                ? '请输入令牌'
                : '请输入密钥'
        "
      />
      <small v-else>安装时在客户端填写</small>
    </div>
  </div>
</template>
<style scoped>
.credential-input {
  container-type: inline-size;
  min-width: 0;
}
.credential-fields {
  display: grid;
  grid-template-columns: 160px minmax(0, 1fr);
  align-items: center;
  gap: 8px;
}
.credential-fields small {
  padding-left: 4px;
}
@container (max-width: 299px) {
  .credential-fields {
    grid-template-columns: minmax(0, 1fr);
  }
  .personal small {
    display: none;
  }
}
</style>
