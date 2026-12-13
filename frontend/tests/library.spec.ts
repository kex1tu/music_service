import { expect, test } from '@playwright/test'
import { expectControlsFit, expectActionReachable } from './fixtures/layout'
import { expectNoAutomatedViolations } from './fixtures/accessibility'
import { settleConfirmation } from './fixtures/confirm'

const folder = 'Artist %25/Album %2f'
const track1 = `${folder}/01.mp3`
const track2 = `${folder}/02.mp3`
const tracks = [
  { path: track1, title: 'Second', artist: 'Artist', album: 'Album', track_number: 1 },
  { path: track2, title: 'First', artist: 'Artist', album: 'Album', track_number: 2 },
]

test.beforeEach(async ({ page }) => {
  await page.route('**/api/auth/me', (route) => route.fulfill({ json: { authenticated: true, email: 'admin@example.test', login: 'admin@example.test', role: 'admin', user: { id: 'admin-test', email: 'admin@example.test', role: 'admin' } } }))
  await page.route('**/files/directories?*', (route) => route.fulfill({ json: { items: [{ name: 'Album %2f', path: folder, track_count: 2 }], total: 1, limit: 50, offset: 0 } }))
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

test('requires a selected track for inline edit and saves its path', async ({ page }) => {
  let persisted = tracks.map((track) => ({ ...track }))
  await page.route(/\/tags(?:\?|$)/, (route) => route.fulfill({ json: { album: {}, tracks: persisted, source_dir: folder, has_cover: false } }))
  await page.route('**/tags/batch-edit', (route) => {
    const body = route.request().postDataJSON() as { tracks: typeof tracks }
    persisted = persisted.map((track) => body.tracks.find((item) => item.path === track.path) ?? track)
    return route.fulfill({ json: { success: true, track_results: body.tracks.map((track) => ({ path: track.path, status: 'saved' })) } })
  })
  await page.goto(`/library?path=${encodeURIComponent(folder)}`)
  const first = page.getByRole('button', { name: 'Редактировать Название 01.mp3' })
  await expect(first).toBeDisabled()
  await expect(page.locator('.tag-inspector')).toContainText('Весь релиз · 2 дорожек')
  await expect(page.locator('.tag-inspector input').first()).toBeEnabled()
  await page.getByRole('checkbox', { name: 'Выбрать 01.mp3' }).check()
  await first.click()
  await page.getByRole('textbox', { name: 'Правка Название 01.mp3' }).fill('Chosen title')
  await page.keyboard.press('Enter')
  await expect(first).toHaveText('Chosen title')
  await page.getByRole('button', { name: 'Сохранить выбранные' }).click()
  await expect(page.getByRole('status')).toContainText('Сохранено дорожек: 1')
  await page.reload()
  await expect(first).toHaveText('Chosen title')
  await expect(first).toBeDisabled()
  await expect(page.getByRole('button', { name: 'Редактировать Название 02.mp3' })).toBeDisabled()
})

test('mobile selection opens the same inspector and restores focus', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 })
  await page.goto(`/library?path=${encodeURIComponent(folder)}`)
  const selected = page.getByRole('checkbox', { name: 'Выбрать 01.mp3' })
  await selected.check()
  const inspector = page.getByRole('complementary', { name: 'Инспектор тегов' })
  await expect(inspector).toBeVisible()
  await expect(inspector).toHaveClass(/is-open/)
  await inspector.getByRole('textbox', { name: 'Название' }).fill('Mobile draft')
  await inspector.getByRole('button', { name: 'Закрыть редактор тегов' }).click()
  await expect(inspector).toBeHidden()
  await expect(selected).toBeFocused()
  await expect(page.getByRole('button', { name: 'Предпросмотр изменений' })).toBeHidden()
  await selected.uncheck()
  await expect(page.getByRole('button', { name: 'Редактировать Название 01.mp3' })).toBeDisabled()
})

test('no selection shows common release tags and editing stages every track', async ({ page }) => {
  await page.goto(`/library?path=${encodeURIComponent(folder)}`)
  const inspector = page.locator('.tag-inspector')
  await expect(inspector.getByRole('textbox', { name: 'Исполнитель', exact: true })).toHaveValue('Artist')
  await expect(inspector.getByRole('textbox', { name: 'Название' })).toHaveValue('')
  await expect(inspector.getByRole('textbox', { name: 'Название' })).toHaveAttribute('placeholder', 'Смешанные значения')
  await inspector.getByRole('textbox', { name: 'Исполнитель', exact: true }).fill('New artist')
  await expect(page.getByRole('checkbox', { name: 'Выбрать 01.mp3' })).toBeChecked()
  await expect(page.getByRole('checkbox', { name: 'Выбрать 02.mp3' })).toBeChecked()
  await expect(page.locator('.tag-diff')).toContainText('New artist')
})

test('finds literal percent folder, edits selected tags, and keeps failed draft', async ({ page }) => {
  let saved: unknown = null
  await page.route('**/tags/batch-edit', async (route) => {
    saved = route.request().postDataJSON()
    await route.fulfill({ status: 207, json: { success: false, track_results: [{ path: track1, status: 'failed', error: 'write failed' }] } })
  })
  await page.goto('/library')
  await page.getByRole('textbox', { name: 'Папки по исполнителю или альбому' }).fill('Album')
  await page.getByRole('button', { name: 'Найти папки' }).click()
  await page.getByRole('button', { name: folder, exact: true }).click()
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
  await page.getByRole('navigation', { name: 'Основная навигация' }).getByRole('link', { name: 'Медиатека' }).click()
  await settleConfirmation(page, false)
  expect(new URL(page.url()).searchParams.get('path')).toBe(folder)
})

test('leaving the library for another section protects unsaved tags', async ({ page }) => {
  await page.goto(`/library?path=${encodeURIComponent(folder)}`)
  await page.getByRole('checkbox', { name: 'Выбрать 01.mp3' }).check()
  await page.getByRole('button', { name: 'Редактировать Название 01.mp3' }).click()
  await page.getByRole('textbox', { name: 'Правка Название 01.mp3' }).fill('Unsaved')
  await page.getByRole('navigation', { name: 'Основная навигация' }).getByRole('link', { name: 'Аудит' }).click()
  await settleConfirmation(page, false)
  expect(new URL(page.url()).pathname).toBe('/library')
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
  await page.goto(`/library?path=${encodeURIComponent(folder)}`)
  await page.getByRole('checkbox', { name: 'Выбрать 01.mp3' }).check()
  await page.getByRole('tab', { name: 'Текст' }).click()
  await page.getByRole('textbox', { name: 'Текст' }).fill('[00:01.00]Строка')
  await page.getByRole('navigation', { name: 'Основная навигация' }).getByRole('link', { name: 'Медиатека' }).click()
  await settleConfirmation(page, false)
  expect(new URL(page.url()).searchParams.get('path')).toBe(folder)
  await page.getByRole('combobox', { name: 'Формат' }).selectOption('lrc')
  await page.getByRole('button', { name: 'Сохранить текст' }).click()
  await expect.poll(() => lyricsRequest).not.toBeNull()
  expect(lyricsRequest).toMatchObject({ track_path: track1, content: '[00:01.00]Строка', kind: 'lrc' })
})

