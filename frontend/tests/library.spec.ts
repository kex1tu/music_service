import { expect, test } from '@playwright/test'
import { expectControlsFit, expectActionReachable } from './fixtures/layout'

const folder = 'Artist %25/Album %2f'
const track1 = `${folder}/01.mp3`
const track2 = `${folder}/02.mp3`
const tracks = [
  { path: track1, title: 'Second', artist: 'Artist', album: 'Album', track_number: 1 },
  { path: track2, title: 'First', artist: 'Artist', album: 'Album', track_number: 2 },
]

test.beforeEach(async ({ page }) => {
  await page.route('**/api/auth/me', (route) => route.fulfill({ json: { authenticated: false, login: '' } }))
  await page.route('**/files/directories?*', (route) => route.fulfill({ json: { items: [{ name: 'Album %2f', path: folder }], total: 1, limit: 50, offset: 0 } }))
  await page.route(/\/files(?:\?|$)/, (route) => {
    const path = new URL(route.request().url()).searchParams.get('path') ?? ''
    route.fulfill({ json: {
      current_path: path, parent_path: path ? '' : null,
      breadcrumbs: path ? [{ name: 'Корень', path: '' }, { name: folder, path: folder }] : [{ name: 'Корень', path: '' }],
      items: path ? tracks.map((track) => ({ name: track.path.split('/').pop(), path: track.path, type: 'file', is_dir: false, size: 3200000, mod_time: '', has_cover: false, lyrics_status: 'none', title: track.title, artist: track.artist })) : [],
      total_directories: 0, total_files: path ? 2 : 0,
    } })
  })
  await page.route(/\/tags(?:\?|$)/, (route) => route.fulfill({ json: { album: {}, tracks, source_dir: folder, cover_path: null, has_cover: false } }))
  await page.route(/\/lyrics(?:\?|$)/, (route) => route.fulfill({ json: { track_path: track1, lyrics: null, content: null, kind: 'none', synced: false } }))
})

test('finds literal percent folder, edits selected tags, and keeps failed draft', async ({ page }) => {
  let saved: unknown = null
  await page.route('**/tags/batch-edit', async (route) => {
    saved = route.request().postDataJSON()
    await route.fulfill({ status: 207, json: { success: false, track_results: [{ path: track1, status: 'failed', error: 'write failed' }] } })
  })
  await page.goto('/app/library')
  await page.getByRole('textbox', { name: 'Папки по исполнителю или альбому' }).fill('Album')
  await page.getByRole('button', { name: 'Найти папки' }).click()
  await page.getByRole('button', { name: folder }).click()
  expect(new URL(page.url()).searchParams.get('path')).toBe(folder)
  await expect(page.getByRole('grid', { name: 'Теги дорожек' })).toHaveAttribute('aria-rowcount', '2')
  await page.getByRole('checkbox', { name: 'Выбрать 01.mp3' }).click()
  await expect(page.getByRole('checkbox', { name: 'Выбрать 01.mp3' })).toBeChecked()
  await page.getByRole('button', { name: 'Редактировать Название 01.mp3' }).click()
  await page.getByRole('textbox', { name: 'Правка Название 01.mp3' }).fill('Edited')
  await page.keyboard.press('Enter')
  await page.getByRole('button', { name: 'Сохранить выбранные' }).click()
  await expect.poll(() => saved).not.toBeNull()
  expect(saved).toMatchObject({ tracks: [{ path: track1, title: 'Edited' }] })
  await expect(page.getByRole('status')).toContainText('write failed')
  await expect(page.getByRole('button', { name: 'Предпросмотр изменений' })).toBeEnabled()
  page.once('dialog', (dialog) => dialog.dismiss())
  await page.getByRole('button', { name: 'Вверх' }).click()
  expect(new URL(page.url()).searchParams.get('path')).toBe(folder)
})

test('leaving the library for another section protects unsaved tags', async ({ page }) => {
  await page.goto(`/app/library?path=${encodeURIComponent(folder)}`)
  await page.getByRole('button', { name: 'Редактировать Название 01.mp3' }).click()
  await page.getByRole('textbox', { name: 'Правка Название 01.mp3' }).fill('Unsaved')
  page.once('dialog', (dialog) => dialog.dismiss())
  await page.getByRole('navigation', { name: 'Основная навигация' }).getByRole('link', { name: 'Аудит' }).click()
  expect(new URL(page.url()).pathname).toBe('/app/library')
  await expect(page.getByRole('button', { name: 'Редактировать Название 01.mp3' })).toContainText('Unsaved')
})

