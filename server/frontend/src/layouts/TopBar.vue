<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { PanelLeft, ChevronRight, House } from 'lucide-vue-next'
import IconButton from '@/components/actions/IconButton.vue'
import BrandMark from '@/components/brand/BrandMark.vue'
defineProps<{ expanded: boolean; title: string; mobile: boolean }>()
defineEmits<{ open: [] }>()
const { t } = useI18n()
</script>
<template>
  <header>
    <IconButton
      v-if="mobile"
      :label="t(expanded ? 'shell.collapse' : 'shell.expand')"
      :aria-expanded="expanded"
      aria-controls="navigation"
      :icon="PanelLeft"
      @click="$emit('open')"
    />
    <BrandMark v-if="mobile" />
    <div v-else class="crumbs">
      <span>{{ t('shell.title') }}</span>
      <ChevronRight :size="14" aria-hidden="true" />
      <strong>{{ title }}</strong>
    </div>
    <div class="tools">
      <a
        href="/"
        target="_blank"
        rel="noreferrer"
        :title="t('shell.home')"
        :aria-label="t('shell.home')"
      >
        <House :size="18" />
      </a>
      <slot name="profile">
        <span class="preview">{{ t('shell.preview') }}</span>
      </slot>
    </div>
  </header>
</template>
<style scoped lang="scss">
header {
  position: sticky;
  top: 0;
  z-index: 4;
  display: flex;
  align-items: center;
  height: var(--top);
  padding: 0 var(--edge);
  gap: 16px;
  border-bottom: 1px solid var(--line);
  background: var(--surface);
  color: var(--muted);
}
.crumbs,
.tools {
  display: flex;
  align-items: center;
  gap: 12px;
}
.preview {
  margin-left: 8px;
  font-size: 13px;
  padding-left: 16px;
  border-left: 1px solid var(--line);
}
.crumbs strong {
  font-weight: 500;
}
.tools {
  margin-left: auto;
  gap: 9px;
}
a {
  display: grid;
  place-items: center;
  width: 32px;
  height: 32px;
  color: inherit;
  border-radius: 6px;
}
a:hover {
  background: var(--tint);
  color: var(--primary);
}
@media (max-width: 800px) {
  header {
    --brand-size: 19px;
    gap: 8px;
  }
}
@media (max-width: 460px) {
  .preview {
    display: none;
  }
}
@media (max-width: 360px) {
  header {
    --brand-size: 16px;
  }
}
</style>