test('library and tag grid have no horizontal overflow on target widths', async ({ page }, testInfo) => {
  test.setTimeout(90_000)
  await page.goto(`/library?path=${encodeURIComponent(folder)}`)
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
    await expectActionReachable(page.getByRole('checkbox', { name: 'Выбрать 01.mp3' }))
    if (width === 1440) {
      const table = await page.locator('.tag-table-pane').boundingBox()
      const inspector = await page.getByRole('complementary', { name: 'Инспектор тегов' }).boundingBox()
      expect(table && inspector && inspector.x + inspector.width <= table.x).toBe(true)
    }
    if (width === 390 || width === 1440) await page.screenshot({ path: testInfo.outputPath(`library-${width}.png`), fullPage: true })
  }
})

test('track metrics use separate columns or a labeled compact line according to table width', async ({ page }) => {
  const withMetrics = [
    { ...tracks[0], bitrate: 246, duration: 138, lyrics_status: 'lrc' },
    { ...tracks[1], bitrate: 252, duration: 182, lyrics_status: 'txt' },
  ]
  await page.route(/\/tags(?:\?|$)/, (route) => route.fulfill({ json: { album: {}, tracks: withMetrics, source_dir: folder, has_cover: false } }))
  await page.setViewportSize({ width: 1920, height: 900 })
  await page.goto(`/library?path=${encodeURIComponent(folder)}`)
  const grid = page.getByRole('grid', { name: 'Теги дорожек' })
  const first = grid.locator('[data-testid="tag-row"]').filter({ has: page.getByRole('checkbox', { name: 'Выбрать 01.mp3' }) })
  const second = grid.locator('[data-testid="tag-row"]').filter({ has: page.getByRole('checkbox', { name: 'Выбрать 02.mp3' }) })
  const header = page.locator('.tag-grid-header')
  const compact = first.locator('.tag-compact-metrics')
  await expect(header.getByRole('button', { name: 'Кбит/с', exact: true })).toBeVisible()
  await expect(header.getByRole('button', { name: 'Время', exact: true })).toBeVisible()
  await expect(header.getByRole('button', { name: 'Текст', exact: true })).toBeVisible()
  await expect(first.getByText('246', { exact: true })).toBeVisible()
  await expect(first.getByText('2:18', { exact: true })).toBeVisible()
  await expect(first.getByText('LRC', { exact: true })).toBeVisible()
  await expect(compact).toBeHidden()

  // The tablet layout stacks the inspector below the table, so the
  // table may be wider than on a larger viewport with a side inspector.
  await page.setViewportSize({ width: 1024, height: 900 })
  await expect(header.getByRole('button', { name: 'Кбит/с', exact: true })).toBeVisible()
  await expect(compact).toBeHidden()

  for (const width of [1280, 900, 390, 320]) {
    await page.setViewportSize({ width, height: 900 })
    await expect(header).toBeHidden()
    await expect(compact).toBeVisible()
    await expect(compact).toHaveText('246 кбит/с · 2:18 · LRC')
    await expect(second.locator('.tag-compact-metrics')).toHaveText('252 кбит/с · 3:02 · TXT')
    await expect(first.getByText('246', { exact: true })).toBeHidden()
    await expect(first.getByText('2:18', { exact: true })).toBeHidden()
    await expect(first.getByText('LRC', { exact: true })).toBeHidden()
    expect(await compact.evaluate((element) => element.scrollWidth - element.clientWidth)).toBeLessThanOrEqual(1)
  }

  await page.setViewportSize({ width: 1280, height: 900 })
  const navigation = page.getByRole('navigation', { name: 'Основная навигация' })
  await navigation.getByRole('button', { name: 'Свернуть меню' }).click()
  await expect(header.getByRole('button', { name: 'Кбит/с', exact: true })).toBeVisible()
  await expect(compact).toBeHidden()
  await navigation.getByRole('button', { name: 'Развернуть меню' }).click()
  await expect(compact).toBeVisible()
})

test('large folder keeps the mounted track rows bounded', async ({ page }) => {
  const many = Array.from({ length: 2000 }, (_, index) => ({ path: `Large/${String(index + 1).padStart(4, '0')}.mp3`, title: `Song ${index + 1}`, artist: 'Artist', album: 'Large', track_number: index + 1 }))
  await page.route(/\/files(?:\?|$)/, (route) => route.fulfill({ json: {
    current_path: 'Large', parent_path: '', breadcrumbs: [{ name: 'Корень', path: '' }, { name: 'Large', path: 'Large' }],
    items: many.map((track) => ({ name: track.path.split('/').pop(), path: track.path, type: 'file', is_dir: false, size: 3200000, mod_time: '', has_cover: false, lyrics_status: 'none', title: track.title, artist: track.artist })),
    total_directories: 0, total_files: many.length,
  } }))
  await page.route(/\/tags(?:\?|$)/, (route) => route.fulfill({ json: { album: {}, tracks: many, source_dir: 'Large', cover_path: null, has_cover: false } }))
  await page.goto('/library?path=Large')
  const grid = page.getByRole('grid', { name: 'Теги дорожек' })
  await expect(grid).toHaveAttribute('aria-rowcount', '2000')
  expect(await page.getByTestId('tag-row').count()).toBeLessThan(80)
  await grid.evaluate((element) => { element.scrollTop = element.scrollHeight })
  expect(await page.getByTestId('tag-row').count()).toBeLessThan(80)
})

test('editor omits bulk and tag-to-filename panels', async ({ page }) => {
  await page.goto(`/library?path=${encodeURIComponent(folder)}`)
  await expect(page.getByText('Массовые действия')).toHaveCount(0)
  await expect(page.getByText('Теги → имя файла')).toHaveCount(0)
  await page.getByRole('button', { name: 'Базы · сверить релиз' }).click()
  await expect(page.getByRole('button', { name: 'Распознать аудио' })).toHaveCount(0)
})

test('redownload sends a track or the full release to manual source selection', async ({ page }) => {
  const requests: { path: string; type: string; choose_source: boolean }[] = []
  await page.route('**/files/redownload', (route) => {
    requests.push(route.request().postDataJSON())
    return route.fulfill({ json: { success: true, job_id: `job-${requests.length}`, type: requests.at(-1)?.type, deleted: false, message: 'Выберите источник' } })
  })
  await page.goto(`/library?path=${encodeURIComponent(folder)}`)
  await page.getByRole('button', { name: 'Перескачать' }).click()
  await expect.poll(() => new URL(page.url()).searchParams.get('job')).toBe('job-1')
  expect(requests[0]).toEqual({ path: folder, type: 'album', choose_source: true })
  await page.goto(`/library?path=${encodeURIComponent(folder)}`)
  await page.getByRole('checkbox', { name: 'Выбрать 01.mp3' }).check()
  await page.getByRole('button', { name: 'Перескачать' }).click()
  await expect.poll(() => new URL(page.url()).searchParams.get('job')).toBe('job-2')
  expect(requests[1]).toEqual({ path: track1, type: 'track', choose_source: true })
  await page.goto(`/library?path=${encodeURIComponent(folder)}`)
  await page.getByRole('button', { name: 'Выбрать все' }).click()
  await page.getByRole('button', { name: 'Перескачать' }).click()
  await expect.poll(() => new URL(page.url()).searchParams.get('job')).toBe('job-3')
  expect(requests[2]).toEqual({ path: folder, type: 'album', choose_source: true })
})

