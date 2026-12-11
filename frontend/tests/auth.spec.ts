import { expect, test } from '@playwright/test'
import { expectNoAutomatedViolations } from './fixtures/accessibility'

test('logs in from /app/account, sets strict httpOnly cookie, and returns to original route', async ({ page, context }) => {
  let authenticated = false

  await page.route('**/api/auth/me', (route) =>
    route.fulfill({ json: { authenticated, login: authenticated ? 'admin' : '' } }),
  )
  await page.route('**/login', async (route) => {
    const body = route.request().postDataJSON() as { login?: string; password?: string }
    if (body.login === 'admin' && body.password === 'secret123') {
      authenticated = true
      await route.fulfill({
        status: 200,
        headers: {
          'Content-Type': 'application/json',
          'Set-Cookie': 'session_token=signed-token; Path=/; HttpOnly; SameSite=Strict',
        },
        body: JSON.stringify({ success: true, message: 'Авторизация успешна' }),
      })
      return
    }
    await route.fulfill({
      status: 401,
      headers: { 'Content-Type': 'text/plain; charset=utf-8' },
      body: '{"error":"invalid credentials"}',
    })
  })

  await page.goto('/app/library')
  await page.getByRole('link', { name: 'Войти' }).click()
  await expect(page).toHaveURL('/app/account')

  await page.getByLabel('Логин').fill('admin')
  await page.getByLabel('Пароль').fill('secret123')
  await page.getByRole('button', { name: 'Войти' }).click()

  await expect(page).toHaveURL('/app/library')
  await expect(page.getByRole('link', { name: 'Аккаунт: admin' })).toBeVisible()

  const cookies = await context.cookies('http://127.0.0.1:4174')
  const sessionCookie = cookies.find((cookie) => cookie.name === 'session_token')
  expect(sessionCookie).toBeDefined()
  expect(sessionCookie?.httpOnly).toBe(true)
  expect(sessionCookie?.sameSite).toBe('Strict')
})

test('shows 401 invalid credentials in login form without redirecting', async ({ page }) => {
  await page.route('**/api/auth/me', (route) =>
    route.fulfill({ json: { authenticated: false, login: '' } }),
  )
  await page.route('**/login', (route) =>
    route.fulfill({
      status: 401,
      headers: { 'Content-Type': 'text/plain; charset=utf-8' },
      body: '{"error":"invalid credentials"}',
    }),
  )

  await page.goto('/app/account')
  await page.getByLabel('Логин').fill('admin')
  await page.getByLabel('Пароль').fill('wrong-password')
  await page.getByRole('button', { name: 'Войти' }).click()

  await expect(page).toHaveURL('/app/account')
  await expect(page.getByRole('alert')).toContainText('Неверный логин или пароль')
  await expectNoAutomatedViolations(page)
})

test('logs out, keeps /api/auth/me at 200 authenticated:false, and redirects protected 401 back to route', async ({ page }) => {
  let authenticated = true

  await page.route('**/api/auth/me', (route) =>
    route.fulfill({ json: { authenticated, login: authenticated ? 'admin' : '' } }),
  )
  await page.route('**/logout', (route) => {
    authenticated = false
    return route.fulfill({
      status: 200,
      headers: {
        'Content-Type': 'application/json',
        'Set-Cookie': 'session_token=; Path=/; Max-Age=0; HttpOnly; SameSite=Strict',
      },
      body: JSON.stringify({ success: true }),
    })
  })
  await page.route('**/login', (route) => {
    authenticated = true
    return route.fulfill({
      status: 200,
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ success: true, message: 'Авторизация успешна' }),
    })
  })
  await page.route('**/files', (route) => {
    if (!authenticated) {
      return route.fulfill({
        status: 401,
        headers: { 'Content-Type': 'text/plain; charset=utf-8' },
        body: '{"error":"unauthorized"}',
      })
    }
    return route.fulfill({ json: { items: [] } })
  })

  await page.goto('/app/account')
  await expect(page.getByRole('heading', { name: 'Вы вошли как admin' })).toBeVisible()
  await page.getByRole('button', { name: 'Выйти' }).click()

  await expect(page.getByRole('link', { name: 'Войти' })).toBeVisible()
  await expect(page.getByRole('status')).toContainText('Сессия завершена.')

  await page.getByRole('navigation', { name: 'Основная навигация' }).getByRole('link', { name: 'Радар' }).click()
  await expect(page).toHaveURL('/app/radar')

  await page.evaluate(async () => {
    const client = await import('/app/src/shared/api/client.ts')
    await client.getJson('/files')
  })

  await expect(page).toHaveURL('/app/account')
  await expect(page.getByRole('status')).toContainText('Требуется авторизация')

  await page.getByLabel('Логин').fill('admin')
  await page.getByLabel('Пароль').fill('secret123')
  await page.getByRole('button', { name: 'Войти' }).click()

  await expect(page).toHaveURL('/app/radar')
  await expect(page.getByRole('link', { name: 'Аккаунт: admin' })).toBeVisible()
})

test('does not trigger login redirect on 5xx, network, or decode errors and shows retry on /app/account', async ({ page }) => {
  await page.route('**/api/auth/me', (route) =>
    route.fulfill({ status: 503, headers: { 'Content-Type': 'text/plain' }, body: 'unavailable' }),
  )
  await page.route('**/downloads', (route) =>
    route.fulfill({ status: 500, headers: { 'Content-Type': 'application/json' }, body: '{"error":"boom"}' }),
  )
  await page.route('**/files', (route) => route.abort('failed'))
  await page.route('**/api/health', (route) =>
    route.fulfill({ status: 200, headers: { 'Content-Type': 'text/plain' }, body: 'not-json' }),
  )

  await page.goto('/app/audit')
  await expect(page.getByRole('status', { name: 'Статус аккаунта недоступен' })).toBeVisible()

  await page.evaluate(async () => {
    const client = await import('/app/src/shared/api/client.ts')
    await client.getJson('/downloads')
    await client.getJson('/files')
    await client.getJson('/api/health')
  })
  await expect(page).toHaveURL('/app/audit')

  await page.goto('/app/account')
  await expect(page.getByRole('heading', { name: 'Не удалось проверить статус сессии' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Повторить' })).toBeVisible()
  await expectNoAutomatedViolations(page)
})

for (const width of [320, 390, 1920]) {
  test(`account login page fits viewport ${width} CSS px without horizontal overflow`, async ({ page }) => {
    await page.setViewportSize({ width, height: 844 })
    await page.route('**/api/auth/me', (route) =>
      route.fulfill({ json: { authenticated: false, login: '' } }),
    )
    await page.goto('/app/account')
    await expect(page.getByRole('button', { name: 'Войти' })).toBeVisible()
    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
    )
    expect(overflow).toBeLessThanOrEqual(0)
  })
}
