<script setup lang="ts">
import { ElInput, ElRadioGroup, ElRadioButton } from 'element-plus'
import { authentication, type Mcp } from './mcp'
import CredentialInput from './CredentialInput.vue'

const mcp = defineModel<Mcp>('mcp', { required: true })
defineProps<{ errors: Record<string, string> }>()
</script>
<template>
  <div class="input-block">
    <label>认证</label>
    <ElRadioGroup v-model="mcp.auth" aria-label="认证" class="auth">
      <ElRadioButton v-for="(label, key) in authentication" :key="key" :value="key">
        {{ label }}
      </ElRadioButton>
    </ElRadioGroup>
    <small v-if="mcp.auth === 'oauth'">
      管理员可预填以下参数，用户首次连接时在客户端自行授权。
    </small>
  </div>
  <div v-if="mcp.auth === 'token'" class="input-block" data-check="token">
    <label>令牌</label>
    <CredentialInput v-model:credential="mcp.token" label="令牌" token />
    <small v-if="errors.token" role="alert">{{ errors.token }}</small>
  </div>
  <div v-if="mcp.auth === 'oauth'" class="two-fields">
    <div class="input-block">
      <label for="connector-client">Client ID（可选）</label>
      <ElInput id="connector-client" v-model="mcp.clientId" />
    </div>
    <div class="input-block">
      <label for="connector-scope">Scope（可选）</label>
      <ElInput id="connector-scope" v-model="mcp.scope" placeholder="多个范围以空格分隔" />
    </div>
  </div>
</template>
<style scoped>
.auth {
  width: min(100%, 330px);
}
@container (max-width: 455px) {
  .auth :deep(.el-radio-button:nth-child(2):not(:last-child)) {
    flex-grow: 1.45;
  }
}
</style>
