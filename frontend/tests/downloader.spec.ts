import { expect, test, type Page } from '@playwright/test'
import { expectActionReachable, expectControlsFit } from './fixtures/layout'
import { expectDialogFocusTrap, expectNoAutomatedViolations } from './fixtures/accessibility'

const VIEWPORT_WIDTHS = [320, 360, 390, 412, 430, 480, 630, 768, 1024, 1440, 1920]

function mockAuthenticatedSession(page: Page) {
  return page.route('**/api/auth/me', (route) =>
    route.fulfill({ json: { authenticated: true, email: 'admin@example.test', login: 'admin@example.test', role: 'admin', user: { id: 'admin-test', email: 'admin@example.test', role: 'admin' } } }),
  )
}

test('runs preflight, polls progress to READY, shows tracks, and imports directly', async ({ page }) => {
  await mockAuthenticatedSession(page)

  let pollCount = 0
  let importedCalled = false
  let batchReorganize = false
  let jobs: unknown[] = []

  await page.route('**/downloads/queue/summary', (route) =>
    route.fulfill({
      json: {
        active_jobs: jobs.length > 0 && pollCount < 2 ? 1 : 0,
        queued_jobs: 0,
        completed_jobs: pollCount >= 2 && !importedCalled ? 1 : 0,
        error_jobs: 0,
        total_tracks: jobs.length,
        completed_tracks: pollCount >= 2 ? 1 : 0,
        overall_progress: pollCount >= 2 ? 100 : 40,
        is_paused: false,
      },
    }),
  )

  await page.route('**/downloads/preflight', (route) =>
    route.fulfill({
      json: {
        preflight_id: 'pf-1',
        release: {
          title: 'Discovery',
          artist: 'Daft Punk',
          year: 2001,
          genre: 'Electronic',
          total_tracks: 2,
          fetched_tracks: 2,
          skipped_tracks: 0,
          is_playlist: false,
        },
        tracks: [
          {
            index: 0,
            track_number: 1,
            disc_number: 1,
            title: 'One More Time',
            artist: 'Daft Punk',
            duration: 320,
            status: 'NEW',
            default_selected: true,
          },
          {
            index: 1,
            track_number: 2,
            disc_number: 1,
            title: 'Aerodynamic',
            artist: 'Daft Punk',
            duration: 212,
            status: 'EXISTS_HIGH_QUALITY',
            default_selected: false,
          },
        ],
        summary: {
          total_tracks: 2,
          new_tracks_count: 1,
          existing_high_quality_count: 1,
          upgrade_available_count: 0,
          fetched_tracks_count: 2,
          skipped_tracks_count: 0,
        },
      },
    }),
  )

  await page.route(
    (url) => url.pathname === '/downloads',
    async (route) => {
    if (route.request().resourceType() === 'document') return route.continue()
    const method = route.request().method()
    if (method === 'GET') {
      return route.fulfill({ json: importedCalled ? [] : jobs })
    }
    if (method === 'POST') {
      const body = route.request().postDataJSON() as { selected_track_indices?: number[] }
      expect(body.selected_track_indices).toEqual([0])
      const created = {
        id: 'job-ready-1',
        status: 'DOWNLOADING',
        source: 'soundcloud',
        url: 'https://soundcloud.com/daft-punk/sets/discovery',
        progress: 35,
        current_step: 'Скачивание 1/1',
        total_tracks: 1,
        completed_tracks: 0,
        is_backfill: false,
        album_title: 'Discovery',
        artist_name: 'Daft Punk',
        created_at: '2026-12-03T12:00:00Z',
        tracks: [],
      }
      jobs = [created]
      return route.fulfill({ json: created })
    }
    return route.continue()
  })

  await page.route('**/downloads/job-ready-1/tracks', (route) =>
    route.fulfill({
      json: {
        job_id: 'job-ready-1',
        album_artist: 'Daft Punk',
        album: 'Discovery',
        year: 2001,
        genre: 'Electronic',
        disc_total: 1,
        track_total: 1,
        is_backfill: false,
        tracks: [
          {
            track_id: 'tr-1',
            track_number: 1,
            disc_number: 1,
            title: 'One More Time',
            artist: 'Daft Punk',
            album: 'Discovery',
            album_artist: 'Daft Punk',
            duration: 320,
            audio_source_url: 'https://soundcloud.com/daft-punk/one-more-time',
            converted_path: 'job-ready-1/converted/01.mp3',
            status: 'ready',
            version_status: 'marked',
            source_audio: {
              source_codec: 'opus',
              source_bitrate: 160000,
              spectral_rolloff_hz: 18500,
            },
          },
        ],
      },
    }),
  )

  await page.route(
    (url) => url.pathname === '/downloads/job-ready-1',
    async (route) => {
      const req = route.request()
      if (req.method() === 'DELETE' && req.url().includes('imported=true')) {
        importedCalled = true
        jobs = []
        return route.fulfill({ json: { status: 'deleted', job_id: 'job-ready-1' } })
      }
      pollCount += 1
      const status = pollCount >= 2 ? 'READY' : 'DOWNLOADING'
      const job = {
        id: 'job-ready-1',
        status,
        source: 'soundcloud',
        url: 'https://soundcloud.com/daft-punk/sets/discovery',
        progress: status === 'READY' ? 100 : 60,
        current_step: status === 'READY' ? 'Готово к импорту' : 'Конвертация MP3',
        total_tracks: 1,
        completed_tracks: status === 'READY' ? 1 : 0,
        is_backfill: false,
        album_title: 'Discovery',
        artist_name: 'Daft Punk',
        created_at: '2026-12-03T12:00:00Z',
        tracks: [],
      }
      jobs = [job]
      return route.fulfill({ json: job })
    },
  )

  await page.route('**/tags/batch', (route) => {
    const payload = route.request().postDataJSON() as { reorganize?: boolean }
    batchReorganize = Boolean(payload.reorganize)
    return route.fulfill({
      json: {
        success: true,
        destination_dir: 'Daft Punk - Discovery',
        tracks: [],
        track_results: [{ source_path: 'job-ready-1/converted/01.mp3', status: 'moved' }],
      },
    })
  })

  await page.goto('/downloads')
  await page
    .getByLabel('Ссылка на трек, альбом, плейлист или артиста')
    .fill('https://soundcloud.com/daft-punk/sets/discovery')
  await page.getByRole('button', { name: 'Скачать' }).click()

  const preflightDialog = page.getByRole('dialog', { name: 'Предпросмотр релиза (Pre-Flight)' })
  await expect(preflightDialog).toBeVisible()
  await expect(preflightDialog.getByText('One More Time')).toBeVisible()
  await expect(preflightDialog.getByRole('button', { name: 'Скачать выбранные (1)' })).toBeVisible()

  await preflightDialog.getByRole('button', { name: 'Скачать выбранные (1)' }).click()
  await expect(page).toHaveURL(/\/downloads\?job=job-ready-1/)

  await expect(page.getByText('OPUS · 160 кбит/с · Rolloff 18,5 кГц')).toBeVisible({ timeout: 5000 })
  await expect(page.getByRole('link', { name: 'Открыть в редакторе тегов' })).toHaveAttribute(
    'href',
    '/library/staging?job=job-ready-1',
  )

  await page.getByRole('button', { name: 'Принять в медиатеку' }).click()
  await expect(page.getByRole('status')).toContainText('Релиз успешно принят в медиатеку!')
  expect(batchReorganize).toBe(true)
  expect(importedCalled).toBe(true)
})

