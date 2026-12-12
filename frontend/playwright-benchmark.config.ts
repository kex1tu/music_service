import { defineConfig } from '@playwright/test'
import base from './playwright.config'

export default defineConfig(base, {
  use: {
    screenshot: 'only-on-failure',
    trace: 'retain-on-failure',
  },
})