test('counts only MP3 and hides lyrics for multiple selected tracks', async ({ page }) => {
  await page.route(/\/files(?:\?|$)/, (route) => route.fulfill({ json: {
    current_path: folder, parent_path: '', breadcrumbs: [{ name: 'Корень', path: '' }, { name: folder, path: folder }],
    items: [...tracks.map((track) => ({ name: track.path.split('/').pop(), path: track.path, type: 'file', is_dir: false, has_cover: false, lyrics_status: 'none' })), { name: 'cover.jpg', path: `${folder}/cover.jpg`, type: 'file', is_dir: false, has_cover: false, lyrics_status: 'none' }, { name: '01.lrc', path: `${folder}/01.lrc`, type: 'file', is_dir: false, has_cover: false, lyrics_status: 'none' }],
    total_directories: 0, total_files: 4,
  } }))
  await page.goto(`/library?path=${encodeURIComponent(folder)}`)
  await expect(page.locator('.library-toolbar-release')).toContainText('2 трека')
  await expect(page.locator('.library-toolbar')).not.toContainText('0 папок')
  await page.getByRole('checkbox', { name: 'Выбрать 01.mp3' }).check()
  await expect(page.getByRole('tab', { name: 'Текст' })).toBeVisible()
  await page.getByRole('checkbox', { name: 'Выбрать 02.mp3' }).check()
  await expect(page.getByRole('tab', { name: 'Текст' })).toHaveCount(0)
})

test('a late lyrics search result cannot enter another track draft', async ({ page }) => {
  let releaseSearch!: () => void
  const searchGate = new Promise<void>((resolve) => { releaseSearch = resolve })
  await page.route('**/lyrics/search?*', async (route) => {
    await searchGate
    await route.fulfill({ json: { content: 'Lyrics for first track', synced: false } })
  })
  await page.goto(`/library?path=${encodeURIComponent(folder)}`)
  await page.getByRole('checkbox', { name: 'Выбрать 01.mp3' }).check()
  await page.getByRole('tab', { name: 'Текст' }).click()
  await page.getByRole('button', { name: 'Найти текст' }).click()
  await page.getByRole('checkbox', { name: 'Выбрать 02.mp3' }).check()
  await expect(page.getByRole('tab', { name: 'Текст' })).toHaveCount(0)
  await page.getByRole('checkbox', { name: 'Выбрать 01.mp3' }).uncheck()
  await page.getByRole('tab', { name: 'Текст' }).click()
  await page.getByRole('button', { name: 'Редактировать Название 02.mp3' }).click()
  await expect(page.getByRole('textbox', { name: 'Текст' })).toHaveValue('')
  releaseSearch()
  await expect(page.getByRole('textbox', { name: 'Текст' })).toHaveValue('')
  await expect(page.getByRole('button', { name: 'Сохранить текст' })).toBeDisabled()
})

test('saving a cover refetches the displayed artwork', async ({ page }, testInfo) => {
  let coverReads = 0
  const png = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVQIHWP4z8DwHwAFgAI/ScL/nwAAAABJRU5ErkJggg==', 'base64')
  await page.route('**/tags/cover?*', (route) => { coverReads++; return route.fulfill({ contentType: 'image/png', body: png }) })
  await page.route('**/tags/covers/search?*', (route) => route.fulfill({ json: [{ source: 'deezer', title: 'Album', artist: 'Artist', cover_url: 'https://example.test/cover.jpg', width: 1000, height: 1000 }] }))
  await page.route('**/tags/batch-edit', (route) => route.fulfill({ json: { success: true, track_results: [{ path: track1, status: 'saved' }], cover_status: 'saved' } }))
  await page.goto(`/library?path=${encodeURIComponent(folder)}`)
  await page.getByRole('checkbox', { name: 'Выбрать 01.mp3' }).check()
  await page.getByRole('tab', { name: 'Обложка' }).click()
  await expect.poll(() => coverReads).toBeGreaterThan(0)
  await page.getByRole('button', { name: 'Найти обложки' }).click()
  await expect(page.getByRole('dialog', { name: 'Выбор обложки' })).toBeVisible()
  for (const width of [390, 1440]) { await page.setViewportSize({ width, height: 900 }); await page.screenshot({ path: testInfo.outputPath(`cover-${width}.png`) }) }
  await page.getByRole('button', { name: 'Выбрать', exact: true }).click()
  await page.getByRole('button', { name: 'Сохранить выбранные' }).click()
  await expect.poll(() => coverReads).toBeGreaterThan(1)
})

test('opened release shows its summary in the toolbar without folder search', async ({ page }, testInfo) => {
  await page.goto(`/library?path=${encodeURIComponent(folder)}`)
  await expect(page.getByRole('textbox', { name: 'Поиск в этой папке' })).toHaveCount(0)
  await expect(page.locator('.library-toolbar-release')).toContainText('Album')
  await expect(page.locator('.library-toolbar-release')).toContainText('Artist · 2 трека')
  await expect(page.getByRole('grid', { name: 'Теги дорожек' })).toHaveAttribute('aria-rowcount', '2')
  for (const width of [390, 1440]) { await page.setViewportSize({ width, height: 900 }); await page.screenshot({ path: testInfo.outputPath(`release-${width}.png`) }) }
})

