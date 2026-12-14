import { expect, test } from '@playwright/test'
import { expectNoAutomatedViolations } from './fixtures/accessibility'
import { expectControlsFit, expectActionReachable } from './fixtures/layout'
import { settleConfirmation } from './fixtures/confirm'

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
    route.fulfill({ json: { authenticated: true, email: 'admin@example.test', login: 'admin@example.test', role: 'admin', user: { id: 'admin-test', email: 'admin@example.test', role: 'admin' } } }),
  )
  await page.route('**/api/audit/summary', (route) =>
    route.fulfill({ json: summary }),
  )
  await page.route('**/api/audit/refresh', (route) =>
    route.fulfill({ json: summary }),
  )
  for (const kind of ['lyrics', 'covers']) {
    await page.route('**/api/audit/missing-' + kind + '/progress', (route) =>
      route.fulfill({ json: { is_running: false, total: 0, current: 0, found: 0, failed: 0 } }))
  }
  await page.route(/\/api\/audit\/censorship(?:\?|$)/, (route) =>
    route.fulfill({ json: { runs: [], providers: ['local'], quota: [], active: false, daily_audio_seconds: 0 } }))
})

test('eight metrics navigate to lists and duplicate resolution keeps an explicit file', async ({
  page,
}) => {
  let resolution: unknown = null
  let reviewRequired = true
  let resolved = false
  await page.route('**/api/audit/summary', (route) => route.fulfill({ json: { ...summary, duplicates_count: resolved ? 0 : 1, total_tracks: resolved ? 19 : 20 } }))
  await page.route('**/api/audit/duplicates', (route) =>
    route.fulfill({
      json: {
        groups: resolved ? [] : [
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
        total_duplicate_files: resolved ? 0 : 1,
      },
    }),
  )
  await page.route('**/api/audit/duplicates/resolve', (route) => {
    resolution = route.request().postDataJSON()
    if (!reviewRequired) resolved = true
    return route.fulfill({
      json: reviewRequired ? { success: false, review_groups: 1, deleted_count: 0, deleted_files: [], errors: ['permission denied'] } : {
        success: true,
        deleted_count: 1,
        deleted_files: ['Artist/Album/01 copy.mp3'],
        errors: [],
        warnings: ['MP3 differs'],
      },
    })
  })
  await page.goto('/audit')
  await expect(page.locator('.audit-metric')).toHaveCount(8)
  await expect(page.getByRole('link', { name: /Без обложек/ })).toContainText(
    '1',
  )
  await page.getByRole('link', { name: /Дубликаты/ }).click()
  await expect(page).toHaveURL(/\/audit\/duplicates$/)
  await expect(page.getByText('Artist — Track')).toBeVisible()
  await expect(
    page.getByRole('button', { name: 'Удалить выбранные дубликаты' }),
  ).toBeDisabled()
  await page.getByRole('radio', { name: 'Оставить Artist/Album/01.mp3', exact: true }).check()
  await expect(page.getByRole('button', { name: 'Удалить выбранные дубликаты' })).toBeDisabled()
  await page.getByRole('checkbox', { name: 'Удалить Artist/Album/01 copy.mp3', exact: true }).check()
  await expectNoAutomatedViolations(page)
  await page.getByRole('button', { name: 'Удалить выбранные дубликаты' }).click()
  await settleConfirmation(page, false)
  expect(resolution).toBeNull()
  await page.getByRole('button', { name: 'Удалить выбранные дубликаты' }).click()
  await expect(page.getByRole('dialog')).toContainText('Оставить:')
  await expect(page.getByRole('dialog')).toContainText('Удалить (1):')
  await expect(page.getByRole('dialog')).toContainText('01 copy.mp3')
  await settleConfirmation(page, true)
  await expect
    .poll(() => resolution)
    .toMatchObject({
      group_key: 'group-1',
      keep_path: 'Artist/Album/01.mp3',
      paths_to_delete: ['Artist/Album/01 copy.mp3'],
    })
  await expect(page.getByRole('status')).toContainText('Удаление не завершено. Удалено файлов: 0.')
  await expect(page.getByRole('status')).toContainText('permission denied')
  await expect(page.getByRole('button', { name: 'Удалить выбранные дубликаты' })).toBeEnabled()
  reviewRequired = false
  await page.getByRole('button', { name: 'Удалить выбранные дубликаты' }).click()
  await settleConfirmation(page, true)
  await expect(page.getByRole('status')).toContainText('Удалено файлов: 1.')
  await expect(page.getByRole('status')).toContainText('MP3 differs')
  await expect(page.getByText('Дубликатов нет.')).toBeVisible()
  await expect(page.getByRole('link', { name: /Дубликаты/ })).toContainText('0')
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
        deezer_album_id: '44',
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
  await page.goto('/audit/albums')
  await page.getByRole('button', { name: 'Сверить с каталогом' }).click()
  await page.getByRole('button', { name: /Поставить недостающие позиции/ }).click()
  await settleConfirmation(page, true)
  await expect
    .poll(() => download)
    .toMatchObject({
      path: 'Artist/Album %25',
      deezer_album_id: '44',
      positions: [
        { disc_number: 1, track_number: 3, deezer_id: '3' },
        { disc_number: 1, track_number: 7, deezer_id: '7' },
      ],
    })
})

test('censorship shows evidence and saves decision through separate endpoint', async ({
  page,
}) => {
  test.setTimeout(90_000)
  let decision: unknown = null
  let storedDecision = 'cleared'
  let storedNote = ''
  let decisionVerified = false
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
                { start: 5, end: 8, kind: 'possible_beep', origin: 'reference_comparison', reference: 'Artist/Reference.mp3' },
                { start: 1, end: 2, kind: 'possible_word_change', origin: 'transcript' },
              ],
            },
            previous_decision: { run_id: 'prior', decision: 'uncertain', decided_at: '2026-12-01' },
            manual_decision: storedDecision,
            manual_note: storedNote,
            decision_verified: decisionVerified,
          },
        ],
      },
    }),
  )
  await page.route('**/api/audit/censorship-items/12/decision', (route) => {
    decision = route.request().postDataJSON()
    const body = decision as { decision: string; note: string }
    storedDecision = body.decision
    storedNote = body.note
    decisionVerified = Boolean(storedDecision)
    return route.fulfill({ json: { ok: true } })
  })
  await page.goto('/audit/censorship')
  await expect(page.getByText('Подозрение').first()).toBeVisible()
  await expect(page.getByText('Не весь трек')).toBeVisible()
  await expect(page.getByText('Сохранённое решение устарело', { exact: false })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Слушать эталон 1' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Слушать эталон 2' })).toHaveCount(0)
  await expect(page.getByText('Предыдущее решение:', { exact: false })).toBeVisible()
  await expect(page.getByLabel('Эталон Artist/Track.mp3')).toHaveAttribute('src', '/api/audit/censorship-items/12/audio?reference=true&expected_audio_hash=reference-hash')
  const targetAudio = page.getByLabel('Фрагмент Artist/Track.mp3')
  const referenceAudio = page.getByLabel('Эталон Artist/Track.mp3')
  await expectNoAutomatedViolations(page)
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
  expect(audioRequests.has('?expected_audio_hash=hash')).toBe(true)
  expect(audioRequests.has('?reference=true&expected_audio_hash=reference-hash')).toBe(true)
  // Replay the already loaded target and verify its end boundary as well.
  await page.getByRole('button', { name: 'Слушать фрагмент 1' }).click()
  await expect.poll(() => targetAudio.evaluate((audio) => audio.paused)).toBe(false)
  await expect.poll(() => targetAudio.evaluate((audio) => audio.paused)).toBe(true)
  const targetEnd = await targetAudio.evaluate((audio) => audio.currentTime)
  expect(targetEnd).toBeGreaterThanOrEqual(8)
  expect(targetEnd).toBeLessThan(9)
  for (const width of [320, 360, 390, 412, 430, 480, 630, 768, 1024, 1440, 1920]) {
    await page.setViewportSize({ width, height: 900 })
    expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth), 'censorship width ' + width).toBe(0)
    await expect(referenceAudio).toBeVisible()
    await expectControlsFit(page.locator('main'), 'censorship ' + width)
    await expectActionReachable(page.getByRole('button', { name: 'Слушать фрагмент 1' }))
  }
  await page
    .getByRole('combobox', { name: 'Решение' })
    .selectOption('uncertain')
  await page
    .getByRole('textbox', { name: 'Примечание' })
    .fill('Слушал фрагмент')
  await page.getByRole('button', { name: 'Сохранить решение' }).click()
  await expect
    .poll(() => decision)
    .toMatchObject({ decision: 'uncertain', note: 'Слушал фрагмент', expected_audio_hash: 'hash', expected_reference_hash: 'reference-hash' })
  await expect(page.getByText('Ручное решение подтверждено для текущего аудио.')).toBeVisible()
  await page.reload()
  await expect(page.getByRole('combobox', { name: 'Решение' })).toHaveValue('uncertain')
  await page.getByLabel('Фрагмент Artist/Track.mp3').evaluate((audio) => audio.dispatchEvent(new Event('error')))
  await expect(page.getByRole('button', { name: 'Сохранить решение' })).toBeDisabled()
  await expect(page.getByRole('alert').filter({ hasText: 'Проверенная аудиозапись недоступна' })).toBeVisible()
  await expectNoAutomatedViolations(page)
  await page.getByRole('combobox', { name: 'Решение' }).selectOption('')
  await page.getByRole('button', { name: 'Сохранить решение' }).click()
  await expect.poll(() => decision).toMatchObject({ decision: '', note: 'Слушал фрагмент' })
  await expect(page.getByText('Ручное решение подтверждено для текущего аудио.')).toHaveCount(0)
})

