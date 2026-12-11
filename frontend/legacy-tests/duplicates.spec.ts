import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { expect, test } from '@playwright/test'

const music = process.env.LEGACY_FIXTURE_MUSIC!
const password = process.env.LEGACY_FIXTURE_PASSWORD!

type DuplicateResult = { success: boolean; deleted_count: number; review_groups?: number; errors?: string[] }

test('legacy UI preserves different recordings and safely merges identical copies', async ({ page }) => {
  await page.setViewportSize({ width: 360, height: 812 })
  const login = await page.request.post('/api/auth/login', { data: { login: 'admin', password } })
  expect(login.ok()).toBe(true)
  await expect.poll(async () => {
    const response = await page.request.get('/files/audit/duplicates')
    if (!response.ok()) return 0
    const data = await response.json() as { groups?: unknown[] }
    return data.groups?.length || 0
  }, { timeout: 30_000 }).toBe(2)

  let unsafeDeletes = 0
  page.on('request', request => {
    if (new URL(request.url()).pathname === '/files' && request.method() === 'DELETE') unsafeDeletes++
  })
  await page.goto('/legacy/')
  const nav = page.getByRole('navigation', { name: 'Мобильная навигация' })
  await nav.getByRole('button', { name: 'Аудит', exact: true }).click()
  await page.getByRole('button', { name: /^Дубликаты песен/ }).click()

  // Use real Alpine confirmation and server responses, not mocked API.
  const differentGroup = page.locator('div.space-y-3').filter({ has: page.getByRole('heading', { name: /Different fixture/ }) })
    .filter({ has: page.getByRole('button', { name: 'Удалить копию two.mp3' }) })
  const differentButton = differentGroup.getByRole('button', { name: 'Удалить копию two.mp3' })
  await expect(differentButton).toHaveCount(1)
  await differentButton.click()
  const dialog = page.getByRole('dialog', { name: 'Подтверждение удаления' })
  await expect(dialog.getByText('Different/one.mp3', { exact: true })).toBeVisible()
  const rejection = page.waitForResponse(response => new URL(response.url()).pathname === '/api/audit/duplicates/resolve' && response.request().method() === 'POST')
  await expect(dialog.getByRole('button', { name: 'Удалить', exact: true })).toBeEnabled()
  await dialog.getByRole('button', { name: 'Удалить', exact: true }).click()
  const denied = await rejection
  expect(denied.ok()).toBe(true)
  const rejected = await denied.json() as DuplicateResult
  expect(rejected.deleted_count).toBe(0)
  expect(rejected.review_groups).toBe(1)
  await expect(page.getByText(/ручной проверки/)).toBeVisible()
  expect(existsSync(join(music, 'Different/two.mp3'))).toBe(true)
  expect(readFileSync(join(music, 'Different/two.lrc'), 'utf8')).toBe('[00:00.00]different recording lyrics\n')
  await expect(dialog).toBeHidden()

  await page.setViewportSize({ width: 1920, height: 1080 })
  const equalGroup = page.locator('div.space-y-3').filter({ has: page.getByRole('heading', { name: /Equal fixture/ }) })
    .filter({ has: page.getByRole('button', { name: 'Удалить копию two.mp3' }) })
  const equalButton = equalGroup.getByRole('button', { name: 'Удалить копию two.mp3' })
  await expect(equalButton).toHaveCount(1)
  await equalButton.click()
  await expect(dialog.getByText('Equal/one.mp3', { exact: true })).toBeVisible()
  const success = page.waitForResponse(response => new URL(response.url()).pathname === '/api/audit/duplicates/resolve' && response.request().method() === 'POST')
  await expect(dialog.getByRole('button', { name: 'Удалить', exact: true })).toBeEnabled()
  await dialog.getByRole('button', { name: 'Удалить', exact: true }).click()
  const accepted = await success
  expect(accepted.ok()).toBe(true)
  const merged = await accepted.json() as DuplicateResult
  expect(merged.success).toBe(true)
  expect(merged.deleted_count).toBe(1)
  expect(existsSync(join(music, 'Equal/one.mp3'))).toBe(true)
  expect(existsSync(join(music, 'Equal/two.mp3'))).toBe(false)
  expect(existsSync(join(music, 'Equal/two.lrc'))).toBe(false)
  expect(readFileSync(join(music, 'Equal/one.lrc'), 'utf8')).toBe('[00:00.00]unique fixture lyrics\n')
  expect(unsafeDeletes).toBe(0)
  await expect(page.getByRole('heading', { name: /Equal fixture/ })).toHaveCount(0)
})
