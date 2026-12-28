import { defineConfig } from '@playwright/test'
export default defineConfig({
  testDir: '../tests/e2e',
  use: {
    baseURL: 'http://127.0.0.1:18181',
    browserName: 'firefox',
    locale: 'zh-CN',
    reducedMotion: 'reduce',
  },
  workers: 1,
  webServer: {
    command:
      'cd .. && env -i ONEPANEL_DSH_CONFIG=tests/fixtures/e2e.yaml dist/$(cat VERSION)/1panel-dsh serve',
    url: 'http://127.0.0.1:18181/api/v1/health/ready',
    reuseExistingServer: false,
    stderr: 'ignore',
  },
})