test('late tag save acknowledges only the submitted draft and reload reads saved tags', async ({ page }) => {
  let persisted = tracks.map((track) => ({ ...track }))
  const titles: string[] = []
  let releaseFirst!: () => void
  const gate = new Promise<void>((resolve) => { releaseFirst = resolve })
  await page.route(/\/tags(?:\?|$)/, (route) => route.fulfill({ json: {
    album: {}, tracks: persisted, source_dir: folder, cover_path: null, has_cover: false,
  } }))
  await page.route('**/tags/batch-edit', async (route) => {
    const body = route.request().postDataJSON() as { tracks: typeof tracks }
    titles.push(body.tracks[0].title)
    if (titles.length === 1) await gate
    persisted = persisted.map((track) => body.tracks.find((item) => item.path === track.path) ?? track)
    await route.fulfill({ json: { success: true, track_results: body.tracks.map((track) => ({ path: track.path, status: 'saved' })) } })
  })
  await page.goto(`/library?path=${encodeURIComponent(folder)}`)
  await page.getByRole('checkbox', { name: 'Выбрать 01.mp3' }).check()
  const cell = page.getByRole('button', { name: 'Редактировать Название 01.mp3' })
  const save = page.getByRole('button', { name: 'Сохранить выбранные' })
  async function edit(title: string) {
    await cell.click()
    await page.getByRole('textbox', { name: 'Правка Название 01.mp3' }).fill(title)
    await page.keyboard.press('Enter')
  }
  await edit('Submitted')
  await save.click()
  try {
    await expect.poll(() => titles).toEqual(['Submitted'])
    await edit('Newer draft')
    await expect(cell).toContainText('Newer draft')
    await expect(page.getByRole('button', { name: 'Сохраняем…' })).toBeDisabled()
  } finally { releaseFirst() }
  await expect(page.getByRole('status')).toContainText('Сохранено дорожек: 1')
  await expect(cell).toContainText('Newer draft')
  await expect(save).toBeEnabled()
  expect(titles).toEqual(['Submitted'])
  await save.click()
  await expect.poll(() => titles).toEqual(['Submitted', 'Newer draft'])
  await expect(save).toBeDisabled()
  await expect(cell).toContainText('Newer draft')
  await page.reload()
  await expect(cell).toContainText('Newer draft')
  expect(new URL(page.url()).searchParams.get('path')).toBe(folder)
  expect(titles).toEqual(['Submitted', 'Newer draft'])
})

test('late lyrics save and search cannot overwrite a newer draft', async ({ page }) => {
  let persisted = ''
  const writes: string[] = []
  let releaseFirst!: () => void
  const saveGate = new Promise<void>((resolve) => { releaseFirst = resolve })
  let releaseSearch!: () => void
  const searchGate = new Promise<void>((resolve) => { releaseSearch = resolve })
  let searchStarted = false
  await page.route(/\/lyrics(?:\?|$)/, async (route) => {
    if (route.request().method() === 'POST') {
      const body = route.request().postDataJSON() as { content: string; track_path: string; kind: string }
      expect(body.track_path).toBe(track1)
      writes.push(body.content)
      if (writes.length === 1) await saveGate
      persisted = body.content
      return route.fulfill({ json: { success: true } })
    }
    return route.fulfill({ json: { track_path: track1, content: persisted, lyrics: persisted, kind: persisted ? 'lrc' : 'none', synced: Boolean(persisted) } })
  })
  await page.route('**/lyrics/search?*', async (route) => {
    searchStarted = true
    await searchGate
    return route.fulfill({ json: { content: 'Old search result', synced: true } })
  })
  await page.goto(`/library?path=${encodeURIComponent(folder)}`)
  await page.getByRole('checkbox', { name: 'Выбрать 01.mp3' }).check()
  await page.getByRole('tab', { name: 'Текст' }).click()
  const text = page.getByRole('textbox', { name: 'Текст' })
  const save = page.getByRole('button', { name: 'Сохранить текст' })
  const search = page.getByRole('button', { name: 'Найти текст' })
  await page.getByRole('combobox', { name: 'Формат' }).selectOption('lrc')
  await text.fill('Submitted lyrics')
  await save.click()
  try {
    await expect.poll(() => writes).toEqual(['Submitted lyrics'])
    await text.fill('New lyrics draft')
    await expect(save).toBeDisabled()
  } finally { releaseFirst() }
  await expect(page.getByRole('status')).toContainText('Текст сохранён')
  await expect(text).toHaveValue('New lyrics draft')
  await expect(save).toBeEnabled()
  await search.click()
  try {
    await expect.poll(() => searchStarted).toBe(true)
    await text.fill('Latest typed lyrics')
  } finally { releaseSearch() }
  await expect(search).toBeEnabled()
  await expect(text).toHaveValue('Latest typed lyrics')
  await page.getByRole('tab', { name: 'Правка' }).click()
  await page.getByRole('tab', { name: 'Текст' }).click()
  await expect(text).toHaveValue('Latest typed lyrics')
  await save.click()
  await expect.poll(() => writes).toEqual(['Submitted lyrics', 'Latest typed lyrics'])
  await expect(save).toBeDisabled()
  await expect(text).toHaveValue('Latest typed lyrics')
})

for (const failure of [404, 409, 500, 'network'] as const) {
  test(`library tag draft survives ${failure} and explicit retry writes once`, async ({ page }) => {
    let calls = 0
    const requests: unknown[] = []
    const message = failure === 'network' ? 'Сервер недоступен' : `fixture ${failure}`
    let persisted = tracks.map((track) => ({ ...track }))
    await page.route(/\/tags(?:\?|$)/, (route) => route.fulfill({ json: {
      album: {}, tracks: persisted, source_dir: folder, cover_path: null, has_cover: false,
    } }))
    await page.route('**/tags/batch-edit', async (route) => {
      const body = route.request().postDataJSON() as { tracks: typeof tracks }
      requests.push(body)
      calls++
      if (calls === 1) {
        if (failure === 'network') return route.abort('failed')
        return route.fulfill({ status: failure, json: { error: message } })
      }
      persisted = persisted.map((track) => body.tracks.find((item) => item.path === track.path) ?? track)
      return route.fulfill({ json: { success: true, track_results: body.tracks.map((track) => ({ path: track.path, status: 'saved' })) } })
    })
    await page.goto(`/library?path=${encodeURIComponent(folder)}`)
    const selected = page.getByRole('checkbox', { name: 'Выбрать 01.mp3' })
    const cell = page.getByRole('button', { name: 'Редактировать Название 01.mp3' })
    const save = page.getByRole('button', { name: 'Сохранить выбранные' })
    await selected.check()
    await cell.click()
    await page.getByRole('textbox', { name: 'Правка Название 01.mp3' }).fill('Retained draft')
    await page.keyboard.press('Enter')
    await save.click()
    await expect(page.getByRole('status')).toContainText('Сохранено: 0. Ошибки: ' + message)
    await expect(save).toBeEnabled()
    await expect(cell).toContainText('Retained draft')
    await page.getByRole('tab', { name: 'Текст' }).click()
    await page.getByRole('tab', { name: 'Правка' }).click()
    await expect(cell).toContainText('Retained draft')
    await expect(selected).toBeChecked()
    expect(calls).toBe(1)
    await save.click()
    await expect(page.getByRole('status')).toContainText('Сохранено дорожек: 1')
    expect(calls).toBe(2)
    expect(requests[0]).toEqual(requests[1])
    await expect(save).toBeDisabled()
  })
}

