import { defineConfig, devices } from '@playwright/test';

/**
 * E2E web Admin (ADR 0014): chạy trên web :3000, API :4000, Postgres và Mailpit của máy dev (`pnpm infra:up`,
 * `pnpm backend:dev`). Web chưa chạy thì Playwright tự bật `pnpm dev`; backend phải bật trước, thiếu thì test báo lỗi.
 * Chạy: `pnpm --filter @htx/web e2e`.
 */
export default defineConfig({
  testDir: './e2e',
  // Các test dùng chung một DB và tài khoản Admin mẫu: chạy lần lượt cho dễ đọc lỗi.
  workers: 1,
  fullyParallel: false,
  forbidOnly: !!process.env.CI,
  retries: process.env.CI ? 1 : 0,
  reporter: [['list'], ['html', { open: 'never', outputFolder: 'playwright-report' }]],
  use: {
    baseURL: process.env.E2E_BASE_URL ?? 'http://localhost:3000',
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
    actionTimeout: 15_000,
    navigationTimeout: 60_000,
  },
  // Lần đầu mở trang, next dev còn biên dịch: cho mỗi test đủ thời gian.
  timeout: 120_000,
  projects: [{ name: 'chromium', use: { ...devices['Desktop Chrome'] } }],
  webServer: {
    command: 'pnpm dev',
    url: 'http://localhost:3000/admin/login',
    reuseExistingServer: true,
    timeout: 180_000,
  },
});
