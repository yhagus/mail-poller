import { defineConfig, devices } from '@playwright/test'

const isCI = Boolean(process.env.CI)

// Each test starts its own service on a free port (tests/e2e/fixtures.ts), so there is
// no web server here and tests can run at the same time.
export default defineConfig({
  testDir: 'tests/e2e',
  globalSetup: './tests/e2e/build-service.ts',
  fullyParallel: true,
  forbidOnly: isCI,
  reporter: isCI ? [['list'], ['html', { open: 'never' }]] : 'list',
  use: { trace: 'retain-on-failure' },
  projects: [{ name: 'chromium', use: devices['Desktop Chrome'] }],
})
