import { defineConfig } from '@playwright/test'

export default defineConfig({
  testDir: './tests',
  testIgnore: 'real-backend.spec.ts',
  use: {
    baseURL: 'http://127.0.0.1:4174',
    launchOptions: process.env.PLAYWRIGHT_CHROME_PATH
      ? { executablePath: process.env.PLAYWRIGHT_CHROME_PATH }
      : {},
  },
  webServer: {
    command: 'pnpm dev --host 127.0.0.1 --port 4174 --strictPort',
    url: 'http://127.0.0.1:4174/app/',
    reuseExistingServer: false,
  },
})
