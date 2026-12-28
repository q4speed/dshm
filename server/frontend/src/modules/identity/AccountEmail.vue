<script setup lang="ts">
import { computed } from 'vue'
import type { ManagedAccount } from '@/api/identity/accounts'

const props = defineProps<{ account: ManagedAccount; compact?: boolean }>()
const verified = computed(() => props.account.email || props.account.emailHint)
const pending = computed(() => props.account.pendingEmail || props.account.pendingHint)
</script>

<template>
  <span class="addresses" :class="{ compact }">
    <span v-if="verified" class="address" :title="verified">{{ verified }}</span>
    <span v-if="pending" class="pending">
      <span class="address" :title="pending">{{ pending }}</span>
      <small>待验证</small>
    </span>
    <span v-if="!verified && !pending" class="empty">未绑定</span>
  </span>
</template>

<style scoped>
.addresses {
  display: grid;
  gap: 2px;
  max-width: clamp(150px, 15vw, 310px);
}
.address {
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}
.pending {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}
small,
.empty {
  color: var(--muted);
}
small {
  flex: none;
  font-size: 12px;
}
.compact {
  min-width: 0;
  max-width: none;
}
.compact .address {
  white-space: normal;
  overflow-wrap: anywhere;
}
@media (max-width: 1399px) {
  .addresses:not(.compact) {
    max-width: 14vw;
  }
}
</style>
