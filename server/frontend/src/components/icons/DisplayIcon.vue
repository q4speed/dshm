<script setup lang="ts">
import { computed } from 'vue'
import { glyphs, palette, type IconValue } from './catalog'
const props = defineProps<{ value: IconValue }>()
const tint = computed(() => (props.value.type === 'preset' ? palette[props.value.color] : null))
</script>

<template>
  <span
    class="display-icon"
    aria-hidden="true"
    :style="tint ? { color: tint.fg, backgroundColor: tint.bg } : undefined"
  >
    <img v-if="value.type === 'upload'" :src="value.src" alt="" draggable="false" />
    <component :is="glyphs[value.name].icon" v-else :stroke-width="1.75" />
  </span>
</template>

<style scoped>
.display-icon {
  width: var(--icon-size, 48px);
  aspect-ratio: 1;
  display: grid;
  place-items: center;
  flex: none;
  border-radius: 26%;
  overflow: hidden;
}
.display-icon svg {
  width: 54%;
  height: 54%;
}
.display-icon img {
  width: 100%;
  height: 100%;
  object-fit: contain;
}
</style>
