<script setup lang="ts">
import { computed, ref, watch, watchEffect } from 'vue'
import { useRoute, RouterView } from 'vue-router'
import { ElConfigProvider } from 'element-plus'
import zh from 'element-plus/es/locale/lang/zh-cn'
import { useI18n } from 'vue-i18n'
import SideMenu from '@/layouts/SideMenu.vue'
import TopBar from '@/layouts/TopBar.vue'
import { useShell } from '@/layouts/shellStore'
import { useMedia } from '@/composables/useMedia'
import PageBoundary from './PageBoundary.vue'
import { requestCode, confirmPassword } from '@/api/public/confirm'
import { features, AccessGate, ProfileMenu } from './features'

const route = useRoute()
const { t } = useI18n()
const title = computed(() => t(String(route.meta.label ?? 'shell.title')))
watchEffect(() => {
  document.title = title.value + ' · 1Panel DSH'
})
const shell = useShell()
const mobile = useMedia('(max-width: 800px)')
const panel = ref<HTMLDialogElement>()
watch([mobile, () => route.path], shell.close)
watch(
  () => shell.menuOpen,
  (open) => {
    if (open) panel.value?.showModal()
    else panel.value?.close()
  },
)
</script>
<template>
  <ElConfigProvider :locale="zh">
    <AccessGate :send-code="requestCode" :save-password="confirmPassword">
      <div class="shell" :class="{ collapsed: shell.collapsed && !mobile, mobile }">
        <dialog
          v-if="mobile"
          id="navigation"
          ref="panel"
          :aria-label="t('shell.nav')"
          @close="shell.close"
          @click.self="shell.close"
        >
          <SideMenu :sections="features.sections" :compact="false" mobile @close="shell.close" />
        </dialog>
        <SideMenu
          v-else
          id="navigation"
          :sections="features.sections"
          :compact="shell.collapsed"
          :mobile="false"
          @toggle="shell.toggleSidebar"
        />
        <div class="workspace">
          <TopBar :expanded="shell.menuOpen" :title="title" :mobile="mobile" @open="shell.open">
            <template #profile><ProfileMenu /></template>
          </TopBar>
          <main>
            <RouterView v-slot="{ Component }">
              <PageBoundary :key="route.path"><component :is="Component" /></PageBoundary>
            </RouterView>
          </main>
        </div>
      </div>
    </AccessGate>
  </ElConfigProvider>
</template>
<style scoped lang="scss">
.shell {
  --top: 64px;
  --side: 218px;
  display: grid;
  grid-template-columns: var(--side) minmax(0, 1fr);
  &.collapsed {
    --side: 76px;
  }
  &.mobile {
    display: block;
    --top: 56px;
  }
}
#navigation {
  position: sticky;
  top: 0;
}
dialog#navigation {
  position: fixed;
  margin: 0;
  padding: 0;
  border: none;
  max-height: none;
  width: 236px;
  max-width: 90vw;
  &::backdrop {
    background: rgba(17, 30, 58, 0.34);
  }
}
main {
  padding: var(--edge);
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--gap);
}
@media (min-width: 801px) and (max-width: 1100px) {
  .shell:not(.collapsed) {
    --side: 186px;
  }
}
</style>
