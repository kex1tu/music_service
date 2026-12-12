import { expect, test, type Page } from '@playwright/test'
import { expectDialogFocusTrap, expectNoAutomatedViolations } from './fixtures/accessibility'
import { expectControlsFit, expectActionReachable } from './fixtures/layout'

const release = (id: number, status = 'new') => ({
  id, title: 'Release ' + id, artist_name: 'Artist / % 1', clean_artist_name: 'artist', clean_title: 'release ' + id,
  release_type: 'album', release_date: '2026-12-01', year: 2026, cover_url: '', track_count: 2,
  source_url: 'https://www.deezer.com/album/' + id, status, is_radar: status === 'new',
  created_at: '2026-12-01T00:00:00Z', updated_at: '2026-12-01T00:00:00Z',
})
const artist = { id: 8, artist_id: 17, name: 'Artist / % 1', clean_name: 'artist', album_count: 3, track_count: 20, gap_count: 1,
  custom_search_alias: '', deezer_id: '', custom_deezer_id: '', inherited_deezer_id: '', musicbrainz_id: '', yandex_id: '', created_at: '', updated_at: '' }
const progress = (running: boolean) => ({ is_running: running, current_index: running ? 1 : 2,
  total_artists: 2, current_artist: 'Artist', started_at: '2026-12-01T00:00:00Z', new_releases_found: 2, last_error: '' })

