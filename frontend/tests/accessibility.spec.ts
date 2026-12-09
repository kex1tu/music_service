import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page } from '@playwright/test'
import { mockEmptyApp } from './fixtures/emptyApp'

const wcagTags = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa']

async function expectNoAutomatedViolations(page: Page) {
  const result = await new AxeBuilder({ page }).withTags(wcagTags).analyze()
  expect(result.violations, JSON.stringify(result.violations, null, 2)).toEqual([])
}

test.beforeEach(async ({ page }) => mockEmptyApp(page))

for (const section of ['account', 'downloads', 'soundcloud', 'library', 'audit', 'radar']) {
  test(`${section} initial page has no automated WCAG 2.2 AA violations`, async ({ page }) => {
    await page.goto(`/app/${section}`)
    await expect(page.locator('#main-content')).toBeVisible()
    await expectNoAutomatedViolations(page)
  })
}

test('open dialog keeps focus inside and restores it on close', async ({ page }) => {
  await page.goto('/app/components')
  const trigger = page.getByRole('button', { name: 'Открыть диалог' })
  await trigger.click()
  const dialog = page.getByRole('dialog', { name: 'Пример диалога' })
  await expect(dialog).toBeVisible()
  await expectNoAutomatedViolations(page)
  for (let index = 0; index < 6; index++) {
    await page.keyboard.press('Tab')
    expect(await dialog.evaluate((element) => element.contains(document.activeElement))).toBe(true)
  }
  await page.keyboard.press('Escape')
  await expect(dialog).toHaveCount(0)
  await expect(trigger).toBeFocused()
})
