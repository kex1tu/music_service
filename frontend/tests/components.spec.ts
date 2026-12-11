import { expect, test } from '@playwright/test'

test('base components support keyboard and focus', async ({ page }) => {
  await page.route('**/api/auth/me', (route) => route.fulfill({ json: { authenticated: false, login: '' } }))
  await page.goto('/app/components')
  await expect(page.getByRole('button', { name: 'Основное действие' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Недоступно' })).toBeDisabled()
  await expect(page.getByRole('textbox', { name: 'Название' })).toBeVisible()

  const dialogTrigger = page.getByRole('button', { name: 'Открыть диалог' })
  await dialogTrigger.focus()
  await page.keyboard.press('Enter')
  await expect(page.getByRole('dialog', { name: 'Пример диалога' })).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(page.getByRole('dialog')).toHaveCount(0)
  await expect(dialogTrigger).toBeFocused()

  const menuTrigger = page.getByRole('button', { name: 'Открыть меню' })
  await menuTrigger.focus()
  await page.keyboard.press('Enter')
  await expect(page.getByRole('menuitem', { name: 'Первое действие' })).toBeVisible()
  await page.keyboard.press('Escape')
  // Radix restores focus asynchronously when the menu closes. Wait for
  // that lifecycle to finish before moving focus to the tabs.
  await expect(page.getByRole('menu')).toHaveCount(0)
  await expect(menuTrigger).toBeFocused()

  const firstTab = page.getByRole('tab', { name: 'Первая' })
  const secondTab = page.getByRole('tab', { name: 'Вторая' })
  await firstTab.focus()
  await expect(firstTab).toBeFocused()
  await expect(firstTab).toHaveAttribute('aria-selected', 'true')
  await page.keyboard.press('ArrowRight')
  await expect(secondTab).toBeFocused()
  await expect(secondTab).toHaveAttribute('aria-selected', 'true')
  await expect(page.getByRole('tabpanel', { name: 'Вторая' })).toBeVisible()
})

const responsiveWidths = [320, 360, 390, 412, 430, 480, 630, 768, 1024, 1440, 1920]

for (const width of responsiveWidths) {
  test(`dialog and menu remain visible and operable at ${width} CSS px`, async ({ page }) => {
    await page.setViewportSize({ width, height: 650 })
    await page.route('**/api/auth/me', (route) => route.fulfill({ json: { authenticated: false, login: '' } }))
    await page.goto('/app/components')
    await page.getByRole('button', { name: 'Открыть диалог' }).click()
    const dialog = page.getByRole('dialog', { name: 'Пример диалога' })
    await expect(dialog).toBeVisible()
    expect(await dialog.evaluate((element) => { const rect = element.getBoundingClientRect(); return rect.left >= 0 && rect.right <= innerWidth && element.scrollWidth <= element.clientWidth })).toBe(true)
    await expect(dialog.getByRole('button', { name: 'Закрыть' })).toBeInViewport()
    expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBeLessThanOrEqual(0)
    await page.getByRole('button', { name: 'Закрыть' }).click()
    await page.getByRole('button', { name: 'Открыть меню' }).click()
    const menuItem = page.getByRole('menuitem', { name: 'Первое действие' })
    await expect(menuItem).toBeVisible()
    expect(await menuItem.evaluate((element) => { const rect = element.getBoundingClientRect(); return rect.left >= 0 && rect.right <= innerWidth })).toBe(true)
    await menuItem.click()
    await expect(page.getByRole('menu')).toHaveCount(0)
    expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBeLessThanOrEqual(0)
  })
}