async function mockRadar(page: Page) {
  const state = { releases: [release(1), release(2), release(3), release(4, 'ignored')], alias: '', customDeezer: '', customMB: '', customYandex: '', downloads: 0,
    failDownloadTransaction: false, failDownloadResponse: false, receipts: new Map<number, string>(), failScanResponse: false, scanRunning: false, progressCalls: 0, progressFailure: false, cancelCalls: 0, artistScans: 0,
    savedArtistId: 0, detailCalls: [] as number[], queued: [] as { id: string; url: string; status: string; is_backfill: boolean }[] }
  await page.route('**/api/auth/me', (route) => route.fulfill({ json: { authenticated: true, email: 'admin@example.test', login: 'admin@example.test', role: 'admin', user: { id: 'admin-test', email: 'admin@example.test', role: 'admin' } } }))
  await page.route('**/downloads', (route) => {
    if (route.request().resourceType() === 'document') return route.continue()
    if (route.request().method() === 'GET') return route.fulfill({ json: state.queued })
    const request = route.request().postDataJSON()
    const row = state.releases.find((item) => item.id === request.radar_release_id)
    if (!row || row.source_url !== request.url) return route.fulfill({ status: 409, json: { error: 'Источник изменился' } })
    if (state.failDownloadTransaction) {
      state.failDownloadTransaction = false
      return route.fulfill({ status: 503, json: { error: 'Транзакция отменена' } })
    }
    const receipt = state.receipts.get(row.id)
    let job = receipt ? state.queued.find((item) => item.id === receipt && item.status !== 'CANCELLED' && item.status !== 'ERROR') :
      state.queued.find((item) => item.url === row.source_url && !item.is_backfill && item.status !== 'CANCELLED' && item.status !== 'ERROR')
    if (receipt && !job && request.radar_retry_job_id !== receipt) return route.fulfill({ status: 409, json: { error: 'Предыдущая задача отсутствует' } })
    if (!job) {
      state.downloads++
      job = { id: 'job-' + state.downloads, url: row.source_url, status: 'QUEUED', is_backfill: false }
      state.queued.push(job)
    }
    state.receipts.set(row.id, job.id)
    row.status = 'downloaded'
    row.is_radar = false
    if (state.failDownloadResponse) {
      state.failDownloadResponse = false
      return route.abort('failed')
    }
    return route.fulfill({ json: job })
  })
  await page.route('**/api/radar/**', (route) => {
    const url = new URL(route.request().url())
    const path = url.pathname
    if (path.endsWith('/feed')) {
      const current = state.releases.filter((r) => r.status === 'new' && r.title.toLowerCase().includes((url.searchParams.get('search') ?? '').toLowerCase()))
      const pageIndex = Number(url.searchParams.get('page') ?? 1)
      const items = current.slice((pageIndex - 1) * 2, pageIndex * 2)
      const version = current.map((item) => item.id).join(',')
      return route.fulfill({ json: { items, total: current.length, page: pageIndex, limit: 2, unread: current.length, version } })
    }
    if (path.endsWith('/unread-count')) return route.fulfill({ json: { unread: state.releases.filter((r) => r.status === 'new').length } })
    const tracked = { ...artist, custom_search_alias: state.alias, custom_deezer_id: state.customDeezer, inherited_deezer_id: '42', deezer_id: state.customDeezer || '42', musicbrainz_id: state.customMB, yandex_id: state.customYandex }
    if (path.endsWith('/artists')) return route.fulfill({ json: { items: [tracked], total: 1 } })
    if (path.endsWith('/discography')) {
      expect(url.searchParams.get('artist_id')).toBe('17')
      return route.fulfill({ json: { artist: artist.name, tracked, releases: state.releases } })
    }
    if (path.endsWith('/custom-links')) {
      const data = route.request().postDataJSON()
      state.alias = data.alias
      state.customDeezer = data.deezer_id
      state.customMB = data.musicbrainz_id
      state.customYandex = data.yandex_id
      state.savedArtistId = data.artist_id
      return route.fulfill({ json: { status: 'ok' } })
    }
    if (path.endsWith('/scan')) {
      if (route.request().postDataJSON().artist) {
        state.artistScans++
        return route.fulfill({ json: { artist_name: artist.name, total_discovered: 4, new_releases: 2, releases: [] } })
      }
      state.scanRunning = true
      if (state.failScanResponse) {
        state.failScanResponse = false
        return route.abort('failed')
      }
      return route.fulfill({ json: { status: 'started' } })
    }
    if (path.endsWith('/progress')) {
      state.progressCalls++
      if (state.progressFailure) {
        state.progressFailure = false
        return route.fulfill({ status: 503, json: { error: 'Ошибка сети' } })
      }
      return route.fulfill({ json: progress(state.scanRunning) })
    }
    if (path.endsWith('/cancel')) {
      state.cancelCalls++
      // A cancellation signal is not a terminal observation.
      return route.fulfill({ json: { status: 'cancelled' } })
    }
    const match = /\/releases\/(\d+)(\/status)?$/.exec(path)
    if (match) {
      const id = Number(match[1])
      const row = state.releases.find((r) => r.id === id)
      if (!row) return route.fulfill({ status: 404, json: { error: 'Релиз не найден' } })
      if (match[2]) {
        row.status = route.request().postDataJSON().status
        row.is_radar = row.status === 'new'
        return route.fulfill({ json: { status: 'ok' } })
      }
      state.detailCalls.push(id)
      return route.fulfill({ json: { ...row, download_receipt_job_id: state.receipts.get(id), tracklist_status: id === 1 ? 'available' : 'unavailable',
        tracks: id === 1 ? [{ disc_number: 1, track_number: 1, title: 'Actual track', artist: 'Actual artist', duration: 183 }] : [] } })
    }
    return route.fulfill({ status: 404, json: { error: 'Unmocked radar path' } })
  })
  return state
}
const cards = (page: Page) => page.getByTestId('radar-release')
const card = (page: Page, id: number) => cards(page).filter({ has: page.getByRole('heading', { name: 'Release ' + id, exact: true }) })

