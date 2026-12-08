import { expect, test } from '@playwright/test'

const summary = {
  total_tracks: 20,
  total_albums: 5,
  missing_lyrics_count: 2,
  missing_covers_count: 1,
  duplicates_count: 1,
  incomplete_albums_count: 1,
  invalid_paths_count: 1,
  non_en_genres_count: 1,
  tag_issues_count: 1,
}


function silentWav(seconds: number): Buffer {
  const sampleRate = 8000
  const dataSize = sampleRate * seconds * 2
  const wav = Buffer.alloc(44 + dataSize)
  wav.write('RIFF', 0)
  wav.writeUInt32LE(36 + dataSize, 4)
  wav.write('WAVE', 8)
  wav.write('fmt ', 12)
  wav.writeUInt32LE(16, 16)
  wav.writeUInt16LE(1, 20)
  wav.writeUInt16LE(1, 22)
  wav.writeUInt32LE(sampleRate, 24)
  wav.writeUInt32LE(sampleRate * 2, 28)
  wav.writeUInt16LE(2, 32)
  wav.writeUInt16LE(16, 34)
  wav.write('data', 36)
  wav.writeUInt32LE(dataSize, 40)
  return wav
}

test.beforeEach(async ({ page }) => {
  await page.route('**/api/auth/me', (route) =>
    route.fulfill({ json: { authenticated: false, login: '' } }),
  )
  await page.route('**/api/audit/summary', (route) =>
    route.fulfill({ json: summary }),
  )
  await page.route('**/api/audit/refresh', (route) =>
    route.fulfill({ json: summary }),
  )
})

test('eight metrics navigate to lists and duplicate resolution keeps an explicit file', async ({
  page,
}) => {
  let resolution: unknown = null
  let reviewRequired = false
  await page.route('**/api/audit/duplicates', (route) =>
    route.fulfill({
      json: {
        groups: [
          {
            key: 'group-1',
            title: 'Track',
            artist: 'Artist',
            album_dir: 'Artist/Album',
            tracks: [
              { path: 'Artist/Album/01.mp3', bitrate: 320 },
              { path: 'Artist/Album/01 copy.mp3', bitrate: 128 },
            ],
          },
        ],
        total_duplicate_files: 1,
      },
    }),
  )
  await page.route('**/api/audit/duplicates/resolve', (route) => {
    resolution = route.request().postDataJSON()
    return route.fulfill({
      json: reviewRequired ? { success: true, review_groups: 1, deleted_count: 0, deleted_files: [], errors: [] } : {
        success: true,
        deleted_count: 1,
        deleted_files: ['Artist/Album/01 copy.mp3'],
        errors: [],
      },
    })
  })
  await page.goto('/app/audit')
  await expect(page.locator('.audit-metric')).toHaveCount(8)
  await expect(page.getByRole('link', { name: /Без обложек/ })).toContainText(
    '1',
  )
  await page.getByRole('link', { name: /Дубликаты/ }).click()
  await expect(page).toHaveURL(/\/app\/audit\/duplicates$/)
  await expect(page.getByText('Artist — Track')).toBeVisible()
  await expect(
    page.getByRole('button', { name: 'Удалить выбранные дубликаты' }),
  ).toBeDisabled()
  await page.getByRole('radio').first().check()
  page.once('dialog', (dialog) => void dialog.dismiss())
  await page.getByRole('button', { name: 'Удалить выбранные дубликаты' }).click()
  expect(resolution).toBeNull()
  page.once('dialog', (dialog) => {
    expect(dialog.message()).toContain('01 copy.mp3')
    void dialog.accept()
  })
  await page
    .getByRole('button', { name: 'Удалить выбранные дубликаты' })
    .click()
  await expect
    .poll(() => resolution)
    .toMatchObject({
      group_key: 'group-1',
      keep_path: 'Artist/Album/01.mp3',
      paths_to_delete: ['Artist/Album/01 copy.mp3'],
    })
  reviewRequired = true
  page.once('dialog', (dialog) => void dialog.accept())
  await page.getByRole('button', { name: 'Удалить выбранные дубликаты' }).click()
  await expect(page.getByRole('status')).toContainText('ручная проверка групп: 1; удалено файлов: 0')
})

