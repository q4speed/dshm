<script setup lang="ts">
const selected = defineModel<string>({ required: true })
defineProps<{ labels: string[] }>()
</script>
<template>
  <div class="tab-line">
    <button
      v-for="tab in labels"
      :key="tab"
      type="button"
      :aria-pressed="tab === selected"
      @click="selected = tab"
    >
      {{ tab }}
    </button>
  </div>
</template>

<style scoped>
.tab-line {
  display: flex;
  align-items: center;
  gap: 28px;
  margin: 0 0 var(--gap);
  border-bottom: 1px solid #e1e7f0;
}
.tab-line button {
  font-size: 15px;
  font-weight: 500;
  position: relative;
  padding: 5px 1px 12px;
  color: var(--muted);
  white-space: nowrap;
}
.tab-line button[aria-pressed='true'],
.tab-line button:hover {
  color: var(--primary);
}
.tab-line button[aria-pressed='true'] {
  font-weight: 600;
}
.tab-line button[aria-pressed='true']:after {
  content: '';
  position: absolute;
  bottom: -1px;
  left: 0;
  right: 0;
  height: 3px;
  border-radius: 3px 3px 0 0;
  background: var(--primary);
}
</style>
