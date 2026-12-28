<script setup lang="ts">
import wordmark from '@/assets/1panel.png'
import symbol from '@/assets/brand.svg?no-inline'

defineProps<{ compact?: boolean }>()
</script>

<template>
  <span class="brand-mark" role="img" aria-label="1Panel DSH">
    <img v-if="compact" class="symbol" :src="symbol" alt="" width="33" height="33" />
    <template v-else>
      <img class="wordmark" :src="wordmark" alt="" width="160" height="44" />
      DSH
    </template>
  </span>
</template>

<style scoped>
.brand-mark {
  display: inline-flex;
  align-items: center;
  gap: 0.25em;
  flex: none;
  color: #005eed;
  font:
    750 var(--brand-size, 24px) / 1 'Helvetica Neue',
    Arial,
    sans-serif;
  letter-spacing: -0.035em;
  white-space: nowrap;
}
.wordmark {
  width: auto;
  height: 1.125em;
  margin-bottom: 0.07em;
}
</style>