test('populated editor tabs support keyboard reflow, error recovery and preserve lyrics draft', async ({ page }) => {
  test.setTimeout(90_000)
  let attempts = 0
  await page.route(/\/lyrics(?:\?|$)/, (route) => {
    if (route.request().method() === 'POST') {
      attempts++
      return route.fulfill({ status: 500, json: { error: 'lyrics fixture failure' } })
    }
    return route.fulfill({ json: { track_path: track1, content: '', lyrics: '', kind: 'none', synced: false } })
  })
  await page.route('**/tags/cover?*', (route) => route.fulfill({ status: 404, json: { error: 'cover missing' } }))
  await page.setViewportSize({ width: 390, height: 420 })
  await page.goto(`/library?path=${encodeURIComponent(folder)}`)
  await page.getByRole('checkbox', { name: 'Выбрать 01.mp3' }).check()
  const tags = page.getByRole('tab', { name: 'Правка' })
  const cover = page.getByRole('tab', { name: 'Обложка' })
  const lyrics = page.getByRole('tab', { name: 'Текст' })
  await tags.click()
  await expect(page.getByRole('grid', { name: 'Теги дорожек' })).toHaveAttribute('aria-rowcount', '2')
  await page.keyboard.press('ArrowRight')
  await expect(cover).toBeFocused()
  await expect(cover).toHaveAttribute('aria-selected', 'true')
  await expect(page.getByRole('tabpanel', { name: 'Обложка' })).toBeVisible()
  await page.keyboard.press('ArrowRight')
  await expect(lyrics).toBeFocused()
  await expect(lyrics).toHaveAttribute('tabindex', '0')
  await expect(tags).toHaveAttribute('tabindex', '-1')
  const panel = page.getByRole('tabpanel', { name: 'Текст' })
  const content = panel.getByRole('textbox', { name: 'Текст' })
  const save = panel.getByRole('button', { name: 'Сохранить текст' })
  await content.fill('Длинный черновик текста песни для проверки переполнения и сохранения')
  await save.click()
  await expect(page.getByRole('status')).toContainText('lyrics fixture failure')
  await expect(save).toBeEnabled()
  for (const width of [320, 360, 390, 412, 430, 480, 630, 768, 1024, 1440, 1920]) {
    await page.setViewportSize({ width, height: width === 630 ? 320 : 420 })
    await expectControlsFit(panel, 'populated lyrics panel ' + width)
    await expectActionReachable(save)
    await expect(content).toHaveValue('Длинный черновик текста песни для проверки переполнения и сохранения')
  }
  await page.setViewportSize({ width: 390, height: 420 })
  await expectNoAutomatedViolations(page)
  await lyrics.click()
  await page.keyboard.press('End')
  await expect(lyrics).toBeFocused()
  await expect(lyrics).toHaveAttribute('aria-selected', 'true')
  await page.keyboard.press('Home')
  await expect(tags).toBeFocused()
  await expect(tags).toHaveAttribute('aria-selected', 'true')
  await page.keyboard.press('ArrowRight')
  await page.keyboard.press('ArrowRight')
  await expect(lyrics).toBeFocused()
  await expect(content).toHaveValue('Длинный черновик текста песни для проверки переполнения и сохранения')
  expect(attempts).toBe(1)
})

test('directory search pages preserve literal empty folder navigation and browser history', async ({ page }) => {
  const emptyFolder = 'Artist %25/Empty %2f'
  const firstFolder = 'Artist %25/First'
  const queries: Array<{ query: string | null; offset: number; limit: number; sort: string | null }> = []
  let rootRequests = 0
  await page.route('**/files/directories?*', (route) => {
    const params = new URL(route.request().url()).searchParams
    const query = params.get('query')
    const offset = Number(params.get('offset') ?? '0')
    const limit = Number(params.get('limit'))
    queries.push({ query, offset, limit, sort: params.get('sort') })
    const items = query === 'Empty'
      ? [{ name: 'Empty %2f', path: emptyFolder, track_count: 0 }]
      : offset === 0
        ? [{ name: 'First', path: firstFolder, track_count: 12 }]
        : [{ name: 'Empty %2f', path: emptyFolder, track_count: 0 }]
    return route.fulfill({ json: { items, total: query === 'Empty' ? 1 : 51, limit, offset } })
  })
  await page.route(/\/files(?:\?|$)/, (route) => {
    const path = new URL(route.request().url()).searchParams.get('path') ?? ''
    if (!path) rootRequests++
    return route.fulfill({ json: {
      current_path: path, parent_path: path ? '' : null,
      breadcrumbs: path ? [{ name: 'Корень', path: '' }, { name: path, path }] : [{ name: 'Корень', path: '' }],
      items: path ? [] : [{ name: 'Unrelated', path: 'Unrelated', type: 'directory', is_dir: true, track_count: 3 }],
      total_directories: path ? 0 : 1, total_files: 0,
    } })
  })
  await page.goto('/library')
  const search = page.getByRole('textbox', { name: 'Папки по исполнителю или альбому' })
  const submit = page.getByRole('button', { name: 'Найти папки' })
  const list = page.getByRole('list', { name: 'Вложенные папки' })
  const first = list.getByRole('button', { name: firstFolder, exact: true })
  const empty = list.getByRole('button', { name: emptyFolder, exact: true })
  await expect(list.getByRole('button', { name: 'Unrelated', exact: true })).toBeVisible()
  await search.fill('Artist %25')
  await submit.click()
  await expect(first).toBeVisible()
  expect(new URL(page.url()).searchParams.get('q')).toBe('Artist %25')
  await expect(list).toHaveCount(1)
  await expect(list).toContainText('12 треков')
  await expect(page.getByText('Unrelated', { exact: true })).toHaveCount(0)
  await expect(page.locator('.library-directory-results')).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Назад', exact: true })).toBeDisabled()
  await page.getByRole('button', { name: 'Далее', exact: true }).click()
  await expect(empty).toBeVisible()
  await expect(page.getByRole('button', { name: 'Далее', exact: true })).toBeDisabled()
  expect(new URL(page.url()).searchParams.get('page')).toBe('2')
  expect(queries).toContainEqual({ query: 'Artist %25', offset: 50, limit: 50, sort: 'name' })
  const requestsBeforeReload = rootRequests
  await page.reload()
  await expect(empty).toBeVisible()
  await expect(search).toHaveValue('Artist %25')
  expect(rootRequests).toBe(requestsBeforeReload)
  await empty.click()
  const crumbs = page.getByRole('navigation', { name: 'Путь в медиатеке' })
  await expect(crumbs.getByRole('button', { name: emptyFolder, exact: true })).toBeVisible()
  expect(new URL(page.url()).searchParams.get('path')).toBe(emptyFolder)
  await expect(page.getByText('В этой папке пока нет файлов.')).toBeVisible()
  await expect(page.getByRole('grid', { name: 'Теги дорожек' })).toHaveCount(0)
  await page.goBack()
  await expect(empty).toBeVisible()
  expect(new URL(page.url()).searchParams.get('page')).toBe('2')
  await page.goForward()
  await expect(crumbs.getByRole('button', { name: emptyFolder, exact: true })).toBeVisible()
  await page.goBack()
  await expect(empty).toBeVisible()

  await page.getByRole('combobox', { name: 'Сортировка' }).selectOption('size')
  await expect(first).toBeVisible()
  expect(new URL(page.url()).searchParams.get('sort')).toBe('size')
  expect(new URL(page.url()).searchParams.has('page')).toBe(false)
  expect(queries).toContainEqual({ query: 'Artist %25', offset: 0, limit: 50, sort: 'size' })

  await search.fill('Empty')
  await submit.click()
  await expect(page.getByText('Найдено: 1', { exact: true })).toBeVisible()
  expect(queries).toContainEqual({ query: 'Empty', offset: 0, limit: 50, sort: 'size' })
  await expect(empty).toBeVisible()
  await page.getByRole('button', { name: 'Очистить поиск' }).click()
  await expect(page).toHaveURL(/\/library$/)
  await expect(search).toHaveValue('')
  await expect(list.getByRole('button', { name: 'Unrelated', exact: true })).toBeVisible()
})

