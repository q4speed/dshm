import { createRouter, createWebHashHistory } from 'vue-router'
import { features } from './features'
import PendingModule from './PendingModule.vue'
import FeaturePage from './FeaturePage.vue'

export const router = createRouter({
  history: createWebHashHistory(),
  routes: [
    { path: '/', redirect: '/' + (features.pages[0]?.id ?? 'missing') },
    ...features.pages.map((item) => ({
      name: item.id,
      path: '/' + item.id,
      component:
        item.view && !document.documentElement.dataset.preview ? FeaturePage : PendingModule,
      props: item.view ? { load: item.view } : false,
      meta: { label: item.label },
    })),
    {
      path: '/:pathMatch(.*)*',
      name: 'not-found',
      component: PendingModule,
      meta: { label: 'shell.unknown' },
    },
  ],
  scrollBehavior: () => ({ top: 0 }),
})
