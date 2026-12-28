<script setup lang="ts">
import { onErrorCaptured, ref } from 'vue'
import PageState from '@/components/feedback/PageState.vue'
const failed = ref(false)
onErrorCaptured(() => {
  failed.value = true
  return false
})
</script>
<template>
  <PageState v-if="failed" state="failed" @retry="failed = false" />
  <slot v-else />
</template>
