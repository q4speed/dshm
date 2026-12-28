<script setup lang="ts">
import { useRoute, RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import PageHeader from '@/components/data/PageHeader.vue'
import PageState from '@/components/feedback/PageState.vue'
import { features } from './features'
const route = useRoute()
const { t } = useI18n()
</script>
<template>
  <PageHeader :title="t(String(route.meta.label))" />
  <section>
    <PageState
      state="empty"
      :icon="features.pages.find((item) => item.id === route.name)?.icon"
      :message="t(route.name === 'not-found' ? 'shell.unknown' : 'shell.pending')"
    >
      <RouterLink v-if="route.name === 'not-found'" to="/">{{ t('shell.return') }}</RouterLink>
    </PageState>
  </section>
</template>
<style scoped>
section {
  display: grid;
  min-height: clamp(280px, 48vh, 520px);
  background: var(--surface);
  border: 1px solid var(--line);
  border-radius: var(--radius);
}
</style>