test('pagination, detail API, absent tracklist and errors', async ({ page }) => {
  const state = await mockRadar(page)
  await page.goto('/radar')
  await expect(cards(page)).toHaveCount(2)
  await expect(page.getByText('Непрочитанные:')).toContainText('3')
  await page.getByRole('button', { name: 'Показать ещё' }).click()
  await expect(cards(page)).toHaveCount(3)
  await expect(card(page, 2)).toHaveCount(1)
  await expect(card(page, 1).getByRole('button')).toHaveCount(2)
  await expect(card(page, 1).getByRole('checkbox')).toHaveCount(0)
  await card(page, 1).getByRole('link').click()
  await expect(page).toHaveURL(/\/radar\/releases\/1$/)
  await expect(page.getByText('Actual track')).toBeVisible()
  expect(state.detailCalls).toContain(1)
  await page.goto('/radar/releases/2')
  await expect(page.getByText('Треклист для этого релиза пока не получен из каталога.')).toBeVisible()
  await expect(page.locator('.radar-tracklist li')).toHaveCount(0)
  await page.goto('/radar/releases/999')
  await expect(page.getByRole('alert')).toContainText('Релиз не найден')
  await expectNoAutomatedViolations(page)
})

test('atomic download transaction failure leaves release available, then hide and restore', async ({ page }) => {
  const state = await mockRadar(page)
  state.failDownloadTransaction = true
  await page.goto('/radar')
  await card(page, 1).getByRole('button', { name: 'Скачать' }).click()
  await expect(card(page, 1).getByRole('alert')).toContainText('Транзакция отменена')
  await expectNoAutomatedViolations(page)
  expect(state.downloads).toBe(0)
  await card(page, 1).getByRole('button', { name: 'Скачать' }).click()
  await expect(card(page, 1)).toHaveCount(0)
  expect(state.downloads).toBe(1)
  await card(page, 2).getByRole('button', { name: 'Скрыть' }).click()
  await expect(card(page, 2)).toHaveCount(0)
  await expect(page.getByText('Непрочитанные:')).toContainText('1')
  await page.getByRole('button', { name: 'Артисты', exact: true }).click()
  await page.getByRole('button', { name: 'Дискография' }).click()
  const modal = page.getByRole('dialog')
  await modal.getByLabel('Статус релиза').selectOption('ignored')
  await expect(modal.getByRole('button', { name: 'Восстановить' })).toHaveCount(2)
  await modal.locator('.radar-discography-row').filter({ hasText: 'Release 2' }).getByRole('button', { name: 'Восстановить' }).click()
  await expect(modal.getByRole('button', { name: 'Восстановить' })).toHaveCount(1)
  await modal.getByRole('button', { name: 'Закрыть' }).click()
  await page.getByRole('button', { name: 'Новые релизы' }).click()
  await expect(card(page, 2)).toBeVisible()
})

test('existing server queue is reused after reload', async ({ page }) => {
  const state = await mockRadar(page)
  state.queued.push({ id: 'existing', url: 'https://www.deezer.com/album/1', status: 'QUEUED', is_backfill: false })
  await page.goto('/radar')
  await card(page, 1).getByRole('button', { name: 'Скачать' }).click()
  await expect(card(page, 1)).toHaveCount(0)
  expect(state.downloads).toBe(0)
})

test('artist links are saved on server and artist scan uses existing contract', async ({ page }) => {
  const state = await mockRadar(page)
  await page.goto('/radar')
  await page.getByRole('button', { name: 'Артисты', exact: true }).click()
  const discographyTrigger = page.getByRole('button', { name: 'Дискография' })
  await discographyTrigger.click()
  const modal = page.getByRole('dialog')
  await modal.getByLabel('Псевдоним').fill('New alias')
  await expectNoAutomatedViolations(page)
  await expectDialogFocusTrap(page, modal)
  await modal.getByRole('button', { name: 'Сохранить ссылки' }).click()
  await expect(modal.getByRole('status')).toContainText('Ссылки сохранены')
  await expectNoAutomatedViolations(page)
  expect(state.savedArtistId).toBe(17)
  await modal.getByRole('button', { name: 'Закрыть' }).click()
  await expect(modal).toHaveCount(0)
  await expect(discographyTrigger).toBeFocused()
  await discographyTrigger.click()
  await expect(modal.getByLabel('Псевдоним')).toHaveValue('New alias')
  await modal.getByRole('button', { name: 'Сканировать артиста' }).click()
  await expect(modal.getByRole('status')).toContainText('Сканирование артиста завершено')
  expect(state.artistScans).toBe(1)
})