test('single waiting-source job searches tracks instead of whole releases', async ({ page }) => {
  await mockAuthenticatedSession(page)
  const job = {
    id: 'single-waiting', status: 'WAITING_SOURCE', source: 'youtube',
    url: 'https://music.youtube.com/watch?v=original', progress: 10,
    current_step: 'Выберите источник вручную', total_tracks: 1, completed_tracks: 0,
    is_backfill: false, is_redownload: false, album_title: '5орка', artist_name: 'Русский Канье',
    created_at: '2026-12-13T10:00:00Z',
    tracks: [{ track_id: 'single-track', track_number: 1, disc_number: 1, title: '5орка',
      artist: 'Русский Канье', album: '5орка', album_artist: 'Русский Канье', duration: 180,
      audio_source_url: '', status: 'waiting_source' }],
  }
  await page.route('**/downloads/queue/summary', (route) => route.fulfill({ json: {
    active_jobs: 0, queued_jobs: 0, completed_jobs: 0, error_jobs: 0,
    total_tracks: 1, completed_tracks: 0, overall_progress: 10, is_paused: false,
  } }))
  await page.route((url) => url.pathname === '/downloads', (route) =>
    route.request().resourceType() === 'document' ? route.continue() : route.fulfill({ json: [job] }))
  let releaseSearches = 0
  await page.route('**/api/downloads/release-candidates**', (route) => {
    releaseSearches++
    return route.fulfill({ json: { candidates: [] } })
  })
  let trackSearches = 0
  await page.route('**/api/downloads/candidates**', (route) => {
    trackSearches++
    expect(route.request().url()).toContain('title=5%D0%BE%D1%80%D0%BA%D0%B0')
    expect(route.request().url()).toContain('soundcloud_limit=10')
    return route.fulfill({ json: { candidates: [{ id: 'replacement', source: 'ytmusic',
      title: '5орка', uploader: 'Русский Канье', url: 'https://music.youtube.com/watch?v=replacement',
      duration: 180, score: 95, evaluation: { score: 95, compatible: true, conflicts: [], unknown: [] },
    }] } })
  })

  await page.goto('/downloads')
  await page.getByRole('button', { name: 'Источник', exact: true }).click()
  const dialog = page.getByRole('dialog', { name: 'Выбор источника дорожки' })
  await expect(dialog).toBeVisible()
  await expect(dialog.getByText('5орка', { exact: true }).first()).toBeVisible()
  await expect(dialog.getByRole('button', { name: 'Выбрать', exact: true })).toBeVisible()
  expect(trackSearches).toBe(1)
  expect(releaseSearches).toBe(0)
})

