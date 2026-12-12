import { expect, test } from '@playwright/test'

const permalink = 'https://soundcloud.com/artist/one'
const item = (id: string) => ({
  id, title: id === 'one' ? 'First Track' : 'Second Track', artist: 'Artist', uploader: 'Artist', verified: true,
  url: `https://soundcloud.com/artist/${id}`, duration: 123, track_count: 1,
})

test('searches, loads pages, opens details, keeps results on return, and queues once', async ({ page }) => {
  await page.route('**/api/auth/me', (route) => route.fulfill({ json: { authenticated: true, email: 'admin@example.test', login: 'admin@example.test', role: 'admin', user: { id: 'admin-test', email: 'admin@example.test', role: 'admin' } } }))
  let searchCalls = 0
  let queued = false
  await page.route((url) => url.pathname === '/downloads/soundcloud/search', (route) => {
    searchCalls += 1
    const url = new URL(route.request().url())
    const type = url.searchParams.get('type') || 'track'
    const offset = Number(url.searchParams.get(`${type}_offset`) || '0')
    return route.fulfill({ json: {
      query: 'Artist', groups: [{ type, items: type === 'track' ? [item(offset ? 'two' : 'one')] : [],
        next_offset: type === 'track' && !offset ? 1 : -1, next_token: '', error: '' }],
    } })
  })
  await page.route((url) => url.pathname === '/downloads', (route) => {
    if (route.request().resourceType() === 'document') return route.continue()
    if (route.request().method() === 'GET') return route.fulfill({ json: queued ? [{
      id: 'job-one', url: permalink, status: 'QUEUED', source: 'soundcloud', progress: 0,
      current_step: 'В очереди', total_tracks: 1, completed_tracks: 0, is_backfill: false,
      created_at: '2026-12-03T12:00:00Z', tracks: [],
    }] : [] })
    queued = true
    return route.fulfill({ json: {
      id: 'job-one', url: permalink, status: 'QUEUED', source: 'soundcloud', progress: 0,
      current_step: 'В очереди', total_tracks: 1, completed_tracks: 0, is_backfill: false,
      created_at: '2026-12-03T12:00:00Z', tracks: [],
    } })
  })
  await page.route('**/downloads/queue/summary', (route) => route.fulfill({ json: {
    active_jobs: 0, queued_jobs: queued ? 1 : 0, completed_jobs: 0, error_jobs: 0,
    total_tracks: queued ? 1 : 0, completed_tracks: 0, overall_progress: 0, is_paused: false,
  } }))
  await page.route('**/downloads/preflight', (route) => route.fulfill({ json: {
    preflight_id: 'pf-one', release: { title: 'First Track', artist: 'Artist', total_tracks: 1, is_playlist: false },
    tracks: [{ index: 0, title: 'First Track', artist: 'Artist', duration: 123, status: 'NEW', default_selected: true }],
    summary: { total_tracks: 1, new_tracks_count: 1, existing_high_quality_count: 0, upgrade_available_count: 0 },
  } }))
  await page.route('**/downloads/job-one', (route) => route.fulfill({ json: {
    id: 'job-one', url: permalink, status: 'QUEUED', source: 'soundcloud', progress: 0,
    current_step: 'В очереди', total_tracks: 1, completed_tracks: 0, is_backfill: false,
    created_at: '2026-12-03T12:00:00Z', tracks: [],
  } }))

  await page.goto('/soundcloud')
  await page.getByLabel('Поиск музыки').fill('Artist')
  await page.getByRole('button', { name: 'Найти' }).click()
  await expect(page.getByText('First Track').first()).toBeVisible()
  await page.getByRole('button', { name: 'Показать ещё треки' }).click()
  await expect(page.getByText('Second Track')).toBeVisible()
  const callsBeforeDetails = searchCalls
  await page.getByRole('link', { name: /First Track Artist/ }).click()
  await expect(page).toHaveURL(/\/soundcloud\/details/)
  await expect(page.getByRole('heading', { name: 'First Track' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Добавить в очередь' })).toBeEnabled()
  await page.setViewportSize({ width: 390, height: 900 })
  await page.screenshot({ path: test.info().outputPath('mobile-details.png'), fullPage: true })
  await page.getByRole('link', { name: 'К результатам поиска' }).click()
  await expect(page.getByText('Second Track')).toBeVisible()
  expect(searchCalls).toBe(callsBeforeDetails)

  for (const width of [320, 360, 390, 412, 430, 480, 630, 768, 1024, 1440, 1920]) {
    await page.setViewportSize({ width, height: 900 })
    const overflow = await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth)
    expect(overflow, `horizontal overflow at ${width}px`).toBe(false)
    if (width === 390 || width === 1920) {
      await page.screenshot({ path: test.info().outputPath(width === 390 ? 'mobile.png' : 'desktop.png'), fullPage: true })
    }
  }

  await page.getByRole('link', { name: /First Track Artist/ }).click()
  await expect(page.getByRole('button', { name: 'Добавить в очередь' })).toBeEnabled()
  await page.screenshot({ path: test.info().outputPath('desktop-details.png'), fullPage: true })
  await page.getByRole('button', { name: 'Добавить в очередь' }).click()
  await expect(page).toHaveURL('/downloads?job=job-one')
  await page.goto('/soundcloud?q=Artist&type=track')
  await expect(page.getByRole('link', { name: 'В очереди' })).toBeVisible()
  await page.reload()
  await expect(page.getByText('First Track').first()).toBeVisible()
  expect(searchCalls).toBeGreaterThan(callsBeforeDetails)
  await page.goto(`/soundcloud/details?url=${encodeURIComponent(permalink)}`)
  await expect(page.getByRole('heading', { name: 'First Track' })).toBeVisible()
  await expect(page.getByText('Этот результат уже есть в очереди.')).toBeVisible()
})

test('asks for login instead of leaving SoundCloud search loading', async ({ page }) => {
  await page.route('**/api/auth/me', (route) => route.fulfill({ json: { authenticated: false, login: '' } }))
  await page.goto('/soundcloud?q=Artist')
  await expect(page.getByRole('link', { name: 'Перейти ко входу' })).toBeVisible()
})

test('opens an existing queued result while SoundCloud preflight is unavailable', async ({ page }) => {
  await page.route('**/api/auth/me', (route) => route.fulfill({ json: { authenticated: true, email: 'admin@example.test', login: 'admin@example.test', role: 'admin', user: { id: 'admin-test', email: 'admin@example.test', role: 'admin' } } }))
  await page.route((url) => url.pathname === '/downloads', (route) => route.request().resourceType() === 'document' ? route.continue() : route.fulfill({ json: [{
    id: 'existing', url: permalink, status: 'READY', source: 'soundcloud', progress: 100,
    current_step: 'Готово', total_tracks: 1, completed_tracks: 1, is_backfill: false,
    created_at: '2026-12-03T12:00:00Z', tracks: [],
  }] }))
  await page.route('**/downloads/preflight', (route) => route.fulfill({ status: 502, json: { error: 'SoundCloud недоступен' } }))
  await page.goto(`/soundcloud/details?url=${encodeURIComponent(permalink)}`)
  await expect(page.getByRole('link', { name: /Открыть задачу/ })).toHaveAttribute('href', '/downloads?job=existing')
  await expect(page.getByRole('alert')).toContainText('SoundCloud недоступен')
})

test('refreshes an expired preflight before retrying the selected download', async ({ page }) => {
  await page.route('**/api/auth/me', (route) => route.fulfill({ json: { authenticated: true, email: 'admin@example.test', login: 'admin@example.test', role: 'admin', user: { id: 'admin-test', email: 'admin@example.test', role: 'admin' } } }))
  let firstPreflightID: string | undefined
  await page.route((url) => url.pathname === '/downloads', (route) => {
    if (route.request().resourceType() === 'document') return route.continue()
    if (route.request().method() === 'GET') return route.fulfill({ json: [] })
    const body = route.request().postDataJSON() as { preflight_id?: string }
    if (!firstPreflightID) {
      firstPreflightID = body.preflight_id
      return route.fulfill({ status: 409, json: { error: 'Срок проверки истёк' } })
    }
    expect(body.preflight_id).not.toBe(firstPreflightID)
    return route.fulfill({ json: {
      id: 'new-job', url: permalink, status: 'QUEUED', source: 'soundcloud', progress: 0,
      current_step: 'В очереди', total_tracks: 1, completed_tracks: 0, is_backfill: false,
      created_at: '2026-12-03T12:00:00Z', tracks: [],
    } })
  })
  let preflightCount = 0
  await page.route('**/downloads/preflight', (route) => {
    preflightCount += 1
    return route.fulfill({ json: {
      preflight_id: `pf-${preflightCount}`,
      release: { title: 'First Track', artist: 'Artist', total_tracks: 1, is_playlist: false },
      tracks: [{ index: 0, title: 'First Track', artist: 'Artist', duration: 123, status: 'NEW', default_selected: true }],
    } })
  })
  await page.goto(`/soundcloud/details?url=${encodeURIComponent(permalink)}`)
  await page.getByRole('button', { name: 'Добавить в очередь' }).click()
  await expect(page.getByRole('button', { name: 'Обновить предпросмотр и выбор' })).toBeVisible()
  await page.getByRole('button', { name: 'Обновить предпросмотр и выбор' }).click()
  await page.getByRole('button', { name: 'Добавить в очередь' }).click()
  await expect(page).toHaveURL('/downloads?job=new-job')
})


test('shows DRM extraction failures as a concise limitation with collapsed diagnostics', async ({ page }) => {
  await page.route('**/api/auth/me', (route) => route.fulfill({ json: { authenticated: true, email: 'admin@example.test', login: 'admin@example.test', role: 'admin', user: { id: 'admin-test', email: 'admin@example.test', role: 'admin' } } }))
  await page.route((url) => url.pathname === '/downloads', (route) =>
    route.request().resourceType() === 'document' ? route.continue() : route.fulfill({ json: [] }),
  )
  await page.route('**/downloads/preflight', (route) => route.fulfill({
    status: 400,
    json: { error: 'ошибка разрешения источника: yt-dlp extraction failed: exit status 1: ERROR: [soundcloud] 2412118806: This video is DRM protected (HTTP 400)' },
  }))

  await page.goto(`/soundcloud/details?url=${encodeURIComponent(permalink)}`)
  const alert = page.getByRole('alert')
  await expect(alert.locator('strong')).toHaveText('Запись защищена DRM')
  await expect(alert.locator('.sc-error-copy > p')).toContainText('SoundCloud пометил эту запись')
  const diagnostics = alert.locator('details')
  await expect(diagnostics.locator('pre')).toBeHidden()
  await diagnostics.locator('summary').click()
  await expect(diagnostics.locator('pre')).toContainText('yt-dlp')
})

test('replaces placeholder SoundCloud titles and unknown zero durations', async ({ page }) => {
  await page.route('**/api/auth/me', (route) => route.fulfill({ json: { authenticated: true, email: 'admin@example.test', login: 'admin@example.test', role: 'admin', user: { id: 'admin-test', email: 'admin@example.test', role: 'admin' } } }))
  await page.route((url) => url.pathname === '/downloads', (route) =>
    route.request().resourceType() === 'document' ? route.continue() : route.fulfill({ json: [] }),
  )
  await page.route('**/downloads/preflight', (route) => route.fulfill({ json: {
    preflight_id: 'pf-placeholders',
    release: { title: 'CEMETERY', artist: 'DJ DIRTY J', total_tracks: 3, is_playlist: false },
    tracks: [
      { index: 0, title: '.', artist: 'AI MUSIC PROJECT', duration: 0, status: 'NEW', default_selected: true },
      { index: 1, title: '  ', artist: 'DJ DIRTY J', duration: 0, status: 'NEW', default_selected: true },
      { index: 2, title: 'Known Track', artist: 'DJ DIRTY J', duration: 123, status: 'NEW', default_selected: true },
    ],
  } }))

  await page.goto(`/soundcloud/details?url=${encodeURIComponent(permalink)}`)
  await expect(page.getByText('Дорожка 1')).toBeVisible()
  await expect(page.getByText('Дорожка 2')).toBeVisible()
  await expect(page.getByText('Known Track')).toBeVisible()
  await expect(page.locator('.sc-track-list time')).toHaveText(['—', '—', '2:03'])
  await expect(page.locator('.sc-track-list')).not.toContainText('0:00')
})
