<script setup lang="ts">
import { computed, useId } from 'vue'

const props = defineProps<{ values: number[] }>()
const shade = useId()
const line = computed(() => {
  const low = Math.min(...props.values)
  const range = Math.max(...props.values) - low
  if (!range) return 'M0 23 H108'
  const step = 108 / (props.values.length - 1)
  let previous = 0
  return props.values
    .map((value, index) => {
      const y = 36 - (30 * (value - low)) / range
      const mid = (index - 0.5) * step
      const point = index ? `C${mid} ${previous} ${mid} ${y} ${index * step} ${y}` : 'M0 ' + y
      previous = y
      return point
    })
    .join(' ')
})
</script>
<template>
  <svg v-if="values.length" viewBox="0 0 108 46" aria-hidden="true" preserveAspectRatio="none">
    <defs>
      <linearGradient :id="shade" x1="0" y1="0" x2="0" y2="1">
        <stop stop-color="currentColor" stop-opacity=".22" />
        <stop offset="1" stop-color="currentColor" stop-opacity=".01" />
      </linearGradient>
    </defs>
    <path :d="line + ' V46 H0 Z'" :fill="'url(#' + shade + ')'" />
    <path
      :d="line"
      fill="none"
      stroke="currentColor"
      stroke-width="1.8"
      vector-effect="non-scaling-stroke"
    />
  </svg>
</template>
<style scoped>
svg {
  display: block;
  width: 100%;
  height: 40px;
}
</style>