test('incomplete album queues only confirmed missing positions', async ({
  page,
}) => {
  let download: unknown = null
  await page.route('**/api/audit/incomplete-albums?*', (route) =>
    route.fulfill({
      json: {
        albums: [
          {
            path: 'Artist/Album %25',
            album: 'Album',
            artist: 'Artist',
            present_count: 8,
            expected_count: 10,
            missing_track_numbers: [3, 7],
            is_catalog_matched: true,
          },
        ],
        total_incomplete_albums: 1,
        total_missing_tracks: 2,
      },
    }),
  )
  await page.route('**/api/audit/incomplete-albums/catalog-match?*', (route) =>
    route.fulfill({
      json: {
        path: 'Artist/Album %25',
        album: 'Album',
        present_count: 8,
        expected_count: 10,
        is_catalog_matched: true,
        completeness: 'incomplete',
        missing_track_numbers: [3, 7],
        missing_tracks: [
          {
            disc_number: 1,
            track_number: 3,
            title: 'Third',
            artist: 'Artist',
            duration: 200,
            is_present: false,
            deezer_id: '3',
          },
          {
            disc_number: 1,
            track_number: 7,
            title: 'Seventh',
            artist: 'Artist',
            duration: 220,
            is_present: false,
            deezer_id: '7',
          },
        ],
        all_tracks: [],
      },
    }),
  )
  await page.route(
    '**/api/audit/incomplete-albums/download-missing',
    (route) => {
      download = route.request().postDataJSON()
      return route.fulfill({ json: [{ id: 'job-1', status: 'queued' }] })
    },
  )
  await page.goto('/app/audit/albums')
  await page.getByRole('button', { name: 'Сверить с каталогом' }).click()
  page.once('dialog', (dialog) => void dialog.accept())
  await page
    .getByRole('button', { name: /Поставить недостающие позиции/ })
    .click()
  await expect
    .poll(() => download)
    .toMatchObject({
      path: 'Artist/Album %25',
      positions: [
        { disc_number: 1, track_number: 3, deezer_id: '3' },
        { disc_number: 1, track_number: 7, deezer_id: '7' },
      ],
    })
})