test('supports artist discography selection, track/release source picking, and queue controls', async ({ page }) => {
  await mockAuthenticatedSession(page)

  let isPaused = false
  let switchedTrackUrl = ''
  let switchedReleaseMapping: Record<string, string> = {}
  let releaseSwitchAttempts = 0
  const jobs = [
    {
      id: 'job-wait-1',
      status: 'WAITING_SOURCE',
      source: 'deezer',
      url: 'https://www.deezer.com/album/302127',
      progress: 0,
      current_step: 'Выберите источник вручную',
      total_tracks: 2,
      completed_tracks: 0,
      is_backfill: false,
      album_title: 'Homework',
      artist_name: 'Daft Punk',
      created_at: '2026-12-03T11:00:00Z',
      tracks: [
        {
          track_id: 'tr-wait-1',
          track_number: 1,
          disc_number: 1,
          title: 'Da Funk',
          artist: 'Daft Punk',
          album: 'Homework',
          album_artist: 'Daft Punk',
          duration: 328,
          audio_source_url: '',
          status: 'waiting_source',
          version_status: 'unverified',
        },
        {
          track_id: 'tr-wait-2',
          track_number: 2,
          disc_number: 1,
          title: 'Around the World',
          artist: 'Daft Punk',
          album: 'Homework',
          album_artist: 'Daft Punk',
          duration: 430,
          audio_source_url: '',
          status: 'waiting_source',
          version_status: 'unverified',
        },
      ],
    },
  ]

  await page.route('**/downloads/queue/summary', (route) =>
    route.fulfill({
      json: {
        active_jobs: 0,
        queued_jobs: 1,
        completed_jobs: 0,
        error_jobs: 0,
        total_tracks: 2,
        completed_tracks: 0,
        overall_progress: 0,
        is_paused: isPaused,
      },
    }),
  )
  await page.route((url) => url.pathname === '/downloads', (route) => route.request().resourceType() === 'document' ? route.continue() : route.fulfill({ json: jobs }))
  await page.route('**/downloads/pause', (route) => {
    isPaused = true
    return route.fulfill({ json: { status: 'paused', is_paused: true } })
  })
  await page.route('**/downloads/resume', (route) => {
    isPaused = false
    return route.fulfill({ json: { status: 'resumed', is_paused: false } })
  })
  await page.route('**/downloads/discography**', (route) =>
    route.fulfill({
      json: {
        artist_name: 'Daft Punk',
        artist_id: 27,
        source: 'deezer',
        total_releases: 2,
        releases: [
          {
            id: 1,
            title: 'Homework',
            type: 'album',
            year: 1997,
            url: 'https://www.deezer.com/album/302127',
            track_count: 16,
          },
          {
            id: 2,
            title: 'Around the World',
            type: 'single',
            year: 1997,
            url: 'https://www.deezer.com/album/302128',
            track_count: 2,
          },
        ],
      },
    }),
  )
  await page.route('**/downloads/batch', (route) =>
    route.fulfill({
      json: { job_ids: ['job-wait-1'], jobs, total_queued: 1 },
    }),
  )
  await page.route('**/api/downloads/candidates**', (route) =>
    route.fulfill({
      json: {
        version_policy: 'uncensored',
        selection: 'manual',
        artist: 'Daft Punk',
        title: 'Da Funk',
        query: 'Daft Punk - Da Funk',
        total: 1,
        candidates: [
          {
            search_incomplete: false,
            id: 'sc-1',
            source: 'soundcloud',
            title: 'Da Funk (Original)',
            uploader: 'daftpunk',
            url: 'https://soundcloud.com/daft/da-funk',
            duration: 328,
            delta_seconds: 0,
            bitrate_info: '320k',
            is_topic: false,
            score: 96,
            version_policy: 'uncensored',
            evaluation: {
              score: 96,
              compatible: true,
              title_similarity: 1,
              artist_similarity: 1,
              duration_known: true,
              conflicts: [],
              unknown: [],
              version_claim: 'original',
              evidence: 'duration match',
            },
          },
        ],
      },
    }),
  )
  let previewRequests = 0
  await page.route('**/api/downloads/preview?*', (route) => {
    previewRequests++
    if (previewRequests > 1) return route.fulfill({ status: 502, json: { error: 'Источник предпрослушивания недоступен' } })
    const dataSize = 8000 * 2 * 15
    const wav = Buffer.alloc(44 + dataSize)
    wav.write('RIFF', 0)
    wav.writeUInt32LE(36 + dataSize, 4)
    wav.write('WAVE', 8)
    wav.write('fmt ', 12)
    wav.writeUInt32LE(16, 16)
    wav.writeUInt16LE(1, 20)
    wav.writeUInt16LE(1, 22)
    wav.writeUInt32LE(8000, 24)
    wav.writeUInt32LE(16000, 28)
    wav.writeUInt16LE(2, 32)
    wav.writeUInt16LE(16, 34)
    wav.write('data', 36)
    wav.writeUInt32LE(dataSize, 40)
    return route.fulfill({ contentType: 'audio/wav', body: wav })
  })
  await page.route('**/api/downloads/tracks/tr-wait-1/switch-version', (route) => {
    const body = route.request().postDataJSON() as { target_url: string }
    switchedTrackUrl = body.target_url
    return route.fulfill({
      json: {
        track_id: 'tr-wait-1',
        target_url: body.target_url,
        status: 'manual',
        duration: 328,
        file_path: '',
      },
    })
  })
  await page.route('**/api/downloads/release-candidates**', (route) =>
    route.fulfill({
      json: {
        version_policy: 'release',
        selection: 'manual',
        artist: 'Daft Punk',
        album: 'Homework',
        is_cyrillic: false,
        target_tracks: jobs[0].tracks,
        has_more_soundcloud: false,
        album_offset: -1,
        playlist_offset: -1,
        candidates: [
          {
            result_type: 'album',
            mapping_limited: false,
            version_policy: 'release',
            evaluation: {
              score: 95,
              compatible: true,
              title_similarity: 1,
              artist_similarity: 1,
              duration_known: true,
              conflicts: [],
              unknown: [],
              version_claim: 'original',
              evidence: 'exact',
            },
            track_evaluations: {},
            version_matches: 2,
            mean_track_score: 95,
            weakest_track_score: 95,
            missing_tracks: 0,
            extra_tracks: 0,
            id: 'ytm-1',
            source: 'ytmusic_album',
            title: 'Homework',
            artist: 'Daft Punk',
            url: 'https://music.youtube.com/playlist?list=OLAK123',
            track_count: 2,
            cover_url: '',
            tracks: [
              {
                video_id: 'vid-1',
                direct_url: 'https://music.youtube.com/watch?v=vid-1',
                title: 'Da Funk',
                artist: 'Daft Punk',
                duration: 328,
                index: 1,
              },
              {
                video_id: 'vid-2',
                direct_url: 'https://music.youtube.com/watch?v=vid-2',
                title: 'Around the World',
                artist: 'Daft Punk',
                duration: 430,
                index: 2,
              },
            ],
            matched_count: 2,
            total_count: 2,
            matched_ratio: 1,
            track_mapping: { '0': 'https://music.youtube.com/watch?v=vid-1', '1': 'https://music.youtube.com/watch?v=vid-2' },
            is_cyrillic: false,
            censor_status: 'recommended',
            censor_badge: 'Без цензуры',
            score: 95,
          },
        ],
      },
    }),
  )
  await page.route('**/api/downloads/releases/switch-source', (route) => {
    releaseSwitchAttempts++
    if (releaseSwitchAttempts === 1) return route.fulfill({ status: 409, json: { error: 'укажите задачу для выбора источника или дождитесь завершения обработки' } })
    const body = route.request().postDataJSON() as { track_mapping: Record<string, string> }
    switchedReleaseMapping = body.track_mapping
    return route.fulfill({
      json: {
        job_id: 'job-wait-1',
        updated_count: 2,
        total_tracks: 2,
        status: 'queued',
      },
    })
  })

  await page.goto('/downloads')

  // Pause & Resume queue
  await page.getByRole('button', { name: 'Пауза' }).click()
  await expect(page.getByRole('button', { name: 'Возобновить' })).toBeVisible()
  await page.getByRole('button', { name: 'Возобновить' }).click()
  await expect(page.getByRole('button', { name: 'Пауза' })).toBeVisible()

  // Discography modal
  await page
    .getByLabel('Ссылка на трек, альбом, плейлист или артиста')
    .fill('https://www.deezer.com/artist/27')
  await page.getByRole('button', { name: 'Дискография' }).click()

  const discoDialog = page.getByRole('dialog', { name: 'Дискография: Daft Punk' })
  await expect(discoDialog).toBeVisible()
  await discoDialog.getByRole('button', { name: 'Альбомы' }).click()
  await expect(discoDialog.getByText('Homework')).toBeVisible()
  await expect(discoDialog.getByText('Around the World')).toHaveCount(0)
  await discoDialog.getByRole('button', { name: 'Закрыть' }).click()

  // Expand inline tracks & open Track Source Picker
  await page.getByRole('button', { name: 'Треки (2)' }).click()
  await page.getByRole('button', { name: 'Выбрать источник: Da Funk' }).click()

  const trackDialog = page.getByRole('dialog', { name: 'Выбор источника дорожки' })
  await expect(trackDialog).toBeVisible()
  await expect(trackDialog.getByText('Da Funk (Original)')).toBeVisible()
  await trackDialog.getByRole('button', { name: 'Предпрослушать Da Funk (Original)', exact: true }).click()
  const stop = trackDialog.getByRole('button', { name: 'Остановить Da Funk (Original)', exact: true })
  await expect(stop).toBeVisible()
  await stop.click()
  await expect(trackDialog.getByRole('button', { name: 'Предпрослушать Da Funk (Original)', exact: true })).toBeVisible()
  expect(switchedTrackUrl).toBe('')
  await trackDialog.getByRole('button', { name: 'Предпрослушать Da Funk (Original)', exact: true }).click()
  await expect(trackDialog.getByRole('alert')).toContainText('Источник предпрослушивания недоступен')
  expect(switchedTrackUrl).toBe('')
  expect(previewRequests).toBe(2)
  await trackDialog.getByRole('button', { name: 'Выбрать', exact: true }).click()
  expect(switchedTrackUrl).toBe('https://soundcloud.com/daft/da-funk')

  // Release Source Picker
  await page.getByRole('button', { name: 'Источник', exact: true }).click()
  const releaseDialog = page.getByRole('dialog', { name: 'Выбор цельного источника релиза' })
  await expect(releaseDialog).toBeVisible()
  await releaseDialog.getByRole('button', { name: 'Применить и скачать релиз' }).click()
  await expect(releaseDialog.getByText('Задача ещё обрабатывается. Дождитесь её завершения, затем повторите выбор источника.')).toBeVisible()
  await releaseDialog.getByRole('button', { name: 'Применить и скачать релиз' }).click()
  expect(switchedReleaseMapping).toEqual({ '0': 'https://music.youtube.com/watch?v=vid-1', '1': 'https://music.youtube.com/watch?v=vid-2' })
})

