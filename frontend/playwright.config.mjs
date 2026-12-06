// frontend/playwright.config.mjs
// e2e 設定：前台以 next start 在 3200 埠啟動，後端為 backend/docker-compose.e2e.yml 的 18090／18091（先 npm run e2e:env:up、npm run build）

import { defineConfig, devices } from '@playwright/test';

export default defineConfig({
  testDir: './e2e',
  testMatch: '**/*.spec.mjs',
  // 功能開關是全站共用狀態，測試必須依序執行
  workers: 1,
  fullyParallel: false,
  retries: 0,
  reporter: [['list'], ['html', { open: 'never' }]],
  use: {
    baseURL: 'http://localhost:3200',
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
  },
  projects: [{ name: 'chromium', use: { ...devices['Desktop Chrome'] } }],
  webServer: {
    command: './node_modules/.bin/next start -p 3200',
    url: 'http://localhost:3200',
    reuseExistingServer: true,
    timeout: 60_000,
    env: {
      API_BASE_URL: 'http://localhost:18090',
      // Cloudflare 官方測試 site key：固定通過
      TURNSTILE_SITE_KEY: '1x00000000000000000000AA',
    },
  },
});