test('search shares the normal folder actions and updates results after confirmed deletion', async ({ page }) => {
  const target = 'Кино/45'
  let removed = false
  let deletes = 0
  await page.route('**/files/directories?*', (route) => route.fulfill({ json: {
    items: removed ? [] : [{ name: '45', path: target, track_count: 14 }],
    total: removed ? 0 : 1, limit: 50, offset: 0,
  } }))
  await page.route('**/api/files/directory', async (route) => {
    expect(route.request().method()).toBe('DELETE')
    expect(route.request().postDataJSON()).toEqual({ path: target, confirm_path: target })
    deletes++
    removed = true
    await route.fulfill({ json: { success: true } })
  })
  await page.goto('/library?q=' + encodeURIComponent('Кино'))
  const list = page.getByRole('list', { name: 'Вложенные папки' })
  const remove = list.getByRole('button', { name: 'Удалить папку ' + target })
  await expect(list).toContainText('14 треков')
  await remove.click()
  await expect(page.getByRole('dialog')).toContainText(target)
  await settleConfirmation(page, false)
  expect(deletes).toBe(0)
  await remove.click()
  await settleConfirmation(page, true)
  await expect(page.getByText('Папки не найдены', { exact: true })).toBeVisible()
  await expect(page.getByText('Найдено: 0', { exact: true })).toBeVisible()
  await expect(list).toHaveCount(0)
  expect(deletes).toBe(1)
})

test('search results hide destructive actions for regular users at narrow widths', async ({ page }) => {
  await page.route('**/api/auth/me', (route) => route.fulfill({ json: {
    authenticated: true, email: 'member@example.test', login: 'member@example.test', role: 'user',
    user: { id: 'member-test', email: 'member@example.test', role: 'user' },
  } }))
  await page.route('**/files/directories?*', (route) => route.fulfill({ json: {
    items: [{ name: 'Релиз', path: 'Очень длинное имя исполнителя/Релиз', track_count: 12 }],
    total: 1, limit: 50, offset: 0,
  } }))
  await page.goto('/library?q=' + encodeURIComponent('Релиз'))
  await expect(page.getByRole('list', { name: 'Вложенные папки' })).toContainText('12 треков')
  await expect(page.getByRole('button', { name: /Удалить папку/ })).toHaveCount(0)
  for (const width of [320, 360, 390, 412, 430, 480, 630, 768, 1024, 1440, 1920]) {
    await page.setViewportSize({ width, height: 900 })
    await expectControlsFit(page.locator('.library-page'), 'directory search ' + width)
  }
})

test('delete requires exact selected paths and never retries a lost response', async ({ page }) => {
  const calls: unknown[] = []
  let current = [...tracks]
  await page.route(/\/files(?:\?|$)/, async (route) => {
    const url = new URL(route.request().url())
    if (route.request().method() === 'DELETE') {
      expect(url.searchParams.get('library_files')).toBe('true')
      const body = route.request().postDataJSON()
      calls.push(body)
      expect(body).toEqual({ paths: [track1] })
      current = current.filter((track) => track.path !== track1)
      return route.abort('failed')
    }
    const path = url.searchParams.get('path') ?? ''
    return route.fulfill({ json: {
      current_path: path, parent_path: '', breadcrumbs: [{ name: path, path }],
      items: current.map((track) => ({ name: track.path.split('/').pop(), path: track.path, type: 'file', is_dir: false, size: 3200000, title: track.title, artist: track.artist })),
      total_directories: 0, total_files: current.length,
    } })
  })
  await page.route(/\/tags(?:\?|$)/, (route) => route.fulfill({ json: { album: {}, tracks: current, source_dir: folder, has_cover: false } }))
  await page.goto(`/library?path=${encodeURIComponent(folder)}`)
  const remove = page.getByRole('button', { name: 'Удалить выбранные файлы' })
  await expect(remove).toBeDisabled()
  await page.getByRole('checkbox', { name: 'Выбрать 01.mp3' }).check()
  await remove.click()
  await expect(page.getByRole('dialog')).toContainText(track1)
  await expect(page.getByRole('dialog')).not.toContainText(track2)
  await settleConfirmation(page, false)
  expect(calls).toHaveLength(0)
  await remove.click()
  await settleConfirmation(page, true)
  await expect(page.getByRole('status').filter({ hasText: 'Удаление не подтверждено' })).toBeVisible()
  await expect(page.getByRole('checkbox', { name: 'Выбрать 01.mp3' })).toHaveCount(0)
  await expect(page.getByRole('checkbox', { name: 'Выбрать 02.mp3' })).toBeVisible()
  await expect(remove).toBeDisabled()
  await page.reload()
  await expect(page.getByRole('checkbox', { name: 'Выбрать 02.mp3' })).toBeVisible()
  expect(calls).toEqual([{ paths: [track1] }])
})

