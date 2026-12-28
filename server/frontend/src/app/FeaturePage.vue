<script setup lang="ts">
import { defineAsyncComponent, h } from 'vue'
import type { NavigationItem } from '@/shared/navigation'
import PageState from '@/components/feedback/PageState.vue'

// The loader runs inside PageBoundary, including failures while fetching a chunk.
const props = defineProps<{ load: NonNullable<NavigationItem['view']> }>()
const page = defineAsyncComponent({
  loader: async () => (await props.load()).default,
  loadingComponent: () => h(PageState, { state: 'loading' }),
  timeout: 20000,
})
</script>
<template><component :is="page" /></template>
