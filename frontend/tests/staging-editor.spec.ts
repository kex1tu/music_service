import { expect, test, type Page } from '@playwright/test'
import { mockEmptyApp } from './fixtures/emptyApp'
import { settleConfirmation } from './fixtures/confirm'

const alpha = 'job-alpha'
const beta = 'job-beta'
const backfill = 'job-backfill'
const pathFor = (id: string, n: number) => `tmp_downloads/${id}/converted/${n}.mp3`
function track(id: string, n: number, title: string, album: string, artist = 'Artist') {
  return { track_id: id + '-' + n, track_number: n, disc_number: 1, title, artist, album, album_artist: artist,
    duration: 180, audio_source_url: 'https://soundcloud.com/artist/' + title, converted_path: `${id}/converted/${n}.mp3`, status: 'ready' }
}
type TestTrack = ReturnType<typeof track>
type Submitted = { source_dir: string; reorganize: boolean; cover_base64?: string; tracks: { path: string; title: string; album: string; album_artist?: string; genre?: string }[] }

async function mockStaging(page: Page) {
  await mockEmptyApp(page)
  const files: Record<string, TestTrack[]> = {
    [alpha]: [track(alpha, 1, 'First', 'Alpha'), track(alpha, 2, 'Second', 'Beta')],
    [beta]: [track(beta, 1, 'Third', 'alpha', 'ARTIST'), track(beta, 2, 'Solo', 'Singles')],
  }
  const deleted = new Set<string>()
  const jobs = [alpha, beta, backfill, 'job-replacement', 'job-active'].map((id) => ({
    id, status: id === beta ? 'PARTIAL_READY' : id === 'job-active' ? 'DOWNLOADING' : 'READY',
    source: 'soundcloud', url: 'https://soundcloud.com/artist/' + id, progress: 100, current_step: 'Готово',
    total_tracks: 2, completed_tracks: 2, is_backfill: id === backfill, is_redownload: id === 'job-replacement',
    target_album_path: id === backfill ? 'Existing/Album' : undefined,
    album_title: id, artist_name: 'Artist', created_at: '2026-12-01T12:00:00Z', tracks: [],
  }))
  const payloads: Submitted[] = []
  const finished: string[] = []
  let failPath = ''
  let relocated = false
  await page.route((url) => url.pathname === '/downloads', (route) => route.request().resourceType() === 'document' ? route.continue() : route.fulfill({ json: jobs.filter((job) => !deleted.has(job.id)) }))
  await page.route('**/downloads/queue/summary', (route) => route.fulfill({ json: {
    active_jobs: 1, queued_jobs: 0, completed_jobs: 3, error_jobs: 0, total_tracks: 6, completed_tracks: 4, overall_progress: 80, is_paused: false,
  } }))
  await page.route((url) => /^\/downloads\/job-[^/]+(?:\/tracks)?$/.test(url.pathname), async (route) => {
    const url = new URL(route.request().url())
    const id = url.pathname.split('/')[2]
    if (route.request().method() === 'DELETE') {
      expect(url.searchParams.get('imported')).toBe('true')
      finished.push(id)
      if ((files[id] ?? []).length) return route.fulfill({ json: { status: 'pending', job_id: id } })
      deleted.add(id)
      return route.fulfill({ json: { status: 'deleted', job_id: id } })
    }
    const job = jobs.find((item) => item.id === id)
    if (!job || deleted.has(id)) return route.fulfill({ status: 404, json: { error: 'job not found' } })
    if (!url.pathname.endsWith('/tracks')) return route.fulfill({ json: job })
    return route.fulfill({ json: { job_id: id, album: 'Playlist', album_artist: 'Artist', track_total: 2, disc_total: 1,
      is_backfill: job.is_backfill, tracks: files[id] ?? [] } })
  })
  await page.route('**/tags/cover?*', (route) => route.fulfill({ status: 404, body: '' }))
  await page.route('**/tags/batch', async (route) => {
    const payload = route.request().postDataJSON() as Submitted
    payloads.push(payload)
    const id = payload.source_dir.split('/')[1]
    const results = payload.tracks.map((item) => ({
      source_path: item.path, status: item.path === failPath ? (relocated ? 'tag_error' : 'missing') : 'moved',
      ...(item.path === failPath ? { error: 'write failed', ...(relocated ? { destination_path: 'Artist/Album/02.mp3' } : {}) } : {}),
    }))
    const removed = new Set(results.filter((item) => item.status === 'moved' || item.status === 'tag_error').map((item) => item.source_path))
    files[id] = files[id].filter((item) => !removed.has('tmp_downloads/' + item.converted_path))
    return route.fulfill({ json: { success: results.every((item) => item.status === 'moved'), track_results: results, tracks: [], destination_dir: '' } })
  })
  return { files, payloads, finished, fail: (path: string, moved = false) => { failPath = path; relocated = moved } }
}