test('polling survives navigation and failure, cancel waits for server completion', async ({ page }) => {
  const state = await mockRadar(page)
  await page.goto('/radar')
  await page.getByRole('button', { name: 'Сканировать всех' }).click()
  await expect(page.getByRole('progressbar')).toBeVisible()
  await page.getByRole('button', { name: 'Отменить сканирование' }).click()
  await expect.poll(() => state.cancelCalls).toBe(1)
  await expect(page.getByRole('progressbar')).toBeVisible()
  state.progressFailure = true
  await card(page, 1).getByRole('link').click()
  const previous = state.progressCalls
  await expect.poll(() => state.progressCalls, { timeout: 10000 }).toBeGreaterThan(previous + 1)
  // Confirm completion while the radar page is unmounted. Returning to it
  // must not restart progress requests through a second query observer.
  const terminalResponse = page.waitForResponse(async (response) =>
    new URL(response.url()).pathname === '/api/radar/progress' &&
    response.ok() && (await response.json()).is_running === false,
  )
  state.scanRunning = false
  await terminalResponse
  const terminal = state.progressCalls
  await page.getByRole('link', { name: 'Назад к радару' }).click()
  await expect(page.getByText(/Сканирование не выполняется/)).toBeVisible()
  await expect(page.getByRole('progressbar')).toHaveCount(0)
  await page.waitForTimeout(2600)
  expect(state.progressCalls).toBe(terminal)
})