test('external lyrics stay a separate draft and use a literal path', async ({ page }) => {
  let lyricsRequest: unknown = null
  await page.route(/\/lyrics(?:\?|$)/, (route) => {
    if (route.request().method() === 'POST') {
      lyricsRequest = route.request().postDataJSON()
      return route.fulfill({ json: { success: true } })
    }
    return route.fulfill({ json: { track_path: track1, lyrics: null, content: null, kind: 'none', synced: false } })
  })
  await page.goto(`/app/library?path=${encodeURIComponent(folder)}`)
  await page.getByRole('tab', { name: 'Текст' }).click()
  await page.getByRole('textbox', { name: 'Текст' }).fill('[00:01.00]Строка')
  page.once('dialog', (dialog) => dialog.dismiss())
  await page.getByRole('button', { name: 'Вверх' }).click()
  expect(new URL(page.url()).searchParams.get('path')).toBe(folder)
  await page.getByRole('combobox', { name: 'Формат' }).selectOption('lrc')
  await page.getByRole('button', { name: 'Сохранить текст' }).click()
  await expect.poll(() => lyricsRequest).not.toBeNull()
  expect(lyricsRequest).toMatchObject({ track_path: track1, content: '[00:01.00]Строка', kind: 'lrc' })
})

test('library and tag grid have no horizontal overflow on target widths', async ({ page }, testInfo) => {
  test.setTimeout(90_000)
  await page.goto(`/app/library?path=${encodeURIComponent(folder)}`)
  await expect(page.getByRole('grid', { name: 'Теги дорожек' })).toHaveAttribute('aria-rowcount', '2')
  for (const width of [320, 360, 390, 412, 430, 480, 630, 768, 1024, 1440, 1920]) {
    await page.setViewportSize({ width, height: 900 })
    const overflow = await page.evaluate(() => ({
      page: document.documentElement.scrollWidth - document.documentElement.clientWidth,
      library: document.querySelector<HTMLElement>('.library-page')!.scrollWidth - document.querySelector<HTMLElement>('.library-page')!.clientWidth,
      grid: document.querySelector<HTMLElement>('.tag-grid-scroll')!.scrollWidth - document.querySelector<HTMLElement>('.tag-grid-scroll')!.clientWidth,
    }))
    expect(overflow, `width ${width}`).toEqual({ page: 0, library: 0, grid: 0 })
    await expectControlsFit(page.locator('.library-page'), 'library ' + width)
    await expectActionReachable(page.getByRole('button', { name: 'Редактировать Название 01.mp3' }))
    if (width === 390 || width === 1440) await page.screenshot({ path: testInfo.outputPath(`library-${width}.png`), fullPage: true })
  }
})

test('large folder keeps the mounted track rows bounded', async ({ page }) => {
  const many = Array.from({ length: 2000 }, (_, index) => ({ path: `Large/${String(index + 1).padStart(4, '0')}.mp3`, title: `Song ${index + 1}`, artist: 'Artist', album: 'Large', track_number: index + 1 }))
  await page.route(/\/files(?:\?|$)/, (route) => route.fulfill({ json: {
    current_path: 'Large', parent_path: '', breadcrumbs: [{ name: 'Корень', path: '' }, { name: 'Large', path: 'Large' }],
    items: many.map((track) => ({ name: track.path.split('/').pop(), path: track.path, type: 'file', is_dir: false, size: 3200000, mod_time: '', has_cover: false, lyrics_status: 'none', title: track.title, artist: track.artist })),
    total_directories: 0, total_files: many.length,
  } }))
  await page.route(/\/tags(?:\?|$)/, (route) => route.fulfill({ json: { album: {}, tracks: many, source_dir: 'Large', cover_path: null, has_cover: false } }))
  await page.goto('/app/library?path=Large')
  const grid = page.getByRole('grid', { name: 'Теги дорожек' })
  await expect(grid).toHaveAttribute('aria-rowcount', '2000')
  expect(await page.getByTestId('tag-row').count()).toBeLessThan(80)
  await grid.evaluate((element) => { element.scrollTop = element.scrollHeight })
  expect(await page.getByTestId('tag-row').count()).toBeLessThan(80)
})