test('active download explains why source changes must wait', async ({ page }) => {
  await mockAuthenticatedSession(page)
  const job = {
    id: 'job-active-source', status: 'DOWNLOADING', source: 'ytmusic',
    url: 'https://music.youtube.com/playlist?list=fixture',
    progress: 45, current_step: 'Загрузка трека 7/17', total_tracks: 17, completed_tracks: 7,
    album_title: 'EROTICA OBSCURA I', artist_name: 'Neverlove', is_backfill: false, is_redownload: false,
    tracks: [{ track_id: 'track-failed', title: 'Т-666', artist: 'Neverlove', track_number: 8,
      duration: 206, status: 'waiting_source', audio_source_url: 'https://music.youtube.com/watch?v=fixture',
      error: 'HTTP Error 403: Forbidden' }],
  }
  await page.route(/\/downloads\/queue\/summary$/, (route) => route.fulfill({ json: {
    active_jobs: 1, queued_jobs: 0, completed_jobs: 0, error_jobs: 0,
    total_tracks: 17, completed_tracks: 7, overall_progress: 45, is_paused: false,
  } }))
  await page.route(/\/downloads(?:\?.*)?$/, (route) => route.request().resourceType() === 'document'
    ? route.continue() : route.fulfill({ json: [job] }))
  await page.route(/\/downloads\/job-active-source$/, (route) => route.fulfill({ json: job }))

  await page.goto('/downloads?job=' + job.id)
  await expect(page.getByText('Источник можно сменить после завершения обработки задачи.')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Источник трека' })).toBeDisabled()
  await expect(page.getByRole('button', { name: 'Сменить источник: Т-666' })).toBeDisabled()
  await expect(page.getByRole('dialog', { name: 'Выбор цельного источника релиза' })).toHaveCount(0)
})

test('keeps downloads open after protected 401 and offers an explicit sign-in link', async ({ page }) => {
  let authenticated = true
  await page.route('**/api/auth/me', (route) => route.fulfill({ json: authenticated
    ? { authenticated: true, email: 'admin@example.test', login: 'admin@example.test', role: 'admin' }
    : { authenticated: false, login: '' },
  }))
  await page.route('**/downloads/queue/summary', (route) => {
    authenticated = false
    return route.fulfill({
      status: 401,
      headers: { 'Content-Type': 'text/plain; charset=utf-8' },
      body: '{"error":"unauthorized"}',
    })
  })
  await page.route(
    (url) => url.pathname === '/downloads',
    (route) =>
      route.request().resourceType() === 'document' ? route.continue() : route.fulfill({
        status: 401,
        headers: { 'Content-Type': 'text/plain; charset=utf-8' },
        body: '{"error":"unauthorized"}',
      }),
  )

  await page.goto('/downloads')
  await expect(page).toHaveURL('/downloads')
  await expect(page.getByText('Для раздела «Загрузки» требуется вход.')).toBeVisible()
  await page.getByRole('link', { name: 'Перейти ко входу' }).click()
  await expect(page).toHaveURL('/account')
  await expect(page.getByRole('button', { name: 'Войти' })).toBeVisible()
})

for (const width of VIEWPORT_WIDTHS) {
  test(`downloader fits ${width} CSS px without horizontal overflow`, async ({ page }) => {
    await mockAuthenticatedSession(page)
    await page.route('**/downloads/queue/summary', (route) =>
      route.fulfill({
        json: {
          active_jobs: 0,
          queued_jobs: 0,
          completed_jobs: 1,
          error_jobs: 0,
          total_tracks: 1,
          completed_tracks: 1,
          overall_progress: 100,
          is_paused: false,
        },
      }),
    )
    await page.route(
      (url) => url.pathname === '/downloads',
      (route) =>
        route.request().resourceType() === 'document' ? route.continue() : route.fulfill({
          json: [
            {
              id: 'job-view-1',
              status: 'READY',
              source: 'deezer',
              url: 'https://www.deezer.com/album/302127',
              progress: 100,
              current_step: 'Готово к импорту',
              total_tracks: 1,
              completed_tracks: 1,
              is_backfill: false,
              album_title: 'Discovery (Very Long Album Title For Overflow Check)',
              artist_name: 'Daft Punk',
              created_at: '2026-12-03T12:00:00Z',
              tracks: [],
            },
          ],
        }),
    )

    await page.setViewportSize({ width, height: 900 })
    await page.goto('/downloads')
    await expect(page.getByRole('heading', { name: 'Загрузки' })).toBeVisible()
    await expect(page.getByText('Discovery (Very Long Album Title For Overflow Check)')).toBeVisible()

    const overflow = await page.evaluate(() => {
      const docOverflow = document.documentElement.scrollWidth - document.documentElement.clientWidth
      const cards = [...document.querySelectorAll('.dl-card, .dl-queue-list, .main-content')]
        .map((el) => ({ cls: el.className, diff: el.scrollWidth - el.clientWidth }))
        .filter((item) => item.diff > 1)
      return { docOverflow, cards }
    })

    expect(overflow.docOverflow).toBeLessThanOrEqual(0)
    expect(overflow.cards).toEqual([])
  })
}

test('respects prefers-reduced-motion on downloader controls', async ({ page }) => {
  await mockAuthenticatedSession(page)
  await page.route('**/downloads/queue/summary', (route) =>
    route.fulfill({
      json: {
        active_jobs: 1,
        queued_jobs: 0,
        completed_jobs: 0,
        error_jobs: 0,
        total_tracks: 1,
        completed_tracks: 0,
        overall_progress: 50,
        is_paused: false,
      },
    }),
  )
  await page.route(
    (url) => url.pathname === '/downloads',
    (route) =>
      route.request().resourceType() === 'document' ? route.continue() : route.fulfill({
        json: [
          {
            id: 'job-rm-1',
            status: 'DOWNLOADING',
            source: 'deezer',
            url: 'https://www.deezer.com/album/302127',
            progress: 50,
            current_step: 'Скачивание',
            total_tracks: 1,
            completed_tracks: 0,
            is_backfill: false,
            album_title: 'Discovery',
            artist_name: 'Daft Punk',
            created_at: '2026-12-03T12:00:00Z',
            tracks: [],
          },
        ],
      }),
  )
  await page.route('**/downloads/job-rm-1', (route) =>
    route.fulfill({
      json: {
        id: 'job-rm-1',
        status: 'DOWNLOADING',
        source: 'deezer',
        url: 'https://www.deezer.com/album/302127',
        progress: 50,
        current_step: 'Скачивание',
        total_tracks: 1,
        completed_tracks: 0,
        is_backfill: false,
        album_title: 'Discovery',
        artist_name: 'Daft Punk',
        created_at: '2026-12-03T12:00:00Z',
        tracks: [],
      },
    }),
  )

  await page.emulateMedia({ reducedMotion: 'reduce' })
  await page.goto('/downloads?job=job-rm-1')
  const duration = await page
    .locator('.dl-progress-fill')
    .first()
    .evaluate((el) => getComputedStyle(el).transitionDuration)
  expect(duration).toBe('0s')
})

test('populated preflight remains operable in zoom-equivalent viewports and enlarged text', async ({ page }) => {
  await mockAuthenticatedSession(page)
  await page.route((url) => url.pathname === '/downloads', (route) => route.request().resourceType() === 'document' ? route.continue() : route.fulfill({ json: [] }))
  await page.route('**/downloads/queue/summary', (route) => route.fulfill({ json: {
    active_jobs: 0, queued_jobs: 0, completed_jobs: 0, error_jobs: 0,
    total_tracks: 0, completed_tracks: 0, overall_progress: 0, is_paused: false,
  } }))
  await page.route('**/downloads/preflight', (route) => route.fulfill({ json: {
    preflight_id: 'pf-large-text',
    release: { title: 'Очень длинное название альбома для проверки переноса', artist: 'Artist', total_tracks: 2, fetched_tracks: 2, is_playlist: false },
    tracks: [
      { index: 0, track_number: 1, disc_number: 1, title: 'Новый трек с длинным названием', artist: 'Artist', duration: 250, status: 'NEW', default_selected: true },
      { index: 1, track_number: 2, disc_number: 1, title: 'Existing track', artist: 'Artist', duration: 240, status: 'EXISTS_HIGH_QUALITY', default_selected: false },
    ],
    summary: { total_tracks: 2, new_tracks_count: 1, existing_high_quality_count: 1, upgrade_available_count: 0, fetched_tracks_count: 2, skipped_tracks_count: 0 },
  } }))
  await page.goto('/downloads')
  await page.getByLabel('Ссылка на трек, альбом, плейлист или артиста').fill('https://soundcloud.com/artist/sets/album')
  await page.getByRole('button', { name: 'Скачать' }).click()
  const dialog = page.getByRole('dialog', { name: 'Предпросмотр релиза (Pre-Flight)' })
  const confirm = dialog.getByRole('button', { name: 'Скачать выбранные (1)' })
  const hideExisting = dialog.getByRole('checkbox', { name: /Скрыть треки 320k/ })
  await expect(confirm).toBeEnabled()
  // 1280 CSS px / 2 and / 4: layout reflow equivalent, not actual browser zoom.
  for (const width of [640, 320]) {
    await page.setViewportSize({ width, height: 420 })
    await expectControlsFit(dialog, 'preflight zoom-equivalent ' + width)
    await expectActionReachable(confirm)
    await expectActionReachable(hideExisting)
  }
  await page.setViewportSize({ width: 390, height: 420 })
  // Override resolved font sizes, including px declarations, to exercise
  // text enlargement separately from the reduced CSS viewport.
  const scaled = await dialog.evaluate((root) => {
    const elements = [...root.querySelectorAll<HTMLElement>('button, label, label span, h2, h3, p, dt, dd, .dl-track-title, .dl-track-artist, .dl-badge, .dl-mono-muted')]
    const sizes = elements.map((el) => Number.parseFloat(getComputedStyle(el).fontSize))
    elements.forEach((el, index) => { el.style.fontSize = sizes[index]! * 2 + 'px' })
    return elements.every((el, index) => Number.parseFloat(getComputedStyle(el).fontSize) >= sizes[index]! * 2 - 0.1)
  })
  expect(scaled).toBe(true)
  await expectControlsFit(dialog, 'preflight 200% text')
  await expectActionReachable(confirm)
  await expectActionReachable(hideExisting)
  await hideExisting.check()
  await expect(dialog.getByText('Existing track')).toHaveCount(0)
  await expect(confirm).toBeEnabled()
  await expectNoAutomatedViolations(page)
  await expectDialogFocusTrap(page, dialog)
  await page.keyboard.press('Escape')
  await expect(dialog).toHaveCount(0)
})

test('validates downloads locally and preserves input on local and server errors', async ({ page }) => {
  await mockAuthenticatedSession(page)
  const requests: string[] = []
  page.on('request', (request) => {
    if (request.method() === 'POST' || request.url().includes('/discography')) requests.push(request.url())
  })
  await page.route('**/downloads/queue/summary', (route) => route.fulfill({ json: { active_jobs: 0, queued_jobs: 0, completed_jobs: 0, error_jobs: 0, total_tracks: 0, completed_tracks: 0, overall_progress: 0, is_paused: false } }))
  await page.route((url) => url.pathname === '/downloads', (route) => route.request().resourceType() === 'document' ? route.continue() : route.fulfill({ json: [] }))
  await page.route('**/downloads/batch', (route) => {
    expect(route.request().postDataJSON()).toMatchObject({ urls: ['https://www.youtube.com/watch?v=video111111', 'https://youtu.be/abc'], source: 'youtube' })
    return route.fulfill({ status: 400, json: { error: 'Домен не разрешён' } })
  })
  await page.goto('/downloads')
  const single = page.getByLabel('Ссылка на трек, альбом, плейлист или артиста')
  const alert = page.getByRole('alert')
  await page.getByRole('button', { name: 'Скачать' }).click()
  await expect(alert).toContainText('корректную ссылку')
  await single.fill('https://notdeezer.com/artist/27')
  await page.getByRole('button', { name: 'Предпросмотр' }).click()
  await expect(alert).toContainText('Для предпросмотра')
  await page.getByRole('button', { name: 'Скачать' }).click()
  await expect(alert).toContainText('корректную ссылку')
  await expect(single).toHaveValue('https://notdeezer.com/artist/27')
  await single.fill('open.spotify.com/artist/abc')
  await page.getByRole('button', { name: 'Дискография', exact: true }).click()
  await expect(alert).toContainText('Для дискографии')
  await page.getByRole('button', { name: 'Список', exact: true }).click()
  const input = page.getByLabel('Список ссылок для пакетного скачивания')
  const batch = 'https://www.youtube.com/watch?v=video111111\nhttps://example.invalid/not-allowed\ntext'
  await input.fill(batch)
  await page.getByRole('button', { name: /Добавить в очередь/ }).click()
  await expect(alert).toContainText('№ 2, 3')
  await expect(input).toHaveValue(batch)
  expect(requests).toEqual([])

  const valid = 'www.youtube.com/watch?v=video111111\nyoutu.be/abc'
  await page.getByLabel('Тип ссылки').selectOption('youtube')
  await input.fill(valid)
  await page.getByRole('button', { name: /Добавить в очередь/ }).click()
  await expect(alert).toContainText('Домен не разрешён')
  await expect(input).toHaveValue(valid)
  expect(requests).toHaveLength(1)
  await expect(page.getByText('Поставлено в очередь задач:', { exact: false })).toHaveCount(0)
})


test('download queue cancellation, retry and completed cleanup remain independent', async ({ page }) => {
  await mockAuthenticatedSession(page)
  let cancelCalls = 0
  let retryCalls = 0
  let clearCalls = 0
  let jobs = [
    { id: 'job-running', url: 'https://example.test/running', status: 'DOWNLOADING', progress: 35, album_title: 'Running release', artist_name: 'Artist', current_step: 'Downloading', total_tracks: 1, tracks: [], is_backfill: false, is_redownload: false },
    { id: 'job-failed', url: 'https://example.test/failed', status: 'ERROR', progress: 0, album_title: 'Failed release', artist_name: 'Artist', error: 'network failure', total_tracks: 1, tracks: [], is_backfill: false, is_redownload: false },
    { id: 'job-ready', url: 'https://example.test/ready', status: 'READY', progress: 100, album_title: 'Completed release', artist_name: 'Artist', current_step: 'Ready', total_tracks: 1, tracks: [], is_backfill: false, is_redownload: false },
  ]
  await page.route(/\/downloads\/queue\/summary$/, (route) => route.fulfill({
    json: { active_jobs: 1, queued_jobs: 1, completed_jobs: 1, error_jobs: 1, total_jobs: 3, total_tracks: 3, completed_tracks: 1, overall_progress: 35, is_paused: false },
  }))
  await page.route(/\/downloads(?:\?.*)?$/, (route) => {
    if (route.request().resourceType() === 'document') return route.continue()
    if (route.request().method() === 'GET') return route.fulfill({ json: jobs })
    return route.continue()
  })
  await page.route(/\/downloads\/job-running$/, async (route) => {
    if (route.request().method() !== 'DELETE') return route.continue()
    cancelCalls++
    jobs = jobs.map((job) => job.id === 'job-running' ? { ...job, status: 'CANCELLED', current_step: 'Cancelled' } : job)
    return route.fulfill({ json: { job_id: 'job-running', status: 'cancelled' } })
  })
  await page.route(/\/downloads\/job-failed\/retry$/, async (route) => {
    if (route.request().method() !== 'POST') return route.continue()
    retryCalls++
    jobs = jobs.map((job) => job.id === 'job-failed' ? { ...job, status: 'DOWNLOADING', progress: 0, current_step: 'Retrying', error: '' } : job)
    return route.fulfill({ json: jobs.find((job) => job.id === 'job-failed') })
  })
  await page.route(/\/downloads\/clear-completed$/, async (route) => {
    if (route.request().method() !== 'POST') return route.continue()
    clearCalls++
    const before = jobs.length
    jobs = jobs.filter((job) => job.status !== 'READY')
    return route.fulfill({ json: { cleared: before - jobs.length } })
  })

  await page.goto('/downloads')
  await expect(page.getByText('Artist — Running release')).toBeVisible()
  await page.getByRole('button', { name: 'Отмена', exact: true }).click()
  await expect.poll(() => cancelCalls).toBe(1)
  await expect(page.getByText('Artist — Running release')).toBeVisible()

  await page.getByRole('button', { name: 'Повторить', exact: true }).click()
  await expect.poll(() => retryCalls).toBe(1)
  await expect(page.getByRole('heading', { name: 'Artist — Failed release' })).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Очередь задач' })).toHaveCount(0)
  await page.getByRole('button', { name: 'К очереди' }).click()
  await expect(page.getByRole('button', { name: 'Artist — Failed release' })).toBeVisible()

  await page.getByRole('button', { name: 'Очистить завершённые', exact: true }).click()
  await expect.poll(() => clearCalls).toBe(1)
  await expect(page.getByText('Artist — Completed release')).toHaveCount(0)
  await expect(page.getByText('Artist — Running release')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Artist — Failed release' })).toBeVisible()
})

test('completed cleanup removes ready job and keeps active jobs', async ({ page }) => {
  await mockAuthenticatedSession(page)
  const job = { id: 'job-ready', url: 'https://example.test/ready', status: 'READY', progress: 100, album_title: 'Pending release', artist_name: 'Artist', total_tracks: 1, tracks: [], is_backfill: false, is_redownload: false }
  const active = { ...job, id: 'job-active', status: 'DOWNLOADING', album_title: 'Active release' }
  let jobs = [job, active]
  await page.route(/\/downloads\/queue\/summary$/, (route) => route.fulfill({ json: { active_jobs: 0, queued_jobs: 0, completed_jobs: 1, error_jobs: 0, total_jobs: 1, total_tracks: 1, completed_tracks: 1, overall_progress: 100, is_paused: false } }))
  await page.route(/\/downloads(?:\?.*)?$/, (route) => route.request().resourceType() === 'document' ? route.continue() : route.fulfill({ json: jobs }))
  await page.route(/\/downloads\/job-ready(?:\/tracks)?$/, (route) => route.fulfill({ json: route.request().url().endsWith('/tracks') ? { tracks: [] } : job }))
  await page.route(/\/downloads\/clear-completed$/, (route) => {
    jobs = [active]
    return route.fulfill({ json: { cleared: 1 } })
  })

  await page.goto('/downloads')
  await page.getByRole('button', { name: 'Artist — Pending release' }).click()
  await expect(page).toHaveURL(/job=job-ready/)
  await expect(page.getByRole('heading', { name: 'Artist — Pending release' })).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Очередь задач' })).toHaveCount(0)
  await expect(page.getByLabel('Ссылка на трек, альбом, плейлист или артиста')).toHaveCount(0)
  await expect(page.getByText('Artist — Active release')).toHaveCount(0)
  await page.reload()
  await expect(page.getByRole('heading', { name: 'Artist — Pending release' })).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Очередь задач' })).toHaveCount(0)
  await page.getByRole('button', { name: 'К очереди' }).click()
  await expect(page.getByRole('heading', { name: 'Очередь задач' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Artist — Active release' })).toBeVisible()
  await page.getByRole('button', { name: 'Очистить завершённые', exact: true }).click()
  await expect(page.getByRole('status')).toContainText('Очищено завершённых задач: 1')
  await expect(page).not.toHaveURL(/job=job-ready/)
  await expect(page.getByRole('button', { name: 'Artist — Pending release' })).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Artist — Active release' })).toBeVisible()
})

test('ready job can be deleted individually', async ({ page }) => {
  await mockAuthenticatedSession(page)
  const job = { id: 'job-ready', url: 'https://example.test/ready', status: 'READY', progress: 100, album_title: 'Ready release', artist_name: 'Artist', total_tracks: 1, tracks: [], is_backfill: false, is_redownload: false }
  let jobs = [job]
  await page.route(/\/downloads\/queue\/summary$/, (route) => route.fulfill({ json: { active_jobs: 0, queued_jobs: 0, completed_jobs: jobs.length, error_jobs: 0, total_jobs: jobs.length, total_tracks: 1, completed_tracks: 1, overall_progress: 100, is_paused: false } }))
  await page.route(/\/downloads(?:\?.*)?$/, (route) => route.request().resourceType() === 'document' ? route.continue() : route.fulfill({ json: jobs }))
  await page.route(/\/downloads\/job-ready$/, (route) => {
    if (route.request().method() !== 'DELETE') return route.fulfill({ json: job })
    jobs = []
    return route.fulfill({ json: { status: 'deleted' } })
  })

  await page.goto('/downloads')
  await page.locator('.dl-queue-row').getByRole('button', { name: 'Удалить' }).click()
  await expect(page.getByRole('button', { name: 'Artist — Ready release' })).toHaveCount(0)
})

test('redownload confirmation remains recoverable after replacement API failure', async ({ page }) => {
  await mockAuthenticatedSession(page)
  let attempts = 0
  let confirmed = false
  const job = {
    id: 'job-redownload',
    url: 'https://example.test/redownload',
    status: 'READY',
    progress: 100,
    album_title: 'Release to replace',
    artist_name: 'Artist',
    current_step: 'Ready',
    total_tracks: 1,
    is_backfill: false,
    is_redownload: true,
    confirmed_redownload_tracks: [],
    tracks: [{
      track_id: 'track-1',
      title: 'Replace this track',
      status: 'ready',
      converted_path: 'tmp_downloads/job-redownload/converted/01.mp3',
      track_number: 1,
      disc_number: 1,
    }],
  }
  await page.route(/\/downloads\/queue\/summary$/, (route) => route.fulfill({
    json: { active_jobs: 0, queued_jobs: 0, completed_jobs: 1, error_jobs: 0, total_jobs: 1, total_tracks: 1, completed_tracks: 1, overall_progress: 100, is_paused: false },
  }))
  await page.route(/\/downloads(?:\?.*)?$/, (route) => {
    if (route.request().resourceType() === 'document') return route.continue()
    return route.fulfill({ json: [confirmed ? { ...job, confirmed_redownload_tracks: ['track-1'] } : job] })
  })
  await page.route(/\/files\/redownload\/job-redownload\/confirm$/, async (route) => {
    attempts++
    if (attempts === 1) {
      return route.fulfill({ status: 500, contentType: 'application/json', body: JSON.stringify({ error: 'simulated replacement failure' }) })
    }
    confirmed = true
    return route.fulfill({ json: { results: [{ track_id: 'track-1', error: null }], updated_count: 1 } })
  })

  await page.goto('/downloads')
  await page.getByRole('button', { name: 'Подтвердить замену', exact: true }).click()
  const dialog = page.getByRole('dialog', { name: 'Подтверждение замены файлов' })
  await expect(dialog).toBeVisible()
  await dialog.getByRole('button', { name: 'Принять выбранные (1)' }).click()
  await expect(dialog.getByRole('alert')).toContainText('simulated replacement failure')
  await expect(dialog).toBeVisible()
  await expect(dialog.getByRole('button', { name: 'Принять выбранные (1)' })).toBeEnabled()
  await dialog.getByRole('button', { name: 'Принять выбранные (1)' }).click()
  await expect.poll(() => attempts).toBe(2)
  await expect(dialog).toBeHidden()
})


test('track source picker ignores stale search results and recovers preview and version-switch errors', async ({ page }) => {
  await mockAuthenticatedSession(page)
  const jobId = 'job-preview'
  const stagedPath = 'tmp_downloads/' + jobId + '/converted/01.mp3'
  const staleCandidate = { id: 'stale', url: 'https://example.test/stale', source: 'youtube', title: 'Stale candidate', duration: 180, delta_seconds: 0, score: 90, uploader: 'Artist' }
  const freshCandidate = { id: 'fresh', url: 'https://example.test/fresh', source: 'youtube', title: 'Fresh candidate', duration: 180, delta_seconds: 0, score: 95, uploader: 'Artist' }
  let currentTrack: Record<string, unknown> = {
    track_id: 'track-1', title: 'Song', artist: 'Artist', track_number: 1, disc_number: 1,
    duration: 180, status: 'ready', converted_path: stagedPath, candidates: [], quick_listen_spots: [],
  }
  let switchCalls = 0
  const searchPolicies: string[] = []
  const job = {
    id: jobId, status: 'READY', progress: 100, album_title: 'Release', artist_name: 'Artist',
    total_tracks: 1, is_backfill: false, is_redownload: false,
  }
  await page.route(/\/downloads\/queue\/summary$/, (route) => route.fulfill({
    json: { active_jobs: 0, queued_jobs: 0, completed_jobs: 1, error_jobs: 0, total_jobs: 1, total_tracks: 1, completed_tracks: 1, overall_progress: 100, is_paused: false },
  }))
  await page.route(/\/downloads(?:\?.*)?$/, (route) => {
    if (route.request().resourceType() === 'document') return route.continue()
    return route.fulfill({ json: [job] })
  })
  await page.route(/\/downloads\/job-preview\/tracks$/, (route) => route.fulfill({
    json: { job_id: jobId, is_backfill: false, target_album_path: 'Artist/Release', tracks: [currentTrack] },
  }))
  await page.route(/\/api\/stream\?path=/, (route) => route.fulfill({
    status: 500, contentType: 'audio/mpeg', body: 'stream unavailable',
  }))
  await page.route(/\/api\/downloads\/candidates/, async (route) => {
    const policy = new URL(route.request().url()).searchParams.get('version_policy') ?? ''
    searchPolicies.push(policy)
    if (policy === 'release') {
      await new Promise((resolve) => setTimeout(resolve, 180))
      try { await route.fulfill({ json: { candidates: [staleCandidate] } }) } catch { /* request was aborted by a newer search */ }
      return
    }
    return route.fulfill({ json: { candidates: [freshCandidate] } })
  })
  await page.route(/\/api\/downloads\/preview/, (route) => route.fulfill({
    status: 502, contentType: 'application/json', body: JSON.stringify({ error: 'preview stream unavailable' }),
  }))
  await page.route(/\/api\/downloads\/tracks\/track-1\/switch-version$/, async (route) => {
    switchCalls++
    const body = route.request().postDataJSON() as { job_id: string; target_url: string; version_policy: string }
    expect(body).toMatchObject({ job_id: jobId, target_url: freshCandidate.url, version_policy: 'uncensored' })
    if (switchCalls === 1) {
      return route.fulfill({ status: 500, contentType: 'application/json', body: JSON.stringify({ error: 'switch failed' }) })
    }
    currentTrack = { ...currentTrack, audio_source_url: freshCandidate.url, version_status: 'uncensored' }
    return route.fulfill({ json: { success: true, track_id: 'track-1' } })
  })

  await page.goto('/downloads?job=' + jobId)
  await expect(page.getByRole('button', { name: 'Слушать трек: Song' })).toBeVisible()
  await page.getByRole('button', { name: 'Слушать трек: Song' }).click()
  await expect(page.getByRole('alert').filter({ hasText: /Ошибка потокового воспроизведения файла|Не удалось воспроизвести скачанный файл/ })).toBeVisible()

  await page.getByRole('button', { name: 'Выбрать источник: Song' }).click()
  const dialog = page.getByRole('dialog', { name: 'Выбор источника дорожки' })
  await expect(dialog).toBeVisible()
  await dialog.getByLabel('Политика версии').selectOption('uncensored')
  await expect(dialog.getByText('Fresh candidate')).toBeVisible()
  await expect(dialog.getByText('Stale candidate')).toHaveCount(0)
  expect(searchPolicies).toContain('release')
  expect(searchPolicies).toContain('uncensored')

  await dialog.getByRole('button', { name: 'Предпрослушать Fresh candidate' }).click()
  await expect(dialog.getByRole('alert').filter({ hasText: 'preview stream unavailable' })).toBeVisible()

  await dialog.getByRole('button', { name: 'Выбрать', exact: true }).click()
  await expect(dialog.getByRole('alert').filter({ hasText: 'switch failed' })).toBeVisible()
  await expect(dialog).toBeVisible()
  await dialog.getByRole('button', { name: 'Выбрать', exact: true }).click()
  await expect.poll(() => switchCalls).toBe(2)
  await expect(dialog).toBeHidden()
  await expect(page.getByRole('button', { name: 'Сменить источник: Song' })).toBeVisible()

  await page.reload()
  await expect(page.getByRole('button', { name: 'Сменить источник: Song' })).toBeVisible()
})

test('manual backfill source stays bound to its selected position after reload', async ({ page }) => {
  await mockAuthenticatedSession(page)
  const jobId = 'job-backfill-source'
  const chosenUrl = 'https://soundcloud.com/artist/second'
  let bound: { trackId: string; jobId: string; targetUrl: string } | null = null
  const tracks = [
    { track_id: 'track-first', title: 'First', artist: 'Artist', track_number: 1, disc_number: 1, duration: 180, status: 'waiting_source', audio_source_url: '' },
    { track_id: 'track-second', title: 'Second', artist: 'Artist', track_number: 2, disc_number: 1, duration: 180, status: 'waiting_source', audio_source_url: '' },
  ]
  const job = () => ({
    id: jobId, status: 'WAITING_SOURCE', progress: 0, album_title: 'Release', artist_name: 'Artist',
    total_tracks: 2, completed_tracks: 0, is_backfill: true, is_redownload: false,
    target_album_path: 'Artist/Release', tracks,
  })
  await page.route(/\/downloads\/queue\/summary$/, (route) => route.fulfill({ json: {
    active_jobs: 0, queued_jobs: 1, completed_jobs: 0, error_jobs: 0, total_jobs: 1,
    total_tracks: 2, completed_tracks: 0, overall_progress: 0, is_paused: false,
  } }))
  await page.route(/\/downloads(?:\?.*)?$/, (route) => {
    if (route.request().resourceType() === 'document') return route.continue()
    return route.fulfill({ json: [job()] })
  })
  await page.route(new RegExp(`/downloads/${jobId}$`), (route) => route.fulfill({ json: job() }))
  await page.route(/\/api\/downloads\/candidates/, (route) => route.fulfill({ json: { candidates: [] } }))
  await page.route(/\/api\/downloads\/tracks\/track-second\/switch-version$/, (route) => {
    const body = route.request().postDataJSON() as { job_id: string; target_url: string }
    bound = { trackId: 'track-second', jobId: body.job_id, targetUrl: body.target_url }
    tracks[1] = { ...tracks[1], audio_source_url: chosenUrl, status: 'queued' }
    return route.fulfill({ json: { success: true, track_id: 'track-second' } })
  })

  await page.goto('/downloads?job=' + jobId)
  await page.getByRole('button', { name: 'Выбрать источник: Second' }).click()
  const dialog = page.getByRole('dialog', { name: 'Выбор источника дорожки' })
  await dialog.getByRole('tab', { name: 'Прямая ссылка' }).click()
  await dialog.getByLabel('Прямая ссылка на трек (YouTube, YouTube Music, SoundCloud или Bandcamp)').fill(chosenUrl)
  await dialog.getByRole('button', { name: 'Привязать и скачать' }).click()
  await expect(dialog).toBeHidden()
  expect(bound).toEqual({ trackId: 'track-second', jobId, targetUrl: chosenUrl })

  await page.reload()
  await expect(page.getByRole('button', { name: 'Сменить источник: Second' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Выбрать источник: First' })).toBeVisible()
})
