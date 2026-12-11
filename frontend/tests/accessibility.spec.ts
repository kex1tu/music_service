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

test('radar primary action keeps contrast when progress enables it with normal motion', async ({ page }) => {
  await page.emulateMedia({ reducedMotion: 'no-preference' })
  let releaseProgress!: () => void
  const gate = new Promise<void>((resolve) => { releaseProgress = resolve })
  await page.route('**/api/radar/progress', async (route) => {
    await gate
    await route.fulfill({ json: {
      is_running: false, current_index: 0, total_artists: 0, current_artist: '',
      started_at: '', new_releases_found: 0, last_error: '',
    } })
  })

  try {
    await page.goto('/app/radar')
    const scan = page.getByRole('button', { name: 'Сканировать всех' })
    await expect(scan).toBeDisabled()
    // A disabled primary must keep its disabled palette even under the pointer.
    await scan.hover()
    await expect(scan).toHaveCSS('background-color', 'rgb(36, 36, 36)')
    await expect(scan).toHaveCSS('color', 'rgb(133, 133, 133)')
    await page.mouse.move(0, 0)
    await expectNoAutomatedViolations(page)

    releaseProgress()
    await expect(scan).toBeEnabled()
    // Do not wait for a background animation to settle. This invariant also
    // catches the old bug if axe happens to sample only the final frame.
    const transitionProperties = await scan.evaluate((element) =>
      getComputedStyle(element).transitionProperty.split(',').map((property) => property.trim()),
    )
    expect(transitionProperties).not.toContain('all')
    expect(transitionProperties).not.toContain('background')
    expect(transitionProperties).not.toContain('background-color')
    expect(transitionProperties).toContain('transform')
    expect(await scan.evaluate((element) => {
      const style = getComputedStyle(element)
      return [style.color, style.backgroundColor]
    })).toEqual(['rgb(16, 16, 16)', 'rgb(224, 224, 224)'])
    await expectNoAutomatedViolations(page)
    await scan.hover()
    await expect(scan).toHaveCSS('background-color', 'rgb(242, 242, 242)')
    await expectNoAutomatedViolations(page)
  } finally {
    releaseProgress()
  }
})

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