test('renames only after server preview and explicit confirmation', async ({ page }) => {
  const requests: { dry_run: boolean; items: { current_path: string; new_name: string }[] }[] = []
  await page.route('**/files/rename-pattern', (route) => {
    const body = route.request().postDataJSON()
    requests.push(body)
    return route.fulfill({ json: [{ current_path: track1, new_path: `${folder}/01. Second.mp3`, status: 'ok' }] })
  })
  await page.goto(`/app/library?path=${encodeURIComponent(folder)}`)
  await page.getByRole('checkbox', { name: 'Выбрать 01.mp3' }).check()
  await page.getByRole('button', { name: 'Проверить переименование' }).click()
  await expect(page.getByText('01.mp3 → 01. Second.mp3')).toBeVisible()
  expect(requests).toEqual([{ dry_run: true, items: [{ current_path: track1, new_name: '01. Second.mp3' }] }])
  page.once('dialog', (dialog) => dialog.accept())
  await page.getByRole('button', { name: 'Подтвердить переименование' }).click()
  await expect.poll(() => requests.length).toBe(2)
  expect(requests[1]).toMatchObject({ dry_run: false, items: [{ current_path: track1 }] })
})

test('a late lyrics search result cannot enter another track draft', async ({ page }) => {
  let releaseSearch!: () => void
  const searchGate = new Promise<void>((resolve) => { releaseSearch = resolve })
  await page.route('**/lyrics/search?*', async (route) => {
    await searchGate
    await route.fulfill({ json: { content: 'Lyrics for first track', synced: false } })
  })
  await page.goto(`/app/library?path=${encodeURIComponent(folder)}`)
  await page.getByRole('tab', { name: 'Текст' }).click()
  await page.getByRole('button', { name: 'Найти текст' }).click()
  await page.getByRole('button', { name: 'Редактировать Название 02.mp3' }).click()
  await expect(page.getByRole('textbox', { name: 'Текст' })).toHaveValue('')
  releaseSearch()
  await expect(page.getByRole('textbox', { name: 'Текст' })).toHaveValue('')
  await expect(page.getByRole('button', { name: 'Сохранить текст' })).toBeDisabled()
})

test('saving a cover refetches the displayed artwork', async ({ page }) => {
  let coverReads = 0
  const png = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVQIHWP4z8DwHwAFgAI/ScL/nwAAAABJRU5ErkJggg==', 'base64')
  await page.route('**/tags/cover?*', (route) => { coverReads++; return route.fulfill({ contentType: 'image/png', body: png }) })
  await page.route('**/tags/covers/search?*', (route) => route.fulfill({ json: [{ source: 'deezer', title: 'Album', artist: 'Artist', cover_url: 'https://example.test/cover.jpg', width: 1000, height: 1000 }] }))
  await page.route('**/tags/batch-edit', (route) => route.fulfill({ json: { success: true, track_results: [{ path: track1, status: 'saved' }], cover_status: 'saved' } }))
  await page.goto(`/app/library?path=${encodeURIComponent(folder)}`)
  await page.getByRole('checkbox', { name: 'Выбрать 01.mp3' }).check()
  await page.getByRole('tab', { name: 'Обложка' }).click()
  await expect.poll(() => coverReads).toBeGreaterThan(0)
  await page.getByRole('textbox', { name: 'Поиск в каталогах' }).fill('Album')
  await page.getByRole('button', { name: 'Найти обложки' }).click()
  await page.getByRole('button', { name: 'Выбрать', exact: true }).click()
  await page.getByRole('button', { name: 'Сохранить выбранные' }).click()
  await expect.poll(() => coverReads).toBeGreaterThan(1)
})

test('filtering keeps the active track identity explicit', async ({ page }) => {
  await page.goto(`/app/library?path=${encodeURIComponent(folder)}`)
  await page.getByRole('textbox', { name: 'Поиск в этой папке' }).fill('First')
  await expect(page.getByRole('grid', { name: 'Теги дорожек' })).toHaveAttribute('aria-rowcount', '1')
  await expect(page.getByRole('status')).toContainText('Активная дорожка скрыта фильтром')
  await expect(page.getByRole('status')).toContainText('01.mp3')
})
