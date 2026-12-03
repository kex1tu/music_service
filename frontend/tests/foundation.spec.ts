import { expect, test } from '@playwright/test'

test('opens the foundation and reloads a nested route', async ({ page }) => {
  await page.goto('/app/')
  await expect(page.getByRole('heading', { name: 'Music Manager' })).toBeVisible()
  await page.getByRole('link', { name: 'Проверить вложенный маршрут' }).click()
  await expect(page).toHaveURL('/app/example')
  await page.reload()
  await expect(page.getByRole('heading', { name: 'Вложенный маршрут' })).toBeVisible()
})