test('cover removal is a confirmed draft with explicit scope and refetch', async ({ page }) => {
  const calls: unknown[] = []
  let removed = false
  await page.route('**/tags/cover?*', (route) => route.fulfill(removed ? { status: 404, json: { error: 'cover missing' } } : { contentType: 'image/png', body: Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jRZsAAAAASUVORK5CYII=', 'base64') }))
  await page.route('**/tags/batch-edit', (route) => {
    const body = route.request().postDataJSON()
    calls.push(body)
    expect(body).toMatchObject({ tracks: [{ path: track1 }], cover: { scope: 'tracks', remove: true } })
    removed = true
    return route.fulfill({ json: { success: true, track_results: [{ path: track1, status: 'saved' }], cover_status: 'saved' } })
  })
  await page.goto(`/library?path=${encodeURIComponent(folder)}`)
  await page.getByRole('checkbox', { name: 'Выбрать 01.mp3' }).check()
  await page.getByRole('tab', { name: 'Обложка' }).click()
  await page.getByRole('button', { name: 'Удалить обложку', exact: true }).click()
  expect(calls).toHaveLength(0)
  const save = page.getByRole('button', { name: 'Сохранить выбранные' })
  await save.click()
  await settleConfirmation(page, false)
  expect(calls).toHaveLength(0)
  await save.click()
  await settleConfirmation(page, true)
  await expect(page.getByRole('status').filter({ hasText: 'Сохранено дорожек: 1' })).toBeVisible()
  await expect(page.getByText('У выбранной дорожки нет обложки.')).toBeVisible()
  expect(calls).toHaveLength(1)
})

test('multiple release folders preserve independent selection and partial save drafts', async ({ page }) => {
  const otherFolder = 'Artist %25/Other %2f'
  const otherTrack = `${otherFolder}/01.mp3`
  const first = { ...tracks[0], path: track1 }
  const second = { ...tracks[1], path: otherTrack, album: 'Other', track_number: 1 }
  const calls: string[][] = []
  let firstSaved = false
  await page.route('**/files/directories?*', (route) => route.fulfill({ json: { items: [{ name: 'Album', path: folder }, { name: 'Other', path: otherFolder }], total: 2, limit: 50, offset: 0 } }))
  await page.route(/\/files(?:\?|$)/, (route) => {
    const path = new URL(route.request().url()).searchParams.get('path') ?? ''
    const item = path === folder ? first : path === otherFolder ? second : null
    return route.fulfill({ json: {
      current_path: path, parent_path: '', breadcrumbs: [{ name: path || 'Корень', path }],
      items: item ? [{ name: '01.mp3', path: item.path, type: 'file', is_dir: false, size: 3200000, title: item.title, artist: item.artist }] : [],
      total_directories: 0, total_files: item ? 1 : 0,
    } })
  })
  await page.route(/\/tags(?:\?|$)/, (route) => {
    const path = new URL(route.request().url()).searchParams.get('path')
    return route.fulfill({ json: { album: {}, tracks: path === folder ? [{ ...first, title: firstSaved ? 'Saved A' : first.title }] : [second], source_dir: path, has_cover: false } })
  })
  await page.route('**/tags/batch-edit', (route) => {
    const body = route.request().postDataJSON() as { tracks: { path: string; title: string }[] }
    calls.push(body.tracks.map((track) => track.path))
    if (body.tracks[0].path === track1) {
      expect(body.tracks).toMatchObject([{ path: track1, title: 'Saved A' }])
      firstSaved = true
      return route.fulfill({ json: { success: true, track_results: [{ path: track1, status: 'saved' }] } })
    }
    expect(body.tracks).toMatchObject([{ path: otherTrack, title: 'Draft B' }])
    return route.fulfill({ status: 207, json: { success: false, track_results: [{ path: otherTrack, status: 'failed', error: 'write failed B' }] } })
  })
  const releases = new URLSearchParams()
  releases.append('release', folder)
  releases.append('release', otherFolder)
  await page.goto(`/library?${releases}`)
  await expect(page.getByRole('heading', { name: 'Многорелизный редактор' })).toBeVisible()
  expect(new URL(page.url()).searchParams.getAll('release')).toEqual([folder, otherFolder])
  const a = page.getByRole('region', { name: 'Релиз ' + folder, exact: true })
  const b = page.getByRole('region', { name: 'Релиз ' + otherFolder, exact: true })
  for (const [region, title] of [[a, 'Saved A'], [b, 'Draft B']] as const) {
    await region.getByRole('checkbox', { name: 'Выбрать 01.mp3' }).check()
    await region.getByRole('button', { name: 'Редактировать Название 01.mp3' }).click()
    await region.getByRole('textbox', { name: 'Правка Название 01.mp3' }).fill(title)
    await page.keyboard.press('Enter')
  }
  await a.getByRole('button', { name: 'Сохранить выбранные' }).click()
  await expect(page.getByRole('status').filter({ hasText: 'Сохранено дорожек: 1' })).toBeVisible()
  await expect(b.getByRole('button', { name: 'Редактировать Название 01.mp3' })).toContainText('Draft B')
  await b.getByRole('button', { name: 'Сохранить выбранные' }).click()
  await expect(page.getByRole('status').filter({ hasText: 'write failed B' })).toBeVisible()
  expect(calls).toEqual([[track1], [otherTrack]])
  await expect(b.getByRole('button', { name: 'Редактировать Название 01.mp3' })).toContainText('Draft B')
  await page.getByRole('navigation', { name: 'Основная навигация' }).getByRole('link', { name: 'Медиатека' }).click()
  await settleConfirmation(page, false)
  await expect(page.getByRole('heading', { name: 'Многорелизный редактор' })).toBeVisible()
})

test('regex transformation previews and saves only the explicitly selected track', async ({ page }) => {
  let current = tracks.map((track) => ({ ...track }))
  const writes: unknown[] = []
  await page.route(/\/tags(?:\?|$)/, (route) => route.fulfill({ json: { album: {}, tracks: current, source_dir: folder, has_cover: false } }))
  await page.route('**/tags/batch-edit', (route) => {
    const body = route.request().postDataJSON() as { tracks: typeof tracks }
    writes.push(body)
    expect(body.tracks).toHaveLength(1)
    expect(body.tracks[0]).toMatchObject({ path: track1, title: 'Edited Second' })
    current = current.map((track) => track.path === track1 ? { ...track, ...body.tracks[0] } : track)
    return route.fulfill({ json: { success: true, track_results: [{ path: track1, status: 'saved' }] } })
  })
  await page.goto(`/library?path=${encodeURIComponent(folder)}`)
  await page.getByRole('checkbox', { name: 'Выбрать 01.mp3' }).check()
  await page.getByRole('button', { name: 'Замена' }).click()
  const bulk = page.locator('.tag-replace-panel')
  await bulk.getByLabel('Поле', { exact: true }).selectOption('title')
  await bulk.getByLabel('Найти', { exact: true }).fill('^(Second)$')
  await bulk.getByLabel('Заменить', { exact: true }).fill('Edited $1')
  await bulk.getByRole('checkbox', { name: 'Regex' }).check()
  await bulk.getByRole('button', { name: 'Предпросмотр замены' }).click()
  const diff = page.locator('.tag-diff')
  await expect(diff).toContainText('Second → Edited Second')
  await expect(diff).not.toContainText('02.mp3')
  expect(writes).toHaveLength(0)
  await page.getByRole('button', { name: 'Сохранить выбранные' }).click()
  await expect(page.getByRole('status').filter({ hasText: 'Сохранено дорожек: 1' })).toBeVisible()
  expect(writes).toHaveLength(1)
  await page.reload()
  await expect(page.getByRole('button', { name: 'Редактировать Название 01.mp3' })).toHaveText('Edited Second')
  await expect(page.getByRole('button', { name: 'Редактировать Название 02.mp3' })).toHaveText('First')
})

test('manual catalog mapping changes only the chosen local row and survives reload', async ({ page }) => {
  let current = tracks.map((track) => ({ ...track }))
  const writes: unknown[] = []
  const release = { id: 'release-42', source: 'deezer', title: 'Catalog release', artist: 'Catalog artist', year: 2020, track_count: 2 }
  await page.route('**/api/catalog/search?*', (route) => route.fulfill({ json: { deezer: { items: [release] }, musicbrainz: { items: [] }, shazam: { items: [] } } }))
  await page.route('**/api/catalog/deezer/album/release-42', (route) => route.fulfill({ json: { ...release, genre: 'Electronic', tracks: [{ title: 'Wrong catalog row', artist: 'Catalog artist', track_number: 1, disc_number: 1 }, { title: 'Manual catalog row', artist: 'Catalog artist', track_number: 2, disc_number: 2 }] } }))
  await page.route(/\/tags(?:\?|$)/, (route) => route.fulfill({ json: { album: {}, tracks: current, source_dir: folder, has_cover: false } }))
  await page.route('**/tags/batch-edit', (route) => {
    const body = route.request().postDataJSON() as { tracks: typeof tracks }
    writes.push(body)
    expect(body.tracks).toHaveLength(1)
    expect(body.tracks[0]).toMatchObject({ path: track1, title: 'Manual catalog row', artist: 'Catalog artist', album: 'Catalog release', track_number: 2, disc_number: 2 })
    current = current.map((track) => track.path === track1 ? { ...track, ...body.tracks[0] } : track)
    return route.fulfill({ json: { success: true, track_results: [{ path: track1, status: 'saved' }] } })
  })
  await page.goto(`/library?path=${encodeURIComponent(folder)}`)
  await page.getByRole('checkbox', { name: 'Выбрать 01.mp3' }).check()
  await page.getByRole('button', { name: 'Базы · сверить релиз' }).click()
  const catalog = page.getByRole('dialog', { name: 'Сверка релиза с каталогами' })
  await catalog.getByLabel('Артист и релиз').fill('Catalog')
  await catalog.getByRole('button', { name: 'Найти релиз' }).click()
  await catalog.getByRole('button', { name: /Catalog release/ }).click()
  await catalog.getByLabel('Каталожная дорожка для Second').selectOption('1')
  await catalog.getByRole('button', { name: 'Перенести теги в редактор (1)' }).click()
  expect(writes).toHaveLength(0)
  await expect(page.locator('.tag-diff')).toContainText('Manual catalog row')
  await expect(page.getByRole('button', { name: 'Редактировать Название 01.mp3' })).toHaveClass(/is-draft-change/)
  await page.getByRole('button', { name: 'Сохранить выбранные' }).click()
  await expect(page.getByRole('status').filter({ hasText: 'Сохранено дорожек: 1' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Редактировать Название 01.mp3' })).not.toHaveClass(/is-draft-change/)
  expect(writes).toHaveLength(1)
  await page.reload()
  await expect(page.getByRole('button', { name: 'Редактировать Название 01.mp3' })).toHaveText('Manual catalog row')
  await expect(page.getByRole('button', { name: 'Редактировать Название 02.mp3' })).toHaveText('First')
})

test('catalog comparison stages the whole matched release before saving', async ({ page }) => {
  const release = { id: 'release-43', source: 'deezer', title: 'Album', artist: 'Artist', year: 2020, track_count: 2 }
  await page.route('**/api/catalog/search?*', (route) => route.fulfill({ json: { deezer: { items: [release] }, musicbrainz: { items: [] }, shazam: { items: [] } } }))
  await page.route('**/api/catalog/deezer/album/release-43', (route) => route.fulfill({ json: { ...release, genre: 'Electronic', tracks: [{ title: 'Second', artist: 'Catalog artist', track_number: 1, disc_number: 1 }, { title: 'First', artist: 'Catalog artist', track_number: 2, disc_number: 1 }] } }))
  await page.goto(`/library?path=${encodeURIComponent(folder)}`)
  await page.getByRole('button', { name: 'Базы · сверить релиз' }).click()
  const catalog = page.getByRole('dialog', { name: 'Сверка релиза с каталогами' })
  await catalog.getByRole('button', { name: 'Найти релиз' }).click()
  await catalog.getByRole('button', { name: /Album.*2 треков/ }).click()
  await expect(catalog.getByLabel('Каталожная дорожка для Second')).toHaveValue('0')
  await expect(catalog.getByLabel('Каталожная дорожка для First')).toHaveValue('1')
  await catalog.getByRole('button', { name: 'Перенести теги в редактор (2)' }).click()
  await expect(page.locator('.tag-diff')).toContainText('Catalog artist')
  await expect(page.getByRole('checkbox', { name: 'Выбрать 01.mp3' })).toBeChecked()
  await expect(page.getByRole('checkbox', { name: 'Выбрать 02.mp3' })).toBeChecked()
})

test('mobile library folder rows remain full-width for non-admin users', async ({ page }) => {
  await page.route('**/api/auth/me', (route) => route.fulfill({ json: {
    authenticated: true, email: 'member@example.test', login: 'member@example.test', role: 'user',
    user: { id: 'member-test', email: 'member@example.test', role: 'user' },
  } }))
  await page.route(/\/files(?:\?|$)/, (route) => route.fulfill({ json: {
    current_path: '', parent_path: null, breadcrumbs: [{ name: 'Корень', path: '' }],
    items: [{ name: 'Ambient', path: 'Ambient', type: 'directory', is_dir: true, size: 0, mod_time: '', has_cover: false, lyrics_status: 'none', track_count: 12 }],
    total_directories: 1, total_files: 0,
  } }))
  await page.setViewportSize({ width: 390, height: 844 })
  await page.goto('/library')
  const folder = page.getByRole('button', { name: /Ambient/ })
  await expect(folder).toBeVisible()
  await expect(page.getByRole('button', { name: /Удалить папку/ })).toHaveCount(0)
  const dimensions = await folder.evaluate((element) => ({
    width: element.getBoundingClientRect().width,
    parentWidth: element.parentElement?.getBoundingClientRect().width ?? 0,
  }))
  expect(dimensions.width).toBeGreaterThan(dimensions.parentWidth - 48)
  expect(dimensions.width).toBeGreaterThan(250)
})

test('catalog dialog filters providers and fits mobile widths', async ({ page }, testInfo) => {
  await page.route('**/api/catalog/search?*', (route) => route.fulfill({ json: { deezer: { items: [{ id: 'deezer-release', source: 'deezer', title: 'Deezer release', artist: 'Artist', year: 2020, track_count: 2 }] }, musicbrainz: { items: [{ id: 'mb-release', source: 'musicbrainz', title: 'MusicBrainz release', artist: 'Artist', year: 2020, track_count: 2 }] } } }))
  await page.goto(`/library?path=${encodeURIComponent(folder)}`)
  await page.getByRole('button', { name: 'Базы · сверить релиз' }).click()
  const catalog = page.getByRole('dialog', { name: 'Сверка релиза с каталогами' })
  await expect(catalog.getByRole('button', { name: 'Найти исполнителя' })).toHaveCount(0)
  await catalog.getByRole('button', { name: 'MusicBrainz (1)' }).click()
  await expect(catalog.getByRole('list', { name: 'Найденные релизы' }).getByRole('button')).toHaveCount(1)
  await expect(catalog.getByRole('button', { name: /MusicBrainz release/ })).toBeVisible()
  await expect(catalog.locator('.tag-catalog-release-heading')).toContainText('MusicBrainz release')
  for (const width of [320, 360, 390, 412, 430, 480, 630, 768, 1024, 1440, 1920]) {
    await page.setViewportSize({ width, height: 900 })
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBeTruthy()
    if (width === 390 || width === 1440) await page.screenshot({ path: testInfo.outputPath(`catalog-${width}.png`) })
  }
})