test('searches audit index and applies only a confirmed catalog tag match', async ({ page }) => {
  let applied: unknown = null
  let issueVersion = 'old-version'
  await page.route('**/api/audit/search?*', (route) => route.fulfill({ json: { tracks: [{ id: 1, title: 'Local', artist: 'Artist', path: 'Artist/Local.mp3' }], albums: [], artists: [] } }))
  await page.route('**/api/audit/tag-issues?*', (route) => route.fulfill({ json: { issues: [{ id: 1, tag_version: issueVersion, file_path: 'Artist/Local.mp3', title: 'Local', artist: 'Artist', album: 'Album', year: 2020, track_number: 1, duration: 200, issues: ['Название отличается'], severity: 'review_needed', proposed: { title: 'Local', artist: 'Artist', artists: ['Artist'], album: 'Album', year: 2020 } }], total_count: 1 } }))
  await page.route('**/api/audit/tag-issues/catalog-match?*', (route) => route.fulfill({ json: { tag_version: 'catalog-version', current: {}, matches: [{ source: 'deezer', title: 'Catalog', artist: 'Artist', artists: ['Artist'], album: 'Album', year: 2020, track_number: 1, duration: 200, cover_url: '', match_score: 91 }] } }))
  await page.route('**/api/audit/tag-issues/apply-catalog', (route) => { applied = route.request().postDataJSON(); return route.fulfill({ json: { success: true } }) })
  await page.goto('/audit')
  await page.getByRole('textbox', { name: 'Поиск по индексу аудита' }).fill('Local')
  await page.getByRole('button', { name: 'Найти', exact: true }).click()
  await expect(page.getByText('Artist — Local')).toBeVisible()
  await page.getByRole('combobox', { name: 'Категория' }).selectOption('tags')
  await expect(page.getByRole('button', { name: 'Применить предложение' })).toHaveCount(0)
  await page.getByRole('button', { name: 'Сравнить с каталогом' }).click()
  await expect(page.getByText('совпадение 91%')).toBeVisible()
  expect(applied).toBeNull()
  await expect(page.getByRole('button', { name: 'Применить это совпадение' })).toBeDisabled()
  issueVersion = 'catalog-version'
  await page.getByRole('button', { name: 'Обновить список' }).click()
  await expect(page.getByRole('button', { name: 'Применить это совпадение' })).toBeEnabled()
  await page.getByRole('button', { name: 'Применить это совпадение' }).click()
  await settleConfirmation(page, true)
  await expect.poll(() => applied).toMatchObject({ path: 'Artist/Local.mp3', title: 'Catalog', artist: 'Artist', expected_version: 'catalog-version' })
})

