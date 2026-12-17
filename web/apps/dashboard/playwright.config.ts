import { defineConfig, devices } from '@playwright/test';

// E2E against a real backend: start it first (`make dev`, or `omni all` in CI) with
// APP_ENV=development. Playwright starts Vite (dashboard and widget) unless they are already running.
const executablePath = process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE || undefined;

export default defineConfig({
  testDir: './e2e',
  forbidOnly: !!process.env.CI,
  retries: process.env.CI ? 1 : 0,
  reporter: process.env.CI ? [['list'], ['html', { open: 'never' }]] : 'list',
  use: {
    baseURL: 'http://localhost:5173',
    trace: 'off',
    // The journeys read the interface in Spanish unless they say otherwise (spec 0006).
    locale: 'es-ES',
  },
  projects: [
    { name: 'chromium', use: { ...devices['Desktop Chrome'], locale: 'es-ES', launchOptions: { executablePath } } },
  ],
  webServer: [
    { command: 'pnpm dev', url: 'http://localhost:5173', reuseExistingServer: true, timeout: 60_000 },
    // The web chat widget (spec 0028): the origin of its script and its iframe in development.
    {
      command: 'pnpm -C ../widget dev',
      url: 'http://localhost:5174/widget/frame',
      reuseExistingServer: true,
      timeout: 60_000,
    },
  ],
});
