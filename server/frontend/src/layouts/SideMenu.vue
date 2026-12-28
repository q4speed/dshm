<script setup lang="ts">
import { PanelLeftClose, PanelLeftOpen, X } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import { RouterLink } from 'vue-router'
import type { NavigationItem } from '@/shared/navigation'
import BrandMark from '@/components/brand/BrandMark.vue'
import IconButton from '@/components/actions/IconButton.vue'
import ConnectionStatus from './ConnectionStatus.vue'
defineProps<{
  sections: { key: string; items: NavigationItem[] }[]
  compact: boolean
  mobile: boolean
}>()
const emit = defineEmits<{ close: []; toggle: [] }>()
const { t } = useI18n()
</script>
<template>
  <aside :class="{ compact }">
    <div class="brand">
      <BrandMark :compact="compact" />
      <IconButton v-if="mobile" :label="t('shell.closeNav')" :icon="X" @click="emit('close')" />
    </div>
    <nav :aria-label="t('shell.nav')">
      <section v-for="section in sections" :key="section.key">
        <h2 v-if="!compact">{{ t('nav.' + section.key) }}</h2>
        <RouterLink
          v-for="item in section.items"
          :key="item.id"
          :to="{ name: item.id }"
          :title="compact ? t(item.label) : undefined"
          :aria-label="t(item.label)"
          @click="emit('close')"
        >
          <component :is="item.icon" :size="18" aria-hidden="true" />
          <span v-if="!compact">{{ t(item.label) }}</span>
        </RouterLink>
      </section>
    </nav>
    <footer>
      <svg v-if="!compact" aria-hidden="true" viewBox="0 0 224 170" preserveAspectRatio="none">
        <path
          v-for="i in 25"
          :key="i"
          fill="none"
          stroke="currentColor"
          stroke-width=".8"
          :opacity="0.6 - i * 0.015"
          :d="
            'M-5 ' +
            (47 + i * 4.4) +
            ' C63 ' +
            (47 - i * 0.8) +
            ' 91 ' +
            (158 + i * 0.7) +
            ' 161 ' +
            (88 - i * 0.8) +
            ' S242 ' +
            (50 + i * 1.7) +
            ' 260 ' +
            (27 + i * 5)
          "
        />
      </svg>
      <div class="side-actions">
        <ConnectionStatus v-show="!compact" />
        <IconButton
          v-if="!mobile"
          :label="t(compact ? 'shell.expand' : 'shell.collapse')"
          :icon="compact ? PanelLeftOpen : PanelLeftClose"
          :aria-expanded="!compact"
          aria-controls="navigation"
          @click="emit('toggle')"
        />
      </div>
    </footer>
  </aside>
</template>
<style scoped lang="scss">
aside {
  height: 100dvh;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  background: var(--surface);
  border-right: 1px solid var(--line);
}
.brand {
  display: flex;
  align-items: center;
  justify-content: space-between;
  height: var(--top);
  padding: 0 clamp(12px, calc((var(--side) - 160px) / 2), 24px);
  @media (min-width: 801px) and (max-width: 1100px) {
    --brand-size: 22px;
  }
  @media (max-width: 800px) {
    padding: 0 16px;
  }
  flex: none;
}
nav {
  min-height: 0;
  overflow-y: auto;
  overscroll-behavior: contain;
  padding: 16px 14px 12px;
}
section + section {
  margin-top: 20px;
}
h2 {
  margin: 0 0 9px 15px;
  color: var(--muted);
  font-size: 12px;
  font-weight: 500;
  letter-spacing: 0.04em;
}
a {
  display: flex;
  align-items: center;
  gap: 13px;
  height: 43px;
  padding: 0 15px;
  border-radius: 8px;
  font-weight: 500;
  color: var(--text);
  & + a {
    margin-top: 5px;
  }
  &:hover {
    background: var(--canvas);
    color: var(--primary);
  }
  &[aria-current='page'] {
    background: var(--tint);
    color: var(--primary);
    font-weight: 600;
  }
}
footer {
  flex: none;
  margin-top: auto;
  padding-top: 10px;
  background: linear-gradient(var(--surface) 15%, #f0f6ff);
  color: #7bafff;
  > svg {
    display: block;
    width: 100%;
    height: clamp(50px, 100vh - 795px, 145px);
    margin-bottom: -12px;
    pointer-events: none;
  }
}
.side-actions {
  display: flex;
  align-items: center;
  justify-content: space-between;
  min-height: 56px;
  padding: 6px 14px 12px 0;
}
.compact {
  .brand,
  a {
    padding: 0;
    justify-content: center;
  }
  section + section {
    border-top: 1px solid var(--line);
    margin-top: 9px;
    padding-top: 9px;
  }
  footer {
    padding: 0;
    background: var(--surface);
    border-top: 1px solid var(--line);
  }
  .side-actions {
    padding-inline: 0;
    justify-content: center;
  }
}
@media (max-height: 830px) {
  section + section {
    margin-top: 14px;
  }
  a {
    height: 38px;
  }
  a + a {
    margin-top: 2px;
  }
  h2 {
    margin-bottom: 6px;
  }
}
@media (max-height: 710px) {
  footer > svg {
    display: none;
  }
}
</style>