test('audit has no horizontal overflow at target widths', async ({
  page,
}, testInfo) => {
  await page.goto('/audit')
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


test('album pagination and unsuccessful fresh match cannot queue stale positions', async ({ page }) => {
  let requested = 0
  let queueRequests = 0
  let total = 51
  await page.route('**/api/audit/summary', (route) =>
    route.fulfill({ json: { ...summary, incomplete_albums_count: total } }))
  await page.route('**/api/audit/incomplete-albums?*', (route) => {
    const params = new URL(route.request().url()).searchParams
    requested = Number(params.get('offset'))
    expect(params.get('limit')).toBe('50')
    return route.fulfill({ json: {
      albums: [{ path: 'Artist/Album ' + requested, album: 'Album ' + requested,
        artist: 'Artist', is_catalog_matched: true, present_count: 2, expected_count: 3,
        missing_tracks: [{ track_number: 3, disc_number: 1, deezer_id: '3', title: 'Old', artist: 'Artist', duration: 200 }] }],
      total_incomplete_albums: total, total_missing_tracks: 1,
    } })
  })
  await page.route('**/api/audit/incomplete-albums/catalog-match?*', (route) =>
    route.fulfill({ json: { path: 'Artist/Album 50', album: 'Album 50',
      is_catalog_matched: false, completeness: 'unknown', missing_tracks: [], all_tracks: [],
      present_count: 2, expected_count: 0 } }))
  await page.route('**/api/audit/incomplete-albums/download-missing', (route) => {
    queueRequests++
    return route.fulfill({ json: [] })
  })
  await page.goto('/audit/albums')
  await expect(page.getByRole('link', { name: /Неполные релизы/ })).toContainText('51')
  await expect(page.getByText('51 альбомов · недостающих на странице: 1')).toBeVisible()
  await page.getByRole('button', { name: 'Далее', exact: true }).click()
  await expect.poll(() => requested).toBe(50)
  await expect(page.getByText('Album 50', { exact: true })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Далее', exact: true })).toBeDisabled()
  await page.getByRole('button', { name: 'Сверить с каталогом' }).click()
  await expect(page.getByText('Подтверждённых отсутствующих позиций пока нет.')).toBeVisible()
  await expect(page.getByRole('button', { name: /Поставить недостающие позиции/ })).toHaveCount(0)
  expect(queueRequests).toBe(0)
  total = 49
  await page.getByRole('button', { name: 'Обновить индекс' }).click()
  await expect.poll(() => requested).toBe(0)
  await expect(page.getByText('Album 0', { exact: true })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Далее', exact: true })).toBeDisabled()
})

test('paths show loading and partial errors, update global count, and require confirmation', async ({ page }) => {
  const paths = ['Artist/one.mp3', 'Artist/two.mp3']
  const actions: unknown[] = []
  let releaseList = () => {}
  const gate = new Promise<void>((resolve) => { releaseList = resolve })
  let listRequests = 0
  await page.route('**/api/audit/summary', (route) =>
    route.fulfill({ json: { ...summary, invalid_paths_count: paths.length } }))
  await page.route('**/api/audit/invalid-paths', async (route) => {
    listRequests++
    // A remount or refetch can replace the initial request. Keep every
    // response gated until the pending UI has actually been observed.
    await gate
    return route.fulfill({ json: paths.map((path) => ({ path, reason: 'Название', suggested_path: 'Fixed/' + path })) })
  })
  await page.route('**/api/audit/fix-path', (route) => {
    actions.push(route.request().postDataJSON())
    paths.shift()
    return route.fulfill({ json: { success: true } })
  })
  await page.route('**/api/audit/fix-all-paths', (route) => {
    actions.push('batch')
    return route.fulfill({ json: { success: false, fixed_count: 0, errors: ['Конфликт пути'] } })
  })
  try {
    await page.goto('/audit/paths')
    await expect.poll(() => listRequests).toBeGreaterThan(0)
    await expect(page.locator('.audit-category')).toHaveAttribute('aria-busy', 'true')
    await expect(page.getByText('Загружаем список проблем…')).toBeVisible()
  } finally {
    releaseList()
  }
  await expect(page.locator('.audit-category')).toHaveAttribute('aria-busy', 'false')
  await expect(page.getByRole('link', { name: /Некорректные пути/ })).toContainText('2')
  await page.getByRole('button', { name: 'Исправить', exact: true }).first().click()
  await settleConfirmation(page, false)
  expect(actions).toEqual([])
  await page.getByRole('button', { name: 'Исправить', exact: true }).first().click()
  await settleConfirmation(page, true)
  await expect.poll(() => actions).toEqual([{ path: 'Artist/one.mp3', overwrite: false }])
  await expect(page.getByRole('link', { name: /Некорректные пути/ })).toContainText('1')
  await expect(page.getByText('Artist/one.mp3', { exact: true })).toHaveCount(0)
  await page.getByRole('button', { name: 'Исправить все' }).click()
  await settleConfirmation(page, true)
  const category = page.locator('.audit-category')
  await expect(category).toHaveAttribute('aria-busy', 'false')
  const result = category.locator('.audit-message')
  await expect(result).toHaveAttribute('role', 'status')
  await expect(result).toContainText(/частично выполнено.*Конфликт пути/)
  await expectNoAutomatedViolations(page)
  expect(actions).toEqual([{ path: 'Artist/one.mp3', overwrite: false }, 'batch'])
})

test('audit list exposes HTTP 500 as an alert and recovers after reload', async ({ page }) => {
  let failing = true
  await page.route('**/api/audit/invalid-paths', (route) => failing
    ? route.fulfill({ status: 500, json: { error: 'Ошибка чтения путей' } })
    : route.fulfill({ json: [{ path: 'Artist/Track.mp3', reason: 'Название', suggested_path: 'Fixed/Track.mp3' }] }))
  await page.goto('/audit/paths')
  await expect(page.getByRole('alert').filter({ hasText: 'Ошибка чтения путей' })).toBeVisible()
  await expectNoAutomatedViolations(page)
  failing = false
  await page.reload()
  await expect(page.getByText('Artist/Track.mp3', { exact: true })).toBeVisible()
  await expect(page.getByRole('alert').filter({ hasText: 'Ошибка чтения путей' })).toHaveCount(0)
  await expectNoAutomatedViolations(page)
})

test('individual genre mutation targets one assignment and rejects stale selections', async ({ page }) => {
  const path = 'Artist/Track.mp3'
  const requests: string[][] = []
  let stale = false
  await page.route('**/api/audit/non-en-genres', (route) =>
    route.fulfill({ json: [{ path, current_genre: 'Рок', canonical_genre: 'Rock', is_auto_fixed: false }] }))
  await page.route('**/api/audit/retag-genres?*', (route) => {
    const params = new URL(route.request().url()).searchParams
    requests.push([params.get('path') ?? '', params.get('current_genre') ?? ''])
    expect(route.request().postDataJSON()).toEqual({})
    return stale
      ? route.fulfill({ status: 409, json: { error: 'Запись жанра изменилась' } })
      : route.fulfill({ json: { success: true, updated_count: 1, total_checked: 1, errors: [] } })
  })
  await page.goto('/audit/genres')
  await expect(page.getByText('Рок → Rock')).toBeVisible()
  await page.getByRole('button', { name: 'Исправить жанр' }).click()
  await settleConfirmation(page, false)
  expect(requests).toEqual([])
  await page.getByRole('button', { name: 'Исправить жанр' }).click()
  await settleConfirmation(page, true)
  await expect.poll(() => requests).toEqual([[path, 'Рок']])
  await expect(page.getByRole('button', { name: 'Исправить жанр' })).toBeEnabled()
  stale = true
  await page.getByRole('button', { name: 'Исправить жанр' }).click()
  await settleConfirmation(page, true)
  await expect(page.getByRole('status').filter({ hasText: /Запись жанра изменилась/ })).toBeVisible()
  await expectNoAutomatedViolations(page)
  expect(requests).toHaveLength(2)
})

for (const kind of ['lyrics', 'covers'] as const) {
  test(kind + ' progress survives a temporary error and refreshes the summary on completion', async ({ page }) => {
    const isLyrics = kind === 'lyrics'
    const list = isLyrics ? 'missing-lyrics' : 'missing-covers'
    const start = isLyrics ? 'fetch-all' : 'backfill-all'
    let started = false
    let completed = false
    let progressCalls = 0
    const state = (is_running: boolean, current: number) => ({ is_running, total: 2, current, found: current, failed: 0 })
    await page.route('**/api/audit/summary', (route) =>
      route.fulfill({ json: { ...summary, [isLyrics ? 'missing_lyrics_count' : 'missing_covers_count']: completed ? 0 : 2 } }))
    await page.route('**/api/audit/' + list + '?*', (route) => {
      expect(new URL(route.request().url()).searchParams.get('limit')).toBe('200')
      return route.fulfill({ json: completed ? [] : [{ path: 'Artist/Album' + (isLyrics ? '/Track.mp3' : ''), artist: 'Artist', title: 'Track', album: 'Album', track_count: 2 }] })
    })
    await page.route('**/api/audit/' + list + '/progress', (route) => {
      if (!started) return route.fulfill({ json: state(false, 0) })
      progressCalls++
      if (progressCalls === 1) return route.fulfill({ json: state(true, 1) })
      if (progressCalls === 2) return route.fulfill({ status: 500, json: { error: 'Временная ошибка' } })
      completed = true
      return route.fulfill({ json: state(false, 2) })
    })
    await page.route('**/api/audit/' + list + '/' + start, (route) => {
      started = true
      return route.fulfill({ json: state(true, 0) })
    })
    await page.goto('/audit/' + kind)
    const button = page.getByRole('button', { name: isLyrics ? 'Найти тексты' : 'Найти все', exact: true })
    await expect(button).toBeEnabled()
    await button.click()
    await settleConfirmation(page, true)
    await expect(page.locator('.audit-progress').getByRole('progressbar')).toHaveAccessibleName(/.+/)
    await expect(page.locator('.audit-progress').getByRole('progressbar')).toBeVisible()
    await expect(button).toBeDisabled()
    await expect(page.getByText('Временная ошибка', { exact: true })).toBeVisible({ timeout: 10000 })
    await expect(page.getByText(/Повторяем запрос/)).toBeVisible()
    await expect(button).toBeDisabled()
    await page.getByRole('link', { name: 'Медиатека', exact: true }).first().click()
    await expect(page).toHaveURL(/\/library$/)
    await expect.poll(() => completed, { timeout: 10000 }).toBe(true)
    await page.getByRole('link', { name: 'Аудит', exact: true }).first().click()
    await expect(page).toHaveURL(/\/audit$/)
    await expect(page.getByRole('link', { name: isLyrics ? /Без текстов/ : /Без обложек/ }).locator('strong')).toHaveText('0', { timeout: 10000 })
    await page.getByRole('combobox', { name: 'Категория', exact: true }).selectOption(kind)
    await expect(page.locator('.audit-progress progress')).toHaveCount(0)
    await expect(page.getByText(isLyrics ? 'Треков без текста нет.' : 'Альбомов без обложки нет.')).toBeVisible()
    expect(progressCalls).toBeGreaterThanOrEqual(3)
  })
}

test('artist conflicts and maintenance require explicit choice and confirmation', async ({ page }) => {
  const path = 'Artist/Track.mp3'
  let selected: unknown = null
  const actions: string[] = []
  await page.route('**/files/audit/artist-conflicts', (route) => route.fulfill({ json: [{
    path, name: 'Artist', album_artist: true, choices: [{ id: 1, name: 'First' }, { id: 2, name: 'Second' }],
  }] }))
  await page.route('**/files/audit/artist-conflicts/resolve', (route) => {
    selected = route.request().postDataJSON()
    return route.fulfill({ json: { success: true } })
  })
  for (const action of ['reorganize', 'normalize-navidrome']) {
    await page.route('**/api/audit/' + action, (route) => {
      actions.push(action)
      return route.fulfill({ json: { success: true } })
    })
  }
  await page.goto('/audit/artists')
  const apply = page.getByRole('button', { name: 'Применить', exact: true })
  await expect(apply).toBeDisabled()
  await page.getByLabel('Выбор исполнителя для ' + path).selectOption('2')
  await apply.click()
  await settleConfirmation(page, false)
  expect(selected).toBeNull()
  await apply.click()
  await settleConfirmation(page, true)
  await expect.poll(() => selected).toEqual({ path, album_artist: true, artist_id: 2 })
  const categoryFilter = page.getByRole('combobox', { name: 'Категория', exact: true })
  await expect(categoryFilter).toHaveCount(1)
  await categoryFilter.selectOption('maintenance')
  await expect(page).toHaveURL(/\/audit\/maintenance$/)
  for (const name of ['Реорганизовать', 'Нормализовать']) {
    const button = page.getByRole('button', { name, exact: true })
    const before = actions.length
    await button.click()
    await settleConfirmation(page, false)
    expect(actions).toHaveLength(before)
    await button.click()
    await settleConfirmation(page, true)
    await expect.poll(() => actions.length).toBe(before + 1)
    await expect(button).toBeEnabled()
  }
  expect(actions).toEqual(['reorganize', 'normalize-navidrome'])
})

test('scan button remains busy until refresh and summary finish', async ({ page }) => {
  let release = () => {}
  const gate = new Promise<void>((resolve) => { release = resolve })
  let done = false
  await page.route('**/api/audit/summary', (route) =>
    route.fulfill({ json: { ...summary, total_tracks: done ? 21 : 20 } }))
  await page.route('**/api/audit/refresh', async (route) => {
    await gate
    done = true
    return route.fulfill({ json: { ...summary, total_tracks: 21 } })
  })
  await page.goto('/audit')
  await page.getByRole('button', { name: 'Обновить индекс' }).click()
  await expect(page.getByRole('button', { name: 'Сканирование…' })).toBeDisabled()
  release()
  await expect(page.getByRole('link', { name: /Треков/ }).first().locator('strong')).toHaveText('21')
  await expect(page.getByRole('button', { name: 'Обновить индекс' })).toBeEnabled()
})


test('safe individual and batch tag fixes preserve confirmation and update totals', async ({ page }) => {
  const calls: unknown[] = []
  const makeIssue = (path: string, title: string) => ({
    id: 1, file_path: path, title, artist: 'Artist', album: 'Album', year: 2020,
    track_number: 1, duration: 200, issues: ['Лишние слова в названии'],
    severity: 'safe_autofix', tag_version: 'tag-version', proposed: { title: 'Clean', artist: 'Artist',
      artists: ['Artist'], album: 'Album', year: 2020 },
  })
  let issues = [makeIssue('Artist/one.mp3', 'One'), makeIssue('Artist/two.mp3', 'Two')]
  await page.route('**/api/audit/summary', (route) =>
    route.fulfill({ json: { ...summary, tag_issues_count: issues.length } }))
  await page.route('**/api/audit/tag-issues?*', (route) =>
    route.fulfill({ json: { issues, total_count: issues.length } }))
  await page.route('**/api/audit/tag-issues/fix', (route) => {
    calls.push(route.request().postDataJSON())
    issues = issues.slice(1)
    return route.fulfill({ json: { success: true } })
  })
  await page.route('**/api/audit/tag-issues/fix-safe', (route) => {
    calls.push('batch')
    issues = []
    return route.fulfill({ json: { success: true, fixed_count: 1, total_found: 1, errors: [] } })
  })
  await page.goto('/audit/tags')
  await expect(page.locator('.audit-safe')).toHaveCount(2)
  await page.getByRole('button', { name: 'Применить предложение' }).first().click()
  await settleConfirmation(page, false)
  expect(calls).toEqual([])
  await page.getByRole('button', { name: 'Применить предложение' }).first().click()
  await settleConfirmation(page, true)
  await expect(page.getByRole('link', { name: /Теги/ }).locator('strong')).toHaveText('1')
  expect(calls[0]).toMatchObject({ path: 'Artist/one.mp3', title: 'Clean' })
  await expect(page.getByRole('button', { name: 'Исправить безопасные' })).toBeEnabled()
  await page.getByRole('button', { name: 'Исправить безопасные' }).click()
  await settleConfirmation(page, true)
  await expect(page.getByRole('link', { name: /Теги/ }).locator('strong')).toHaveText('0')
  await expect(page.getByText('Проблем с тегами нет.')).toBeVisible()
  expect(calls).toHaveLength(2)
})


const auditWidths = [320, 360, 390, 412, 430, 480, 630, 768, 1024, 1440, 1920]
const longAuditPath = 'Artist/' + 'Очень длинное название альбома '.repeat(5) + '/01. ' + 'ДлинноеНазвание'.repeat(10) + '.mp3'
const categoryFixtures = [
  { id: 'duplicates', endpoint: '**/api/audit/duplicates', json: {
      groups: [{ key: 'long', title: 'Track', artist: 'Artist', album_dir: 'Album',
        tracks: [{ path: longAuditPath, bitrate: 320 }, { path: longAuditPath + '.copy.mp3', bitrate: 128 }] }],
      total_duplicate_files: 1 }, heading: 'Кандидаты в дубликаты' },
  { id: 'paths', endpoint: '**/api/audit/invalid-paths',
    json: [{ path: longAuditPath, suggested_path: longAuditPath + '.fixed', reason: 'Название' }], heading: 'Неканонические пути' },
  { id: 'lyrics', endpoint: '**/api/audit/missing-lyrics?*',
    json: [{ path: longAuditPath, title: 'Track', artist: 'Artist', album: 'Album' }], heading: 'Треки без текста' },
  { id: 'covers', endpoint: '**/api/audit/missing-covers?*',
    json: [{ path: longAuditPath, artist: 'Artist', album: 'Album', track_count: 2 }], heading: 'Альбомы без обложки' },
  { id: 'albums', endpoint: '**/api/audit/incomplete-albums?*',
    json: { albums: [{ path: longAuditPath, artist: 'Artist', album: 'Album', present_count: 1, expected_count: 2 }],
      total_incomplete_albums: 1, total_missing_tracks: 1 }, heading: 'Неполные релизы' },
  { id: 'genres', endpoint: '**/api/audit/non-en-genres',
    json: [{ path: longAuditPath, current_genre: 'Рок', canonical_genre: 'Rock' }], heading: 'Неанглийские жанры' },
  { id: 'tags', endpoint: '**/api/audit/tag-issues?*',
    json: { issues: [{ id: 1, file_path: longAuditPath, title: 'Track', artist: 'Artist', album: 'Album',
      issues: ['Проверка'], severity: 'safe_autofix', tag_version: 'fixture-version', proposed: { title: 'Track', artist: 'Artist', album: 'Album' } }],
      total_count: 1, safe_count: 1 }, heading: 'Проблемы тегов' },
  { id: 'artists', endpoint: '**/files/audit/artist-conflicts',
    json: [{ path: longAuditPath, name: 'Artist', album_artist: false,
      choices: [{ id: 1, name: 'Artist' + 'LongName'.repeat(15) }] }], heading: 'Конфликты исполнителей' },
  { id: 'maintenance', endpoint: '', json: null, heading: 'Обслуживание медиатеки' },
]

for (const fixture of categoryFixtures) {
  test('audit category ' + fixture.id + ' fits all target widths', async ({ page }) => {
    test.setTimeout(90_000)
    if (fixture.endpoint) await page.route(fixture.endpoint, (route) => route.fulfill({ json: fixture.json }))
    for (const kind of ['lyrics', 'covers']) {
      await page.route('**/api/audit/missing-' + kind + '/progress', (route) =>
        route.fulfill({ json: { is_running: false, total: 0, current: 0, found: 0, failed: 0 } }))
    }
    await page.goto('/audit/' + fixture.id)
    await expect(page.getByRole('heading', { name: fixture.heading, exact: true })).toBeVisible()
    if (fixture.id !== 'maintenance') await expect(page.locator('.audit-row').first()).toBeVisible()
    const category = page.locator('.audit-category')
    // These destructive actions must stay disabled until a choice is made.
    // Exercise that prerequisite at each viewport, not a permanently disabled button.
    for (const width of auditWidths) {
      await page.setViewportSize({ width, height: 900 })
      const overflow = await page.evaluate(() => {
        const category = document.querySelector('.audit-category')
        return [document.documentElement.scrollWidth - document.documentElement.clientWidth,
          category ? category.scrollWidth - category.clientWidth : 0]
      })
      expect(overflow, fixture.id + ' width ' + width).toEqual([0, 0])
      await expectControlsFit(category, fixture.id + ' ' + width)
      if (fixture.id === 'duplicates') {
        const action = category.getByRole('button', { name: 'Удалить выбранные дубликаты' })
        const choices = category.getByRole('radio')
        if (width === auditWidths[0]) await expect(action).toBeDisabled()
        const keepIndex = auditWidths.indexOf(width) % 2
        await choices.nth(keepIndex).check()
        await category.getByRole('checkbox').nth(1 - keepIndex).check()
        await expectControlsFit(category, fixture.id + ' selected ' + width)
        await expectActionReachable(action)
      } else if (fixture.id === 'artists') {
        const action = category.getByRole('button', { name: 'Применить', exact: true })
        const choice = category.getByRole('combobox')
        await choice.selectOption('')
        await expect(action).toBeDisabled()
        await choice.selectOption('1')
        await expectControlsFit(category, fixture.id + ' selected ' + width)
        await expectActionReachable(action)
      } else {
        await expectActionReachable(category.locator('button:visible:enabled').first())
      }
    }
  })
}

test('genre batch is confirmed and summary follows server results', async ({ page }) => {
  let fixed = false
  let calls = 0
  await page.route('**/api/audit/summary', (route) =>
    route.fulfill({ json: { ...summary, non_en_genres_count: fixed ? 0 : 2 } }))
  await page.route('**/api/audit/non-en-genres', (route) =>
    route.fulfill({ json: fixed ? [] : ['Рок', 'Поп'].map((current_genre, index) => ({
      path: 'Artist/Track.mp3', current_genre, canonical_genre: index ? 'Pop' : 'Rock',
    })) }))
  await page.route('**/api/audit/retag-genres', (route) => {
    calls++
    fixed = true
    return route.fulfill({ json: { success: true, updated_count: 2, total_checked: 2, errors: [] } })
  })
  await page.goto('/audit/genres')
  await expect(page.locator('.audit-row')).toHaveCount(2)
  const button = page.getByRole('button', { name: 'Нормализовать все' })
  await button.click()
  await settleConfirmation(page, false)
  expect(calls).toBe(0)
  await button.click()
  await settleConfirmation(page, true)
  await expect(page.getByRole('link', { name: /Жанры/ }).locator('strong')).toHaveText('0')
  await expect(page.getByText('Проблем с жанрами нет.')).toBeVisible()
  expect(calls).toBe(1)
})


test('pending mutation remains blocked across category navigation', async ({ page }) => {
  let release = () => {}
  const gate = new Promise<void>((resolve) => { release = resolve })
  let calls = 0
  let fixed = false
  await page.route('**/api/audit/summary', (route) =>
    route.fulfill({ json: { ...summary, invalid_paths_count: fixed ? 0 : 1 } }))
  await page.route('**/api/audit/invalid-paths', (route) =>
    route.fulfill({ json: fixed ? [] : [{ path: 'Artist/Track.mp3', reason: 'Название', suggested_path: 'Fixed/Track.mp3' }] }))
  await page.route('**/api/audit/fix-path', async (route) => {
    calls++
    await gate
    fixed = true
    return route.fulfill({ json: { success: true } })
  })
  await page.goto('/audit/paths')
  const button = page.getByRole('button', { name: 'Исправить', exact: true })
  await expect(button).toBeEnabled()
  await button.click()
  await settleConfirmation(page, true)
  await expect.poll(() => calls).toBe(1)
  const filter = page.getByRole('combobox', { name: 'Категория', exact: true })
  await filter.selectOption('maintenance')
  await expect(page.getByRole('button', { name: 'Реорганизовать' })).toBeDisabled()
  await filter.selectOption('paths')
  await expect(button).toBeDisabled()
  release()
  await expect(page.getByRole('link', { name: /Некорректные пути/ }).locator('strong')).toHaveText('0')
  await expect(button).toHaveCount(0)
  expect(calls).toBe(1)
})

test('global safe tag count enables correction beyond first page', async ({ page }) => {
  let called = false
  await page.route('**/api/audit/tag-issues?*', (route) =>
    route.fulfill({ json: { total_count: 201, safe_count: 1, issues: [{
      id: 1, file_path: 'Artist/Track.mp3', title: 'Track', artist: 'Artist', album: 'Album',
      severity: 'info', issues: ['missing_year'],
    }] } }))
  await page.route('**/api/audit/tag-issues/fix-safe', (route) => {
    called = true
    return route.fulfill({ json: { success: true, fixed_count: 1, total_found: 1, errors: [] } })
  })
  await page.goto('/audit/tags')
  const button = page.getByRole('button', { name: 'Исправить безопасные' })
  await expect(button).toBeEnabled()
  await button.click()
  await settleConfirmation(page, true)
  await expect.poll(() => called).toBe(true)
})

test('censorship run controls recover across category navigation and reload', async ({ page }) => {
  let state = 'queued'
  const controls: string[] = []
  const active = () => ['queued', 'running', 'paused', 'waiting'].includes(state)
  await page.route(/\/api\/audit\/censorship(?:\?|$)/, (route) => route.fulfill({
    json: {
      runs: [{ id: 'lifecycle-run', state, total: 3, done: 1, errors: 1, created_at: '2026-12-10' }],
      providers: ['local'], daily_audio_seconds: 0, quota: [], active: active(), next_cursor: '',
    },
  }))
  await page.route('**/api/audit/censorship/lifecycle-run/items?*', (route) =>
    route.fulfill({ json: { items: [] } }))
  await page.route(/\/api\/audit\/censorship\/lifecycle-run\/(pause|resume|cancel|retry)$/, (route) => {
    const action = new URL(route.request().url()).pathname.split('/').pop()!
    controls.push(action)
    const transitions: Record<string, string> = { pause: 'paused', resume: 'running', cancel: 'cancelled', retry: 'queued' }
    state = transitions[action]!
    return route.fulfill({ json: { ok: true } })
  })
  await page.goto('/audit/censorship')
  const pause = page.getByRole('button', { name: 'Пауза', exact: true })
  const resume = page.getByRole('button', { name: 'Продолжить', exact: true })
  const cancel = page.getByRole('button', { name: 'Отменить', exact: true })
  const retry = page.getByRole('button', { name: 'Повторить ошибки', exact: true })
  const run = page.getByRole('combobox', { name: 'Запуск' })
  await expect(run).toHaveValue('lifecycle-run')
  await expect(pause).toBeEnabled()
  await pause.click()
  await expect(resume).toBeEnabled()
  await expect(page.getByRole('status').filter({ hasText: 'Пауза: выполнено' })).toBeVisible()
  await page.getByRole('combobox', { name: 'Категория', exact: true }).selectOption('lyrics')
  await page.getByRole('combobox', { name: 'Категория', exact: true }).selectOption('censorship')
  await expect(resume).toBeEnabled()
  await page.reload()
  await expect(run).toHaveValue('lifecycle-run')
  await expect(resume).toBeEnabled()
  await resume.click()
  await expect(pause).toBeEnabled()
  await cancel.click()
  await settleConfirmation(page, false)
  expect(controls).toEqual(['pause', 'resume'])
  await cancel.click()
  await settleConfirmation(page, true)
  await expect(retry).toBeEnabled()
  await expect(cancel).toHaveCount(0)
  await retry.click()
  await expect(pause).toBeEnabled()
  await expect(cancel).toBeEnabled()
  await expect(retry).toHaveCount(0)
  expect(controls).toEqual(['pause', 'resume', 'cancel', 'retry'])
})

test('backfill resumes a partial import by audio identity without moving processed files twice', async ({ page }) => {
  const jobId = 'backfill-recovery'
  const album = 'Artist/Release'
  const identity2 = 'audio-sha256-v1:' + '2'.repeat(64)
  const identity3 = 'audio-sha256-v1:' + '3'.repeat(64)
  const local = { path: album + '/01.mp3', title: 'Local', artist: 'Artist', album: 'Release', disc_number: 1, track_number: 1, audio_identity: 'audio-sha256-v1:' + '1'.repeat(64) }
  const staged2Path = 'tmp_downloads/' + jobId + '/converted/02.mp3'
  const staged3Path = 'tmp_downloads/' + jobId + '/converted/03.mp3'
  const moved2Path = album + '/02.mp3'
  const moved3Path = album + '/03.mp3'
  const staged2 = { path: staged2Path, title: 'Downloaded 2', artist: 'Artist', album: 'Release', album_artist: 'Artist', disc_number: 1, track_number: 2, audio_identity: identity2 }
  const staged3 = { path: staged3Path, title: 'Downloaded 3', artist: 'Artist', album: 'Release', album_artist: 'Artist', disc_number: 1, track_number: 3, audio_identity: identity3 }
  let moved2 = { ...staged2, path: moved2Path, title: 'Original 2' }
  let moved3 = { ...staged3, path: moved3Path, title: 'Original 3' }
  let stagedTracks = [staged2, staged3]
  let importCalls = 0
  const importPaths: string[][] = []
  let saveCalls = 0
  let finishCalls = 0
  const job = {
    id: jobId,
    status: 'PARTIAL_READY',
    is_backfill: true,
    target_album_path: album,
    tracks: [
      { track_id: 'track-2', title: 'Downloaded 2', track_number: 2, disc_number: 1, converted_path: staged2Path, status: 'ready' },
      { track_id: 'track-3', title: 'Downloaded 3', track_number: 3, disc_number: 1, converted_path: staged3Path, status: 'ready' },
    ],
  }
  await page.route('**/api/auth/me', (route) => route.fulfill({ json: { authenticated: true, email: 'admin@example.test', login: 'admin@example.test', role: 'admin', user: { id: 'admin-test', email: 'admin@example.test', role: 'admin' } } }))
  await page.route('**/downloads/' + jobId, (route) => route.fulfill({ json: job }))
  await page.route('**/downloads/' + jobId + '/tracks', (route) => route.fulfill({
    json: { job_id: jobId, is_backfill: true, target_album_path: album, album: 'Release', album_artist: 'Artist',
      tracks: stagedTracks.map((track) => ({ ...track, track_id: track.track_number === 2 ? 'track-2' : 'track-3', converted_path: track.path, status: 'ready' })) },
  }))
  await page.route('**/api/audit/incomplete-albums/editor-data?*', (route) => route.fulfill({
    json: {
      album: {},
      tracks: [local, ...stagedTracks, ...(moved2.path === moved2Path && !stagedTracks.some((track) => track.audio_identity === identity2) ? [moved2] : []),
        ...(moved3.path === moved3Path && !stagedTracks.some((track) => track.audio_identity === identity3) ? [moved3] : [])],
      source_dir: album, job_ids: [jobId], cover_path: '', has_cover: false, missing_count: 2, backfilled_count: 0,
    },
  }))
  await page.route('**/tags/batch', async (route) => {
    importCalls++
    const body = route.request().postDataJSON() as { tracks: { path: string; title: string }[] }
    const paths = body.tracks.map((track) => track.path)
    importPaths.push(paths)
    if (importCalls === 1) {
      expect(paths).toEqual([staged2Path])
      expect(body.tracks).toMatchObject([{ title: 'Edited 2' }])
      moved2 = { ...staged2, path: moved2Path, title: 'Original 2' }
      stagedTracks = [staged3]
      // The first file was moved successfully, but its HTTP response was lost.
      await route.abort('failed')
      return
    }
    expect(paths).toEqual([staged3Path])
    moved3 = { ...staged3, path: moved3Path, title: 'Original 3' }
    stagedTracks = []
    return route.fulfill({
      json: { success: true, track_results: [{ source_path: staged3Path, destination_path: moved3Path, status: 'moved' }] },
    })
  })
  await page.route('**/tags/batch-edit', async (route) => {
    saveCalls++
    const body = route.request().postDataJSON() as { tracks: { path: string; title: string }[] }
    expect(body.tracks).toMatchObject([{ path: moved2Path, title: 'Edited 2' }])
    moved2 = { ...moved2, title: 'Edited 2' }
    return route.fulfill({ json: { success: true, track_results: [{ path: moved2Path, status: 'saved' }] } })
  })
  await page.route(new RegExp(`/downloads/${jobId}\\?imported=true$`), (route) => {
    finishCalls++
    return route.fulfill({ json: { status: 'deleted', job_id: jobId } })
  })

  await page.goto('/library/backfill?job=' + jobId)
  await expect(page.getByRole('heading', { name: 'Редактор полного релиза' })).toBeVisible()
  const staged2Row = page.locator('details').filter({ hasText: staged2Path })
  await staged2Row.locator('summary').click()
  await staged2Row.getByRole('checkbox').check()
  await staged2Row.getByRole('textbox', { name: 'Название', exact: true }).fill('Edited 2')
  await page.waitForFunction(({ jobId, identity }) => {
    const raw = localStorage.getItem('music-service:backfill-recovery:v1:' + jobId)
    if (!raw) return false
    const state = JSON.parse(raw)
    return state.identities?.includes(identity) && state.drafts?.[identity]?.title === 'Edited 2'
  }, { jobId, identity: identity2 })
  await page.getByRole('button', { name: 'Импортировать выбранные скачанные (1)' }).click()
  await settleConfirmation(page, true)
  await expect(page.getByRole('status').filter({ hasText: 'Импорт не завершён' })).toBeVisible()
  expect(importCalls).toBe(1)
  expect(finishCalls).toBe(0)

  page.once('dialog', (dialog) => dialog.accept())
  await page.reload()
  const moved2Row = page.locator('details').filter({ hasText: moved2Path })
  const staged3Row = page.locator('details').filter({ hasText: staged3Path })
  await expect(moved2Row).toBeVisible()
  await expect(staged3Row).toBeVisible()
  await moved2Row.locator('summary').click()
  await expect(moved2Row.getByRole('textbox', { name: 'Название', exact: true })).toHaveValue('Edited 2')
  await expect(page.getByRole('button', { name: 'Завершить дозагрузку' })).toHaveCount(0)

  await staged3Row.locator('summary').click()
  await staged3Row.getByRole('checkbox').check()
  await page.getByRole('button', { name: 'Импортировать выбранные скачанные (1)' }).click()
  await expect(page.getByRole('status').filter({ hasText: 'Сначала сохраните изменения уже перемещённых локальных дорожек' })).toBeVisible()
  expect(importCalls).toBe(1)

  await moved2Row.getByRole('checkbox').check()
  await page.getByRole('button', { name: 'Сохранить выбранные локальные (1)' }).click()
  await settleConfirmation(page, true)
  await expect.poll(() => saveCalls).toBe(1)
  await expect(moved2Row.getByRole('textbox', { name: 'Название', exact: true })).toHaveValue('Edited 2')

  await page.getByRole('button', { name: 'Импортировать выбранные скачанные (1)' }).click()
  await settleConfirmation(page, true)
  await expect.poll(() => importCalls).toBe(2)
  await expect.poll(() => finishCalls).toBe(1)
  expect(importPaths).toEqual([[staged2Path], [staged3Path]])
  await expect(page.getByRole('button', { name: 'Завершить дозагрузку' })).toHaveCount(0)
})
