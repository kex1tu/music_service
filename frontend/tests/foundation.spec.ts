import { expect, test } from '@playwright/test'

test.beforeEach(async ({ page }) => {
  await page.route('**/api/auth/me', (route) => route.fulfill({ json: { authenticated: false, login: '' } }))
})

test('opens the shell and reloads a section route', async ({ page }) => {
  await page.goto('/')
  await expect(page).toHaveURL('/downloads')
  await expect(page.getByRole('heading', { name: 'Загрузки' })).toBeVisible()
  await page.getByRole('navigation', { name: 'Основная навигация' }).getByRole('link', { name: 'Медиатека' }).click()
  await expect(page).toHaveURL('/library')
  await page.reload()
  await expect(page.getByRole('heading', { name: 'Медиатека' })).toBeVisible()
  await expect(page.getByRole('navigation', { name: 'Основная навигация' }).getByRole('link', { name: 'Медиатека' })).toHaveAttribute('aria-current', 'page')
  await page.goBack()
  await expect(page).toHaveURL('/downloads')
})

test('shows confirmed account state and opens account page', async ({ page }) => {
  await page.goto('/downloads')
  await page.getByRole('link', { name: 'Войти' }).click()
  await expect(page).toHaveURL('/account')
  await expect(page.getByRole('button', { name: 'Войти' })).toBeVisible()
  await page.route('**/api/auth/me', (route) => route.fulfill({ json: { authenticated: true, email: 'admin@example.test', login: 'admin@example.test', role: 'admin', user: { id: 'admin-test', email: 'admin@example.test', role: 'admin' } } }))
  await page.reload()
  await expect(page.getByRole('link', { name: 'Аккаунт: admin' })).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Вы вошли как admin' })).toBeVisible()
})

test('does not present a failed session check as signed out', async ({ page }) => {
  await page.unroute('**/api/auth/me')
  await page.route('**/api/auth/me', (route) => route.fulfill({ status: 503, body: 'unavailable' }))
  await page.goto('/downloads')
  await expect(page.getByRole('status', { name: 'Статус аккаунта недоступен' })).toBeVisible()
  await expect(page.getByRole('link', { name: 'Войти' })).toHaveCount(0)
})

test('does not treat an invalid session payload as signed out', async ({ page }) => {
  await page.unroute('**/api/auth/me')
  await page.route('**/api/auth/me', (route) => route.fulfill({ json: null }))
  await page.goto('/downloads')
  await expect(page.getByRole('status', { name: 'Статус аккаунта недоступен' })).toBeVisible()
})
