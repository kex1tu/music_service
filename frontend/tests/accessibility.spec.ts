import { expect, test } from '@playwright/test'
import { mockEmptyApp } from './fixtures/emptyApp'
import { expectDialogFocusTrap, expectNoAutomatedViolations } from './fixtures/accessibility'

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
  await expectDialogFocusTrap(page, dialog)
  await page.keyboard.press('Escape')
  await expect(dialog).toHaveCount(0)
  await expect(trigger).toBeFocused()
})
