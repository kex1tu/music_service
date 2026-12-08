import { defineConfig } from '@playwright/test'

if (!process.env.LEGACY_BASE_URL || !process.env.LEGACY_FIXTURE_MUSIC || !process.env.LEGACY_FIXTURE_PASSWORD) {
  throw new Error('Use scripts/test-legacy-duplicates.sh with an isolated fixture server')
}

export default defineConfig({
  testDir: './legacy-tests',
  workers: 1,
  timeout: 60_000,
  use: {
    baseURL: process.env.LEGACY_BASE_URL,
    launchOptions: process.env.PLAYWRIGHT_CHROME_PATH
      ? { executablePath: process.env.PLAYWRIGHT_CHROME_PATH }
      : {},
  },
})