test('a lost scan-start response still discovers server-side running state', async ({ page }) => {
  const state = await mockRadar(page)
  state.failScanResponse = true
  await page.goto('/radar')
  await page.getByRole('button', { name: 'Сканировать всех' }).click()
  await expect(page.getByRole('progressbar')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Сканировать всех' })).toBeDisabled()
  state.scanRunning = false
  await expect(page.getByRole('progressbar')).toHaveCount(0, { timeout: 10000 })
})

for (const width of [320,360,390,412,430,480,630,768,1024,1440,1920]) {
  test('radar has no horizontal overflow at ' + width + 'px', async ({ page }) => {
    await mockRadar(page)
    await page.setViewportSize({ width, height: 900 })
    await page.goto('/radar')
    await expect(cards(page)).toHaveCount(2)
    const assertWidth = async () => {
      const overflow = await page.evaluate(() => ({
        document: document.documentElement.scrollWidth - document.documentElement.clientWidth,
        containers: [...document.querySelectorAll('.radar-page,.radar-grid,.radar-list,.radar-card,.radar-modal,.ui-dialog-content,.radar-tracklist')]
          .filter((el) => el.clientWidth > 0).map((el) => el.scrollWidth - el.clientWidth),
      }))
      expect(overflow.document).toBeLessThanOrEqual(1)
      expect(overflow.containers.every((x) => x <= 1)).toBe(true)
      const dialog = page.getByRole('dialog')
      const scope = await dialog.isVisible() ? dialog : page.locator('.radar-page')
      await expectControlsFit(scope, 'radar ' + width)
      await expectActionReachable(scope.locator('button:visible:enabled').first())
    }
    await assertWidth()
    await page.getByRole('button', { name: 'Список', exact: true }).click()
    await assertWidth()
    await card(page, 1).getByRole('link').click()
    await expect(page.getByText('Actual track')).toBeVisible()
    await assertWidth()
    await page.getByRole('link', { name: 'Назад к радару' }).click()
    await page.getByRole('button', { name: 'Артисты', exact: true }).click()
    await page.getByRole('button', { name: 'Дискография' }).click()
    await expect(page.getByLabel('Псевдоним')).toBeVisible()
    await assertWidth()
  })
}

test('changing feed membership restarts pagination and returning to a filter starts on page one', async ({ page }) => {
  const state = await mockRadar(page)
  state.releases.push(release(5), release(6))
  await page.goto('/radar')
  await expect(cards(page)).toHaveCount(2)
  state.releases[0]!.status = 'ignored'
  await page.getByRole('button', { name: 'Показать ещё' }).click()
  await expect(card(page, 1)).toHaveCount(0)
  await expect(card(page, 2)).toBeVisible()
  await expect(card(page, 3)).toBeVisible()
  await page.getByRole('button', { name: 'Показать ещё' }).click()
  await expect(cards(page)).toHaveCount(4)
  await page.getByLabel('Поиск релизов').fill('Release 2')
  await expect(cards(page)).toHaveCount(1)
  await page.getByLabel('Поиск релизов').fill('')
  await expect(cards(page)).toHaveCount(2)
})

test('lost response and removed job do not authorize a new download after reload', async ({ page }) => {
  const state = await mockRadar(page)
  state.failDownloadResponse = true
  await page.goto('/radar/releases/1')
  await page.getByRole('button', { name: 'Скачать' }).click()
  await expect(page.getByRole('button', { name: 'Восстановить' })).toBeVisible()
  expect(state.downloads).toBe(1)
  state.queued.length = 0
  await page.reload()
  await page.getByRole('button', { name: 'Восстановить' }).click()
  await page.getByRole('button', { name: 'Скачать' }).click()
  await expect(page.getByRole('alert')).toContainText('Предыдущая задача отсутствует')
  expect(state.downloads).toBe(1)
  expect(state.releases[0]?.status).toBe('new')
  const retryTrigger = page.getByRole('button', { name: 'Скачать повторно' })
  await retryTrigger.click()
  const dialog = page.getByRole('dialog', { name: 'Подтвердить повторную загрузку' })
  await expect(dialog).toBeVisible()
  await expectNoAutomatedViolations(page)
  await expectDialogFocusTrap(page, dialog)
  expect(state.downloads).toBe(1)
  await dialog.getByRole('button', { name: 'Отмена' }).click()
  await expect(dialog).toHaveCount(0)
  await expect(retryTrigger).toBeFocused()
  expect(state.downloads).toBe(1)
  await retryTrigger.click()
  await dialog.getByRole('button', { name: 'Подтвердить', exact: true }).click()
  await expect(page.getByRole('button', { name: 'Восстановить' })).toBeVisible()
  expect(state.downloads).toBe(2)
})

test('idle monitor discovers externally started scan on re-entry', async ({ page }) => {
  const state = await mockRadar(page)
  await page.goto('/radar')
  await expect(page.getByRole('button', { name: 'Сканировать всех' })).toBeEnabled()
  const nav = page.getByRole('navigation', { name: 'Основная навигация' })
  await nav.getByRole('link', { name: 'Загрузки' }).click()
  state.scanRunning = true
  await nav.getByRole('link', { name: 'Радар' }).click()
  await expect(page.getByRole('progressbar')).toBeVisible()
  state.scanRunning = false
  await expect(page.getByRole('progressbar')).toHaveCount(0, { timeout: 10000 })
})

test('custom Deezer override can be cleared without copying inherited ID', async ({ page }) => {
  const state = await mockRadar(page)
  state.customDeezer = '99'
  await page.goto('/radar')
  await page.getByRole('button', { name: 'Артисты', exact: true }).click()
  await page.getByRole('button', { name: 'Дискография' }).click()
  const modal = page.getByRole('dialog')
  await expect(modal.getByLabel('Deezer ID')).toHaveValue('99')
  await modal.getByLabel('Deezer ID').fill('')
  await modal.getByRole('button', { name: 'Сохранить ссылки' }).click()
  await expect(modal.getByRole('status')).toContainText('Ссылки сохранены')
  await modal.getByRole('button', { name: 'Закрыть' }).click()
  await page.getByRole('button', { name: 'Дискография' }).click()
  await expect(modal.getByLabel('Deezer ID')).toHaveValue('')
  await expect(modal.getByText(/Deezer ID медиатеки: 42/)).toBeVisible()
  expect(state.customDeezer).toBe('')
})
