import { expect, test } from '@playwright/test'

test.beforeEach(async ({ page }) => {
  await page.route('**/api/auth/me', (route) => route.fulfill({ json: { authenticated: false, login: '' } }))
})

test('virtual grid keeps selection and supports editing, keyboard and clipboard', async ({ page }) => {
  await page.goto('/app/grid-lab')
  await page.getByRole('combobox', { name: 'Строки' }).selectOption('10000')
  const grid = page.getByRole('grid', { name: 'Тестовые треки' })
  await expect(grid).toHaveAttribute('aria-rowcount', '10000')
  expect(await page.getByTestId('grid-row').count()).toBeLessThan(100)

  await page.getByRole('checkbox', { name: 'Выбрать Трек 00001' }).check()
  await page.getByRole('checkbox', { name: 'Выбрать Трек 00002' }).check()
  await expect(page.getByTestId('grid-selection')).toContainText('смешанный')
  await page.getByRole('button', { name: 'Применить к выбранным' }).click()
  await expect(page.getByTestId('grid-selection')).toContainText('Ambient')

  await page.getByRole('button', { name: 'Трек 00001' }).click()
  await page.getByRole('textbox', { name: 'Правка title track-1' }).fill('Название после правки')
  await page.keyboard.press('Enter')
  await expect(page.getByRole('button', { name: 'Название после правки' })).toBeVisible()

  const row = page.getByTestId('grid-row').first()
  await row.focus()
  await page.keyboard.press('ArrowDown')
  await expect(page.locator(':focus')).toHaveAttribute('data-id', 'track-2')
  await page.keyboard.press('Enter')
  await expect(page.getByRole('textbox', { name: 'Правка title track-2' })).toBeVisible()
  await page.keyboard.press('Escape')

  await page.context().grantPermissions(['clipboard-read', 'clipboard-write'])
  await row.focus()
  await page.keyboard.press('ControlOrMeta+C')
  expect(await page.evaluate(() => navigator.clipboard.readText())).toContain('Название после правки')
  await page.evaluate(() => navigator.clipboard.writeText('Вставленный трек\tНовый исполнитель\tJazz'))
  await row.focus()
  await page.keyboard.press('ControlOrMeta+V')
  await expect(page.getByRole('button', { name: 'Вставленный трек' })).toHaveCount(2)

  await page.getByRole('button', { name: 'Название' }).click()
  await page.getByRole('button', { name: 'Название' }).click()
  await expect(page.getByTestId('grid-selection')).toContainText('Выбрано: 2')
  await grid.evaluate((element) => { element.scrollTop = element.scrollHeight })
  expect(await page.getByTestId('grid-row').count()).toBeLessThan(100)
})

test('grid has no horizontal overflow on required widths', async ({ page }) => {
  await page.goto('/app/grid-lab')
  await page.getByRole('combobox', { name: 'Строки' }).selectOption('10000')
  for (const width of [320, 360, 390, 412, 430, 480, 630, 768, 1024, 1440, 1920]) {
    await page.setViewportSize({ width, height: 900 })
    const overflow = await page.evaluate(() => {
      const grid = document.querySelector<HTMLElement>('[role="grid"]')!
      return {
        document: document.documentElement.scrollWidth - document.documentElement.clientWidth,
        grid: grid.scrollWidth - grid.clientWidth,
      }
    })
    expect(overflow, `width ${width}`).toEqual({ document: 0, grid: 0 })
  }
})

test('active cell copies and pastes without changing other rows', async ({ page }) => {
  await page.context().grantPermissions(['clipboard-read', 'clipboard-write'])
  await page.goto('/app/grid-lab')
  await page.getByRole('button', { name: 'Исполнитель 0' }).click()
  await expect(page.locator('[role="gridcell"][aria-selected="true"]')).toHaveCount(1)
  await page.keyboard.press('Escape')
  await page.getByTestId('grid-row').first().focus()
  await page.keyboard.press('ControlOrMeta+C')
  expect(await page.evaluate(() => navigator.clipboard.readText())).toBe('Исполнитель 0')
  await page.evaluate(() => navigator.clipboard.writeText('Сольный артист'))
  await page.keyboard.press('ControlOrMeta+V')
  await expect(page.getByRole('button', { name: 'Сольный артист' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Исполнитель 1', exact: true })).toBeVisible()
})