test('censorship shows evidence and saves decision through separate endpoint', async ({
  page,
}) => {
  let decision: unknown = null
  const wav = silentWav(10)
  const audioRequests = new Set<string>()
  await page.route('**/api/audit/censorship-items/12/audio**', (route) => {
    audioRequests.add(new URL(route.request().url()).search)
    const range = route.request().headers().range
    const match = range?.match(/^bytes=(\d+)-(\d*)$/)
    const headers = { 'accept-ranges': 'bytes', 'content-type': 'audio/wav' }
    if (!range) return route.fulfill({ status: 200, headers, body: wav })
    const start = match ? Number(match[1]) : wav.length
    const end = match?.[2] ? Math.min(Number(match[2]), wav.length - 1) : wav.length - 1
    if (start >= wav.length || end < start) {
      return route.fulfill({
        status: 416,
        headers: { ...headers, 'content-range': `bytes */${wav.length}` },
      })
    }
    return route.fulfill({
      status: 206,
      headers: { ...headers, 'content-range': `bytes ${start}-${end}/${wav.length}` },
      body: wav.subarray(start, end + 1),
    })
  })
  await page.route(/\/api\/audit\/censorship(?:\?|$)/, (route) =>
    route.fulfill({
      json: {
        runs: [
          {
            id: 'run-1',
            state: 'completed',
            total: 1,
            done: 1,
            errors: 0,
            created_at: '2026-12-05',
          },
        ],
        providers: ['local'],
        daily_audio_seconds: 0,
        quota: [],
        active: false,
        next_cursor: '',
      },
    }),
  )
  await page.route('**/api/audit/censorship/run-1/items?*', (route) =>
    route.fulfill({
      json: {
        items: [
          {
            id: 12,
            path: 'Artist/Track.mp3',
            current_path: 'Artist/Track.mp3',
            state: 'done',
            verdict: 'suspected',
            result: {
              audio_hash: 'hash',
              reference_audio_hash: 'reference-hash',
              coverage: 'sample',
              algorithm: 'local',
              limitations: ['Не весь трек'],
              evidence: [
                { start: 5, end: 8, kind: 'possible_beep', origin: 'audio' },
              ],
            },
            manual_decision: 'cleared',
            manual_note: '',
            decision_verified: false,
          },
        ],
      },
    }),
  )
  await page.route('**/api/audit/censorship-items/12/decision', (route) => {
    decision = route.request().postDataJSON()
    return route.fulfill({ json: { ok: true } })
  })
  await page.goto('/app/audit/censorship')
  await expect(page.getByText('Подозрение').first()).toBeVisible()
  await expect(page.getByText('Не весь трек')).toBeVisible()
  await expect(page.getByText('Сохранённое решение устарело', { exact: false })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Слушать эталон 1' })).toBeVisible()
  await expect(page.getByLabel('Эталон Artist/Track.mp3')).toHaveAttribute('src', '/api/audit/censorship-items/12/audio?reference=true')
  const targetAudio = page.getByLabel('Фрагмент Artist/Track.mp3')
  const referenceAudio = page.getByLabel('Эталон Artist/Track.mp3')
  // Capture the first actual playing event, not an arbitrary polling sample.
  for (const player of [targetAudio, referenceAudio]) {
    expect(await player.evaluate((audio) => audio.readyState)).toBe(0)
    await player.evaluate((audio) => {
      audio.addEventListener('playing', () => {
        audio.dataset.fragmentStart = String(audio.currentTime)
      }, { once: true })
    })
  }
  await page.getByRole('button', { name: 'Слушать фрагмент 1' }).click()
  await expect(targetAudio).toHaveAttribute('data-fragment-start', /.+/)
  const targetStart = Number(await targetAudio.getAttribute('data-fragment-start'))
  expect(targetStart).toBeGreaterThanOrEqual(4.95)
  expect(targetStart).toBeLessThan(5.5)
  await expect.poll(() => targetAudio.evaluate((audio) => audio.paused)).toBe(false)
  await page.getByRole('button', { name: 'Слушать эталон 1' }).click()
  await expect.poll(() => targetAudio.evaluate((audio) => audio.paused)).toBe(true)
  await expect(referenceAudio).toHaveAttribute('data-fragment-start', /.+/)
  const referenceStart = Number(await referenceAudio.getAttribute('data-fragment-start'))
  expect(referenceStart).toBeGreaterThanOrEqual(4.95)
  expect(referenceStart).toBeLessThan(5.5)
  await expect.poll(() => referenceAudio.evaluate((audio) => audio.paused)).toBe(true)
  const referenceEnd = await referenceAudio.evaluate((audio) => audio.currentTime)
  expect(referenceEnd).toBeGreaterThanOrEqual(8)
  expect(referenceEnd).toBeLessThan(9)
  expect(audioRequests.has('')).toBe(true)
  expect(audioRequests.has('?reference=true')).toBe(true)
  // Replay the already loaded target and verify its end boundary as well.
  await page.getByRole('button', { name: 'Слушать фрагмент 1' }).click()
  await expect.poll(() => targetAudio.evaluate((audio) => audio.paused)).toBe(false)
  await expect.poll(() => targetAudio.evaluate((audio) => audio.paused)).toBe(true)
  const targetEnd = await targetAudio.evaluate((audio) => audio.currentTime)
  expect(targetEnd).toBeGreaterThanOrEqual(8)
  expect(targetEnd).toBeLessThan(9)
  await page
    .getByRole('combobox', { name: 'Решение' })
    .selectOption('uncertain')
  await page
    .getByRole('textbox', { name: 'Примечание' })
    .fill('Слушал фрагмент')
  await page.getByRole('button', { name: 'Сохранить решение' }).click()
  await expect
    .poll(() => decision)
    .toMatchObject({ decision: 'uncertain', note: 'Слушал фрагмент' })
})

test('searches audit index and applies only a confirmed catalog tag match', async ({ page }) => {
  let applied: unknown = null
  await page.route('**/api/audit/search?*', (route) => route.fulfill({ json: { tracks: [{ id: 1, title: 'Local', artist: 'Artist', path: 'Artist/Local.mp3' }], albums: [], artists: [] } }))
  await page.route('**/api/audit/tag-issues?*', (route) => route.fulfill({ json: { issues: [{ id: 1, file_path: 'Artist/Local.mp3', title: 'Local', artist: 'Artist', album: 'Album', year: 2020, track_number: 1, duration: 200, issues: ['Название отличается'], severity: 'review_needed', proposed: { title: 'Local', artist: 'Artist', artists: ['Artist'], album: 'Album', year: 2020 } }], total_count: 1 } }))
  await page.route('**/api/audit/tag-issues/catalog-match?*', (route) => route.fulfill({ json: { current: {}, matches: [{ source: 'deezer', title: 'Catalog', artist: 'Artist', artists: ['Artist'], album: 'Album', year: 2020, track_number: 1, duration: 200, cover_url: '', match_score: 91 }] } }))
  await page.route('**/api/audit/tag-issues/apply-catalog', (route) => { applied = route.request().postDataJSON(); return route.fulfill({ json: { success: true } }) })
  await page.goto('/app/audit')
  await page.getByRole('textbox', { name: 'Поиск по индексу аудита' }).fill('Local')
  await page.getByRole('button', { name: 'Найти', exact: true }).click()
  await expect(page.getByText('Artist — Local')).toBeVisible()
  await page.getByRole('combobox', { name: 'Категория' }).selectOption('tags')
  await expect(page.getByRole('button', { name: 'Применить предложение' })).toHaveCount(0)
  await page.getByRole('button', { name: 'Сравнить с каталогом' }).click()
  await expect(page.getByText('совпадение 91%')).toBeVisible()
  expect(applied).toBeNull()
  page.once('dialog', (dialog) => void dialog.accept())
  await page.getByRole('button', { name: 'Применить это совпадение' }).click()
  await expect.poll(() => applied).toMatchObject({ path: 'Artist/Local.mp3', title: 'Catalog', artist: 'Artist' })
})

test('audit has no horizontal overflow at target widths', async ({
  page,
}, testInfo) => {
  await page.goto('/app/audit')
  await expect(page.locator('.audit-metric')).toHaveCount(8)
  for (const width of [
    320, 360, 390, 412, 430, 480, 630, 768, 1024, 1440, 1920,
  ]) {
    await page.setViewportSize({ width, height: 900 })
    expect(
      await page.evaluate(
        () =>
          document.documentElement.scrollWidth -
          document.documentElement.clientWidth,
      ),
      `width ${width}`,
    ).toBe(0)
    if (width === 390 || width === 1440)
      await page.screenshot({
        path: testInfo.outputPath(`audit-${width}.png`),
        fullPage: true,
      })
  }
})
