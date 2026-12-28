<script setup lang="ts">
import type { Component } from 'vue'
defineProps<{
  label: string
  icon: Component
  value: string | number
  selected?: boolean
  filterable?: boolean
  tone?: 'positive' | 'danger' | 'primary' | 'online'
}>()
defineEmits<{ select: [] }>()
</script>
<template>
  <component
    :is="filterable ? 'button' : 'article'"
    :type="filterable ? 'button' : undefined"
    :aria-pressed="filterable ? !!selected : undefined"
    :class="tone"
    @click="filterable && $emit('select')"
  >
    <span>
      <component :is="icon" :size="17" aria-hidden="true" />
      {{ label }}
    </span>
    <strong>{{ value }}</strong>
    <div v-if="$slots.default"><slot /></div>
  </component>
</template>
<style scoped lang="scss">
article,
button {
  --accent: var(--primary);
  display: grid;
  min-width: 0;
  grid-template-columns: minmax(min-content, 1fr) minmax(0, min(40%, 170px));
  align-items: center;
  text-align: left;
  border: 1px solid var(--line);
  background: var(--surface);
  border-radius: var(--radius);
  padding: 14px 20px;
  gap: 4px;
  min-height: 96px;
}
button:hover,
button[aria-pressed='true'] {
  border-color: var(--accent);
}
span {
  display: flex;
  align-items: center;
  gap: 8px;
  color: var(--accent);
}
strong {
  grid-row: 2;
  font-size: clamp(22px, 2.3vw, 30px);
}
div {
  grid-row: 1/3;
  grid-column: 2;
  color: var(--accent);
  align-self: end;
  min-width: 0;
  margin-bottom: 4px;
}
@media (max-width: 600px) {
  article,
  button {
    padding: 12px;
  }
  span {
    gap: 5px;
    font-size: 13px;
    white-space: nowrap;
  }
}
.online {
  --accent: var(--online);
}
.positive {
  --accent: var(--positive);
}
.danger {
  --accent: var(--danger);
}
</style>
