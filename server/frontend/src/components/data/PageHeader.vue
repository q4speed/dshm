<script setup lang="ts">
defineProps<{ title: string }>()
</script>
<template>
  <div class="heading">
    <h1>{{ title }}</h1>
    <div v-if="$slots.default" class="actions"><slot /></div>
  </div>
</template>
<style scoped>
.heading,
.actions {
  display: flex;
  align-items: center;
  gap: var(--action-gap);
  flex-wrap: wrap;
}
.heading {
  min-height: var(--control);
  justify-content: space-between;
}
</style>