test('queue all opens React, groups by album metadata across jobs, and imports only the selected release', async ({ page }) => {
  const mock = await mockStaging(page)
  await page.goto('/downloads')
  await page.getByRole('link', { name: 'В теги всё (3)' }).first().click()
  await expect(page).toHaveURL(/\/library\/staging\?all=1$/)
  await expect(page.getByRole('heading', { name: 'Редактор скачанных релизов' })).toBeVisible()
  const group = page.getByRole('region', { name: 'Artist — Alpha', exact: true })
  await expect(group.getByRole('heading')).toHaveText('Artist — Alpha')
  await expect(page.getByRole('region', { name: 'Artist — Beta', exact: true })).toBeVisible()
  await expect(page.getByRole('region', { name: 'Синглы — Artist', exact: false })).toBeVisible()
  await expect(page.getByRole('link', { name: /job-backfill.*редактор полного релиза/ })).toHaveAttribute('href', '/library/backfill?job=job-backfill')
  await group.getByRole('checkbox', { name: 'Выбрать релиз' }).check()
  await group.getByRole('textbox', { name: 'Жанр', exact: true }).fill('Electronic')
  await group.getByRole('button', { name: 'Обложка', exact: true }).click()
  await group.getByLabel('Файл JPEG/PNG').setInputFiles({ name: 'cover.png', mimeType: 'image/png', buffer: Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jR8kAAAAASUVORK5CYII=', 'base64') })
  await expect(group.getByText(/Выбрана: cover.png/)).toBeVisible()
  await group.getByRole('button', { name: 'Импортировать выбранные в релизе (2)' }).click()
  await settleConfirmation(page, true)
  await expect(page.getByText('Импортировано: 2', { exact: true })).toBeVisible()
  expect(mock.payloads).toHaveLength(2)
  expect(mock.payloads.map((item) => item.tracks.map((t) => t.path))).toEqual([[pathFor(alpha, 1)], [pathFor(beta, 1)]])
  for (const payload of mock.payloads) {
    expect(payload.reorganize).toBe(true)
    expect(payload.tracks[0].genre).toBe('Electronic')
    expect(payload.tracks[0].album).toBe('Alpha')
    expect(payload.tracks[0].album_artist).toBe('Artist')
    expect(payload.cover_base64).toBeTruthy()
  }
  expect(mock.finished).toEqual([])
  await expect(page.getByRole('region', { name: 'Artist — Beta', exact: true })).toBeVisible()
  await expect(page.getByRole('region', { name: 'Синглы — Artist', exact: true })).toBeVisible()
})

test('single job retains a failed draft, does not clean up until all confirmed tracks are moved', async ({ page }) => {
  const mock = await mockStaging(page)
  mock.fail(pathFor(alpha, 2))
  await page.goto('/library/staging?job=' + alpha)
  const group = page.getByRole('region', { name: 'Artist — Beta', exact: true })
  await group.getByRole('textbox', { name: 'Название', exact: true }).fill('Edited second')
  await page.getByRole('button', { name: 'Выбрать всё', exact: true }).click()
  await page.getByRole('button', { name: 'Импортировать выбранные (2)', exact: true }).click()
  await settleConfirmation(page, true)
  await expect(page.getByText(/Импортировано: 1\. Не завершено:/)).toContainText('write failed')
  expect(mock.finished).toEqual([])
  await expect(group.getByRole('textbox', { name: 'Название', exact: true })).toHaveValue('Edited second')
  await expect(page.getByRole('region', { name: 'Artist — Alpha', exact: true })).toHaveCount(0)
  mock.fail('')
  await page.getByRole('button', { name: 'Импортировать выбранные (1)', exact: true }).click()
  await settleConfirmation(page, true)
  await expect(page.getByText('Импортировано: 1', { exact: true })).toBeVisible()
  expect(mock.finished).toEqual([alpha])
  expect(mock.payloads.at(-1)?.tracks).toMatchObject([{ path: pathFor(alpha, 2), title: 'Edited second' }])
})

test('no staging selection edits shared release tags and selects its tracks for import', async ({ page }) => {
  await mockStaging(page)
  await page.goto('/library/staging?all=1')
  const group = page.getByRole('region', { name: 'Artist — Alpha', exact: true })
  await expect(group.getByRole('textbox', { name: 'Название', exact: true })).toHaveValue('')
  await expect(group.getByRole('textbox', { name: 'Название', exact: true })).toHaveAttribute('placeholder', 'Смешанные значения')
  await group.getByRole('textbox', { name: 'Жанр', exact: true }).fill('Electronic')
  await expect(group.getByRole('checkbox', { name: 'Выбрать First' })).toBeChecked()
  await expect(group.getByRole('checkbox', { name: 'Выбрать Third' })).toBeChecked()
  await expect(group.getByRole('grid', { name: 'Теги дорожек: Artist — Alpha' })).toContainText('Electronic')
})

test('staging catalog comparison writes only to the import draft', async ({ page }) => {
  const mock = await mockStaging(page)
  const release = { id: 'release-1', source: 'deezer', title: 'Alpha', artist: 'Artist', year: 2020, track_count: 1 }
  await page.route('**/api/catalog/search?*', (route) => route.fulfill({ json: { deezer: { items: [release] }, musicbrainz: { items: [] } } }))
  await page.route('**/api/catalog/deezer/album/release-1', (route) => route.fulfill({ json: { ...release, genre: 'Electronic', tracks: [{ title: 'Changed first', artist: 'Artist', track_number: 1, disc_number: 1 }] } }))
  await page.goto('/library/staging?job=' + alpha)
  const group = page.getByRole('region', { name: 'Artist — Alpha', exact: true })
  await group.getByRole('button', { name: 'Базы · сверить релиз' }).click()
  const dialog = page.getByRole('dialog', { name: 'Сверка релиза с каталогами' })
  await dialog.getByLabel('Каталожная дорожка для First').selectOption('0')
  await dialog.getByRole('button', { name: 'Перенести теги в редактор (1)' }).click()
  await expect(group.getByRole('button', { name: 'Changed first' })).toHaveClass(/is-draft-change/)
  expect(mock.payloads).toHaveLength(0)
})

test('staging preserves a known year when the track or catalog year is zero', async ({ page }) => {
  const mock = await mockStaging(page)
  await page.route('**/downloads/' + alpha + '/tracks', (route) => route.fulfill({ json: {
    job_id: alpha, album: 'Alpha', album_artist: 'Artist', year: 2017, track_total: 1, disc_total: 1,
    tracks: [{ ...mock.files[alpha][0], year: 0 }],
  } }))
  const release = { id: 'release-1', source: 'deezer', title: 'Alpha', artist: 'Artist', year: 0, track_count: 1 }
  await page.route('**/api/catalog/search?*', (route) => route.fulfill({ json: { deezer: { items: [release] }, musicbrainz: { items: [] } } }))
  await page.route('**/api/catalog/deezer/album/release-1', (route) => route.fulfill({ json: {
    ...release, tracks: [{ title: 'First', artist: 'Artist', track_number: 1, disc_number: 1 }],
  } }))
  await page.goto('/library/staging?job=' + alpha)
  const group = page.getByRole('region', { name: 'Artist — Alpha', exact: true })
  await expect(group.getByRole('spinbutton', { name: 'Год', exact: true })).toHaveValue('2017')
  await group.getByRole('button', { name: 'Базы · сверить релиз' }).click()
  const dialog = page.getByRole('dialog', { name: 'Сверка релиза с каталогами' })
  await dialog.getByLabel('Каталожная дорожка для First').selectOption('0')
  await dialog.getByRole('button', { name: 'Перенести теги в редактор (1)' }).click()
  await expect(group.getByRole('spinbutton', { name: 'Год', exact: true })).toHaveValue('2017')
  await group.getByRole('button', { name: 'Импортировать выбранные в релизе (1)', exact: true }).click()
  await settleConfirmation(page, true)
  await expect.poll(() => mock.payloads.length).toBe(1)
  expect(mock.payloads[0].tracks).toMatchObject([{ path: pathFor(alpha, 1), year: 2017 }])
})

test('selected staging row supports the same inline title edit as the library table', async ({ page }) => {
  await mockStaging(page)
  await page.setViewportSize({ width: 1920, height: 900 })
  await page.goto('/library/staging?job=' + alpha)
  const group = page.getByRole('region', { name: 'Artist — Alpha', exact: true })
  const cells = group.locator('.staging-table-row button.staging-table-title')
  await expect(cells).toHaveCount(3)
  async function expectPlainCells() {
    for (const cell of await cells.all()) {
      await expect(cell).toBeVisible()
      await expect(cell).toHaveCSS('border-top-width', '0px')
      await expect(cell).toHaveCSS('background-color', 'rgba(0, 0, 0, 0)')
      await expect(cell).toHaveCSS('padding-left', '0px')
    }
  }
  await expectPlainCells()
  await group.getByRole('checkbox', { name: 'Выбрать First' }).check()
  await expectPlainCells()
  await group.getByRole('button', { name: 'First', exact: true }).click()
  await group.getByRole('textbox', { name: 'Правка Название First' }).fill('Edited inline')
  await page.keyboard.press('Enter')
  await expect(group.getByRole('textbox', { name: 'Название', exact: true })).toHaveValue('Edited inline')
  await expect(group.getByRole('button', { name: 'Edited inline' })).toHaveClass(/is-draft-change/)
  await expect(group.getByRole('button', { name: 'Edited inline' })).toHaveCSS('font-weight', '700')
  await expectPlainCells()
})

test('staging cover search uses the shared selection dialog', async ({ page }) => {
  await mockStaging(page)
  await page.route('**/tags/covers/search?*', (route) => route.fulfill({ json: [{ source: 'deezer', title: 'Alpha', artist: 'Artist', cover_url: 'https://example.test/cover.jpg', width: 1400, height: 1400 }] }))
  await page.goto('/library/staging?job=' + alpha)
  const group = page.getByRole('region', { name: 'Artist — Alpha', exact: true })
  await group.getByRole('button', { name: 'Обложка' }).click()
  await group.getByRole('button', { name: 'Найти обложки' }).click()
  const dialog = page.getByRole('dialog', { name: 'Выбор обложки' })
  await expect(dialog.getByText('deezer · 1400×1400')).toBeVisible()
  await dialog.getByRole('button', { name: 'Выбрать' }).click()
  await expect(group.getByText('Выбрана: deezer: Alpha')).toBeVisible()
})

test('changed source and foreign path cannot be imported from a stale draft', async ({ page }) => {
  const mock = await mockStaging(page)
  mock.files[alpha].push({ ...track(alpha, 3, 'Foreign', 'Alpha'), converted_path: beta + '/converted/99.mp3' })
  await page.goto('/library/staging?job=' + alpha)
  await page.getByRole('button', { name: 'Выбрать всё', exact: true }).click()
  await expect(page.getByText(/Foreign/)).toHaveCount(0)
  mock.files[alpha][0].audio_source_url = 'https://soundcloud.com/artist/replaced'
  await page.getByRole('button', { name: 'Импортировать выбранные (2)', exact: true }).click()
  await settleConfirmation(page, true)
  await expect(page.getByText(/состав задачи изменился; обновите редактор/)).toBeVisible()
  expect(mock.payloads).toEqual([])
  expect(mock.finished).toEqual([])
  await expect(page.getByText('Дорожка изменилась. Отмените старый черновик перед повторным выбором.')).toHaveCount(1)
})

test('moved file with tag error is not retried automatically or cleaned up', async ({ page }) => {
  const mock = await mockStaging(page)
  mock.fail(pathFor(alpha, 1), true)
  await page.goto('/library/staging?job=' + alpha)
  await page.getByRole('button', { name: 'Выбрать всё', exact: true }).click()
  await page.getByRole('button', { name: 'Импортировать выбранные (2)', exact: true }).click()
  await settleConfirmation(page, true)
  await expect(page.getByText(/автоматический повтор заблокирован/)).toBeVisible()
  expect(mock.payloads).toHaveLength(1)
  expect(mock.finished).toEqual([])
  await expect(page.getByText('Неподтверждённый черновик: ' + pathFor(alpha, 1))).toBeVisible()
  await expect(page.getByRole('button', { name: 'Импортировать выбранные (0)', exact: true })).toBeDisabled()
})


test('release metadata fields use the same inspector on mobile and tablet', async ({ page }) => {
  await mockStaging(page)
  await page.setViewportSize({ width: 390, height: 900 })
  await page.goto('/library/staging?job=' + alpha)
  const group = page.getByRole('region', { name: 'Artist — Alpha', exact: true })
  const fields = group.locator('.tag-inspector-fields').first()
  const fieldLabel = fields.locator('label').first()
  await expect(fieldLabel).toBeVisible()

  for (const width of [390, 832]) {
    await page.setViewportSize({ width, height: 900 })
    expect(await fieldLabel.evaluate((element) => getComputedStyle(element).display)).toBe('grid')
    const columns = await fields.evaluate((element) => getComputedStyle(element).gridTemplateColumns.trim().split(/\s+/).length)
    expect(columns).toBe(1)
  }

  const selectRelease = group.locator('label.staging-select').first()
  const checkboxStyle = await selectRelease.evaluate((element) => ({
    display: getComputedStyle(element).display,
    alignItems: getComputedStyle(element).alignItems,
  }))
  expect(checkboxStyle.display).toBe('flex')
  expect(checkboxStyle.alignItems).toBe('center')
  await group.getByRole('checkbox', { name: 'Выбрать релиз' }).check()
  await group.getByRole('button', { name: 'Импортировать выбранные в релизе (1)' }).click()
  const confirmation = page.getByRole('dialog')
  await expect(confirmation).toBeVisible()
  await expect(confirmation.getByRole('button', { name: 'Отмена' })).toBeVisible()
  await settleConfirmation(page, false)
  await expect(confirmation).toBeHidden()
})

test('staging inspector keeps the release list and actions within target widths', async ({ page }, testInfo) => {
  await mockStaging(page)
  await page.goto('/library/staging?job=' + alpha)
  const group = page.getByRole('region', { name: 'Artist — Alpha', exact: true })
  await expect(group.getByRole('button', { name: /First/ })).toBeVisible()
  for (const width of [320, 360, 390, 412, 430, 768, 1024, 1440, 1920]) {
    await page.setViewportSize({ width, height: 900 })
    await expect(group.getByRole('textbox', { name: 'Название', exact: true })).toBeVisible()
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width)
    if (width === 390 || width === 1440) await page.screenshot({ path: testInfo.outputPath(`staging-${width}.png`) })
  }
})

test('switching tracks in one release keeps each draft with its original track', async ({ page }) => {
  await mockStaging(page)
  await page.goto('/library/staging?all=1')
  const group = page.getByRole('region', { name: 'Artist — Alpha', exact: true })
  await group.getByRole('button', { name: 'First', exact: true }).click()
  await group.getByRole('textbox', { name: 'Название', exact: true }).fill('Edited first')
  await group.getByRole('button', { name: /Third/ }).click()
  await expect(group.getByRole('textbox', { name: 'Название', exact: true })).toHaveValue('Third')
  await group.getByRole('textbox', { name: 'Название', exact: true }).fill('Edited third')
  await group.getByRole('button', { name: /Edited first/ }).click()
  await expect(group.getByRole('textbox', { name: 'Название', exact: true })).toHaveValue('Edited first')
  await group.getByRole('button', { name: /Edited third/ }).click()
  await expect(group.getByRole('textbox', { name: 'Название', exact: true })).toHaveValue('Edited third')
})
