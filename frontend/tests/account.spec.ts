import { expect, test, type Page } from '@playwright/test'

const user = {
  id: 'user-123',
  email: 'listener@example.test',
  role: 'user' as const,
}

const unauthenticated = {
  authenticated: false,
  email: '',
  login: '',
}

const authenticated = {
  authenticated: true,
  email: user.email,
  login: user.email,
  role: user.role,
  user,
}

async function mockDownloads(page: Page) {
  await page.route('**/downloads', (route) =>
    route.request().resourceType() === 'document'
      ? route.continue()
      : route.fulfill({ json: [] }),
  )
  await page.route('**/downloads/queue/summary', (route) =>
    route.fulfill({
      json: {
        active_jobs: 0,
        queued_jobs: 0,
        completed_jobs: 0,
        failed_jobs: 0,
        is_paused: false,
      },
    }),
  )
}

test('registers with the current email contract and restores the session after reload', async ({ page }) => {
  let session = unauthenticated
  let submitted: unknown = null

  await page.route('**/api/auth/me', (route) => route.fulfill({ json: session }))
  await page.route('**/api/auth/register', (route) => {
    submitted = route.request().postDataJSON()
    session = authenticated
    return route.fulfill({
      json: {
        success: true,
        message: 'Аккаунт создан',
        user,
      },
    })
  })
  await mockDownloads(page)

  await page.goto('/account')
  await page.getByRole('button', { name: 'Создать аккаунт' }).click()
  await page.getByLabel('Email').fill('bad@@example.test')
  await page.getByLabel('Пароль').fill('🎵'.repeat(8))
  await page.getByRole('button', { name: 'Зарегистрироваться' }).click()
  await expect(page.getByLabel('Email')).toHaveAccessibleDescription('Введите корректный email')
  expect(submitted).toBeNull()
  await page.getByLabel('Email').fill('  ' + user.email + '  ')
  await page.getByLabel('Пароль').fill('я'.repeat(7))
  await page.getByRole('button', { name: 'Зарегистрироваться' }).click()
  await expect(page.getByText('Пароль должен содержать не менее 8 символов')).toBeVisible()
  await page.getByLabel('Пароль').fill('я'.repeat(73))
  await page.getByRole('button', { name: 'Зарегистрироваться' }).click()
  await expect(page.getByText('Пароль должен содержать не более 72 символов')).toBeVisible()
  await page.getByLabel('Пароль').fill('я'.repeat(72))
  await page.getByRole('button', { name: 'Зарегистрироваться' }).click()

  await expect.poll(() => submitted).toEqual({
    email: user.email,
    password: 'я'.repeat(72),
  })
  await expect(page).toHaveURL(/\/downloads$/)
  await expect(page.getByRole('link', { name: 'Аккаунт: ' + user.email })).toBeVisible()
  await page.reload()
  await expect(page.getByRole('link', { name: 'Аккаунт: ' + user.email })).toBeVisible()
})

test('logs in with email, keeps the session after navigation, and logs out', async ({ page }) => {
  let session = unauthenticated

  await page.route('**/api/auth/me', (route) => route.fulfill({ json: session }))
  await page.route('**/api/auth/login', (route) => {
    expect(route.request().postDataJSON()).toEqual({
      email: user.email,
      password: 'correct-password',
    })
    session = authenticated
    return route.fulfill({
      json: {
        success: true,
        message: 'Авторизация успешна',
        user,
      },
    })
  })
  await page.route('**/api/auth/logout', (route) => {
    session = unauthenticated
    return route.fulfill({ json: { success: true } })
  })
  await mockDownloads(page)

  await page.goto('/account?next=%2Fdownloads')
  await page.getByLabel('Email').fill(user.email)
  await page.getByLabel('Пароль').fill('correct-password')
  await page.getByRole('button', { name: 'Войти' }).click()

  await expect(page).toHaveURL(/\/downloads$/)
  const accountLink = page.getByRole('link', { name: 'Аккаунт: ' + user.email })
  await expect(accountLink).toBeVisible()
  await accountLink.click()
  await expect(page.getByRole('heading', { name: 'Вы вошли как ' + user.email })).toBeVisible()
  await page.getByRole('button', { name: 'Выйти' }).click()
  await expect(page.getByRole('status')).toContainText('Сессия завершена')
  await expect(page.getByRole('link', { name: 'Войти' })).toBeVisible()
})

test('shows invalid email credentials in the current account form', async ({ page }) => {
  await page.route('**/api/auth/me', (route) => route.fulfill({ json: unauthenticated }))
  await page.route('**/api/auth/login', (route) =>
    route.fulfill({
      status: 401,
      json: { error: 'invalid credentials' },
    }),
  )

  await page.goto('/account')
  await page.getByLabel('Email').fill(user.email)
  await page.getByLabel('Пароль').fill('wrong-password')
  await page.getByRole('button', { name: 'Войти' }).click()

  await expect(page.getByRole('alert')).toContainText('Неверный email или пароль')
  await expect(page).toHaveURL(/\/account$/)
})

test('opens the existing account form from downloads with the previous anonymous response', async ({ page }) => {
  await page.route('**/api/auth/me', (route) => route.fulfill({ json: {
    authenticated: false,
    email: '',
    login: '',
    role: '',
  } }))
  await mockDownloads(page)

  await page.goto('/downloads')
  await page.getByRole('link', { name: 'Войти' }).click()
  await expect(page).toHaveURL(/\/account$/)
  await expect(page.getByLabel('Email')).toBeVisible()
  await expect(page.getByLabel('Пароль')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Создать аккаунт' })).toBeVisible()
})
