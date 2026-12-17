// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, test, vi } from 'vitest'
import { App } from '../../app/App'
import {
  buildDirectImportPayload,
  isArtistUrl,
  normalizeSingleUrlInput,
  parseBatchUrls,
  sortQueueJobs,
} from './index'
import type { DownloadJob, DownloadTracksResponse } from '../../shared/api'
import { TrackItemView } from './components/TrackItemView'
import { DownloadForm } from './components/DownloadForm'
import { isDownloadUrl, supportsDiscography } from './utils/formatters'

afterEach(() => {
  cleanup()
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

function makeJob(overrides: Partial<DownloadJob> = {}): DownloadJob {
  return {
    id: 'job-1',
    status: 'READY',
    source: 'deezer',
    url: 'https://www.deezer.com/album/1',
    progress: 100,
    current_step: 'Готово к импорту',
    total_tracks: 1,
    completed_tracks: 1,
    is_backfill: false,
    created_at: '2026-12-03T10:00:00Z',
    album_title: 'Discovery',
    artist_name: 'Daft Punk',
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
        audio_source_url: 'https://soundcloud.com/daft/one-more-time',
        converted_path: 'job-1/converted/01.mp3',
        status: 'ready',
        version_status: 'marked',
        source_audio: {
          source_codec: 'aac',
          source_bitrate: 256000,
          spectral_rolloff_hz: 19400,
        },
      },
    ],
    ...overrides,
  }
}

function makeSummary(overrides: Record<string, unknown> = {}) {
  return {
    active_jobs: 0,
    queued_jobs: 0,
    completed_jobs: 1,
    error_jobs: 0,
    total_tracks: 1,
    completed_tracks: 1,
    overall_progress: 100,
    is_paused: false,
    ...overrides,
  }
}

function renderDownloader(initialEntry = '/downloads') {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  return render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter initialEntries={[initialEntry]}>
        <App />
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

test('hides the old staged audio after a source switch until the replacement is ready', () => {
  const readyJob = makeJob()
  const readyTrack = {
    ...readyJob.tracks![0],
    quick_listen_spots: [{ time_sec: 10, time_str: '0:10', word: 'test' }],
  }
  const props = {
    job: readyJob,
    index: 0,
    isVersionsOpen: false,
    onToggleVersions: vi.fn(),
    onOpenSourcePicker: vi.fn(),
    onSwitchVersion: vi.fn(),
    switchingTrackId: null,
    previewingUrl: null,
    loadingPreviewUrl: null,
    onTogglePreview: vi.fn(),
  }
  const view = render(<TrackItemView {...props} track={readyTrack} />)
  expect(screen.getByRole('button', { name: 'Слушать трек: One More Time' })).toBeTruthy()
  expect(screen.getByRole('button', { name: /Прослушать отрывок/ })).toBeTruthy()

  view.rerender(<TrackItemView {...props} track={{ ...readyTrack, status: 'pending', audio_source_url: 'https://soundcloud.com/new/source' }} />)
  expect(screen.queryByRole('button', { name: 'Слушать трек: One More Time' })).toBeNull()
  expect(screen.queryByRole('button', { name: /Прослушать отрывок/ })).toBeNull()
  expect(view.container.querySelector('audio')).toBeNull()
})

describe('downloader utilities', () => {
  test('normalizes single URL, iframe src, protocol, and multi-URL batch detection', () => {
    expect(
      normalizeSingleUrlInput('<iframe src="//music.yandex.ru/iframe/#album/123"></iframe>'),
    ).toEqual({
      url: 'https://music.yandex.ru/iframe/#album/123',
      batchUrls: null,
    })

    expect(normalizeSingleUrlInput('deezer.com/album/302127')).toEqual({
      url: 'https://deezer.com/album/302127',
      batchUrls: null,
    })

    const multi = normalizeSingleUrlInput('https://deezer.com/album/1\nhttps://soundcloud.com/a/b')
    expect(multi.batchUrls).toEqual(['https://deezer.com/album/1', 'https://soundcloud.com/a/b'])
    expect(parseBatchUrls('deezer.com/album/1, soundcloud.com/a/b')).toEqual([
      'https://deezer.com/album/1',
      'https://soundcloud.com/a/b',
    ])
  })

  test('detects artist URLs across supported providers', () => {
    expect(isArtistUrl('https://www.deezer.com/en/artist/27')).toBe(true)
    expect(isArtistUrl('https://music.yandex.ru/artist/12345')).toBe(true)
    expect(isArtistUrl('https://music.youtube.com/@daftpunk')).toBe(true)
    expect(isArtistUrl('https://music.apple.com/us/artist/daft-punk/5468295')).toBe(true)
    expect(isArtistUrl('https://open.spotify.com/artist/4tZwfgrHOc3mvqYlEYSvVi')).toBe(true)
    expect(isArtistUrl('https://www.deezer.com/album/302127')).toBe(false)
  })

  test('sorts queue jobs deterministically by status priority then created_at desc', () => {
    const queued = makeJob({ id: 'a', status: 'QUEUED', created_at: '2026-12-03T10:00:00Z' })
    const downloading = makeJob({ id: 'b', status: 'DOWNLOADING', created_at: '2026-12-03T11:00:00Z' })
    const ready = makeJob({ id: 'c', status: 'READY', created_at: '2026-12-03T12:00:00Z' })
    const err = makeJob({ id: 'd', status: 'ERROR', created_at: '2026-12-03T13:00:00Z' })
    expect(sortQueueJobs([err, ready, downloading, queued]).map((j) => j.id)).toEqual([
      'a',
      'b',
      'c',
      'd',
    ])
  })

  test('builds direct import payload for regular and backfill jobs', () => {
    const regularTracks: DownloadTracksResponse = {
      job_id: 'job-1',
      album_artist: 'Daft Punk',
      album: 'Discovery',
      year: 2001,
      genre: 'Electronic',
      disc_total: 1,
      track_total: 1,
      tracks: makeJob().tracks ?? [],
      is_backfill: false,
    }
    const regular = buildDirectImportPayload('job-1', regularTracks)
    expect(regular.payload.reorganize).toBe(true)
    expect(regular.payload.source_dir).toBe('tmp_downloads/job-1/converted')
    expect(regular.payload.target_album_path).toBeUndefined()

    const backfill = buildDirectImportPayload('job-2', {
      ...regularTracks,
      job_id: 'job-2',
      is_backfill: true,
      target_album_path: 'Daft Punk - Discovery',
    })
    expect(backfill.payload.target_album_path).toBe('Daft Punk - Discovery')
    expect(backfill.payload.source_dir).toBeUndefined()
    expect(backfill.payload.tracks?.[0]?.path).toBe('tmp_downloads/job-1/converted/01.mp3')
  })
})

test.each(['single', 'batch'] as const)('shows advertised audio and catalog sources without Yandex in %s mode', (mode) => {
  render(
    <DownloadForm
      isAdmin={false}
      mode={mode}
      onModeChange={vi.fn()}
      url=""
      onUrlChange={vi.fn()}
      batchText=""
      onBatchTextChange={vi.fn()}
      source="auto"
      onSourceChange={vi.fn()}
      isSubmitting={false}
      isLoadingPreflight={false}
      isLoadingDiscography={false}
      onSubmitSingle={vi.fn()}
      onSubmitBatch={vi.fn()}
      onOpenPreflight={vi.fn()}
      onOpenDiscography={vi.fn()}
      onOpenRedownload={vi.fn()}
      onFeedback={vi.fn()}
    />,
  )

  const sourceSelect = screen.getByRole('combobox', { name: 'Тип ссылки' })
  const audioSources = sourceSelect.querySelector('optgroup[label="Прямые аудиоисточники"]')
  const catalogSources = sourceSelect.querySelector('optgroup[label="Каталоги (треклист и метаданные)"]')

  expect(audioSources?.textContent).toContain('SoundCloud')
  expect(audioSources?.textContent).toContain('YouTube / YT Music')
  expect(audioSources?.textContent).toContain('Bandcamp')
  expect(catalogSources?.textContent).toContain('Deezer')
  expect(screen.queryByRole('option', { name: 'Яндекс Музыка' })).toBeNull()
  expect(sourceSelect.querySelector('option[value="yandex"]')).toBeNull()
  expect(screen.queryByRole('option', { name: 'Spotify' })).toBeNull()
  expect(screen.queryByRole('option', { name: 'Apple Music' })).toBeNull()
  expect(screen.getByPlaceholderText(mode === 'single' ? /Bandcamp, Deezer/ : /artist\.bandcamp\.com/)).toBeTruthy()
  expect(screen.queryByPlaceholderText(/Яндекс Музыка|music\.yandex\.ru/)).toBeNull()
})

describe('DownloadsPage integration with mocked API', () => {
  test('does not fire protected downloader requests when unauthenticated', async () => {
    const fetchMock = vi.fn(async (input: string) => {
      if (input === '/api/auth/me') {
        return new Response(JSON.stringify({ authenticated: false, login: '' }), {
          headers: { 'Content-Type': 'application/json' },
        })
      }
      return new Response('unexpected', { status: 500 })
    })
    vi.stubGlobal('fetch', fetchMock)

    renderDownloader('/downloads')

    expect(await screen.findByRole('heading', { name: 'Загрузки' })).toBeTruthy()
    expect(await screen.findByText('Для раздела «Загрузки» требуется вход.')).toBeTruthy()
    expect(screen.getByRole('link', { name: 'Перейти ко входу' })).toBeTruthy()
    expect(fetchMock).toHaveBeenCalledTimes(1)
    expect(fetchMock).toHaveBeenCalledWith('/api/auth/me', expect.anything())
  })

  test('executes direct import in exact order and only marks imported on complete batch result', async () => {
    const calls: string[] = []
    const job = makeJob()

    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: string, init?: RequestInit) => {
        const method = init?.method ?? 'GET'
        calls.push(`${method} ${input}`)

        if (input === '/api/auth/me') {
          return new Response(JSON.stringify({ authenticated: true, login: 'admin', email: 'admin@example.test', role: 'admin' }), {
            headers: { 'Content-Type': 'application/json' },
          })
        }
        if (input === '/downloads/queue/summary') {
          return new Response(JSON.stringify(makeSummary()), {
            headers: { 'Content-Type': 'application/json' },
          })
        }
        if (input === '/downloads' && method === 'GET') {
          return new Response(JSON.stringify([job]), {
            headers: { 'Content-Type': 'application/json' },
          })
        }
        if (input === '/downloads/job-1' && method === 'GET') {
          return new Response(JSON.stringify(job), {
            headers: { 'Content-Type': 'application/json' },
          })
        }
        if (input === '/downloads/job-1/tracks') {
          return new Response(
            JSON.stringify({
              job_id: 'job-1',
              album_artist: 'Daft Punk',
              album: 'Discovery',
              year: 2001,
              genre: 'Electronic',
              disc_total: 1,
              track_total: 1,
              tracks: job.tracks,
              is_backfill: false,
            }),
            { headers: { 'Content-Type': 'application/json' } },
          )
        }
        if (input === '/tags/batch' && method === 'POST') {
          const parsed = JSON.parse(String(init?.body)) as { reorganize?: boolean }
          expect(parsed.reorganize).toBe(true)
          return new Response(
            JSON.stringify({
              success: true,
              destination_dir: 'Daft Punk - Discovery',
              tracks: [],
              track_results: [{ source_path: 'job-1/converted/01.mp3', status: 'moved' }],
            }),
            { headers: { 'Content-Type': 'application/json' } },
          )
        }
        if (input === '/downloads/job-1?imported=true' && method === 'DELETE') {
          return new Response(JSON.stringify({ status: 'deleted', job_id: 'job-1' }), {
            headers: { 'Content-Type': 'application/json' },
          })
        }
        return new Response('not found', { status: 404 })
      }),
    )

    renderDownloader('/downloads?job=job-1')

    expect(await screen.findByText('One More Time')).toBeTruthy()
    expect(screen.getByText(/AAC · 256 кбит\/с · Rolloff 19,4 кГц/)).toBeTruthy()

    const editorLink = screen.getByRole('link', { name: 'Открыть в редакторе тегов' })
    expect(editorLink.getAttribute('href')).toBe('/library/staging?job=job-1')

    fireEvent.click(screen.getByRole('button', { name: 'Принять в медиатеку' }))

    await waitFor(() => {
      expect(screen.getByRole('status').textContent).toContain('Релиз успешно принят в медиатеку!')
    })

    const batchIdx = calls.indexOf('POST /tags/batch')
    const deleteIdx = calls.indexOf('DELETE /downloads/job-1?imported=true')
    expect(batchIdx).toBeGreaterThan(-1)
    expect(deleteIdx).toBeGreaterThan(batchIdx)
  })

  test('does not mark imported when /tags/batch reports partial failure (success: false)', async () => {
    const calls: string[] = []
    const job = makeJob()
    let batchAttempted = false

    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: string, init?: RequestInit) => {
        const method = init?.method ?? 'GET'
        calls.push(`${method} ${input}`)

        if (input === '/api/auth/me') {
          return new Response(JSON.stringify({ authenticated: true, login: 'admin', email: 'admin@example.test', role: 'admin' }), {
            headers: { 'Content-Type': 'application/json' },
          })
        }
        if (input === '/downloads/queue/summary') {
          return new Response(JSON.stringify(makeSummary()), {
            headers: { 'Content-Type': 'application/json' },
          })
        }
        if (input === '/downloads' && method === 'GET') {
          return new Response(JSON.stringify([job]), {
            headers: { 'Content-Type': 'application/json' },
          })
        }
        if (input === '/downloads/job-1' && method === 'GET') {
          return new Response(JSON.stringify(job), {
            headers: { 'Content-Type': 'application/json' },
          })
        }
        if (input === '/downloads/job-1/tracks') {
          return new Response(
            JSON.stringify({
              job_id: 'job-1',
              album_artist: 'Daft Punk',
              album: 'Discovery',
              disc_total: 1,
              track_total: 1,
              tracks: batchAttempted ? [] : job.tracks,
              is_backfill: false,
            }),
            { headers: { 'Content-Type': 'application/json' } },
          )
        }
        if (input === '/tags/batch' && method === 'POST') {
          batchAttempted = true
          return new Response(
            JSON.stringify({
              success: false,
              destination_dir: 'Daft Punk - Discovery',
              tracks: [],
              track_results: [],
            }),
            { headers: { 'Content-Type': 'application/json' } },
          )
        }
        return new Response('not found', { status: 404 })
      }),
    )

    renderDownloader('/downloads?job=job-1')
    expect(await screen.findByText('One More Time')).toBeTruthy()

    fireEvent.click(screen.getByRole('button', { name: 'Принять в медиатеку' }))

    await waitFor(() => {
      expect(screen.getByRole('alert').textContent).toContain('Ошибка сохранения')
    })
    fireEvent.click(screen.getByRole('button', { name: 'Принять в медиатеку' }))
    await waitFor(() => {
      expect(screen.getByRole('alert').textContent).toContain('Не все дорожки перенесены')
    })
    expect(calls.some((call) => call.includes('imported=true'))).toBe(false)
  })

  test('displays HTTP 400 on unknown retry without misrepresenting as 404 and handles 404 on missing job', async () => {
    const errorJob = makeJob({ id: 'missing-job', status: 'ERROR', error: 'download failed' })

    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: string, init?: RequestInit) => {
        const method = init?.method ?? 'GET'
        if (input === '/api/auth/me') {
          return new Response(JSON.stringify({ authenticated: true, login: 'admin', email: 'admin@example.test', role: 'admin' }), {
            headers: { 'Content-Type': 'application/json' },
          })
        }
        if (input === '/downloads/queue/summary') {
          return new Response(JSON.stringify(makeSummary({ error_jobs: 1, completed_jobs: 0 })), {
            headers: { 'Content-Type': 'application/json' },
          })
        }
        if (input === '/downloads' && method === 'GET') {
          return new Response(JSON.stringify([errorJob]), {
            headers: { 'Content-Type': 'application/json' },
          })
        }
        if (input === '/downloads/unknown-id' && method === 'GET') {
          return new Response(JSON.stringify({ error: 'job not found' }), {
            status: 404,
            headers: { 'Content-Type': 'application/json' },
          })
        }
        if (input === '/downloads/missing-job/retry' && method === 'POST') {
          return new Response(JSON.stringify({ error: 'задача missing-job не найдена' }), {
            status: 400,
            headers: { 'Content-Type': 'application/json' },
          })
        }
        return new Response('not found', { status: 404 })
      }),
    )

    renderDownloader('/downloads?job=unknown-id')

    await waitFor(() => {
      expect(screen.getByRole('alert').textContent).toContain('HTTP 404')
    })

    expect(screen.queryByRole('heading', { name: 'Очередь задач' })).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'К очереди' }))
    expect(await screen.findByRole('heading', { name: 'Очередь задач' })).toBeTruthy()
    fireEvent.click(await screen.findByRole('button', { name: 'Повторить' }))

    await waitFor(() => {
      const alerts = screen.getAllByRole('alert')
      expect(alerts.some((el) => el.textContent?.includes('HTTP 400'))).toBe(true)
    })
  })

  test('aborts in-flight preflight request when user closes the modal', async () => {
    let capturedSignal: AbortSignal | undefined

    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: string, init?: RequestInit) => {
        if (input === '/api/auth/me') {
          return new Response(JSON.stringify({ authenticated: true, login: 'admin', email: 'admin@example.test', role: 'admin' }), {
            headers: { 'Content-Type': 'application/json' },
          })
        }
        if (input === '/downloads/queue/summary') {
          return new Response(JSON.stringify(makeSummary({ completed_jobs: 0, total_tracks: 0 })), {
            headers: { 'Content-Type': 'application/json' },
          })
        }
        if (input === '/downloads') {
          return new Response(JSON.stringify([]), {
            headers: { 'Content-Type': 'application/json' },
          })
        }
        if (input === '/downloads/preflight') {
          capturedSignal = init?.signal ?? undefined
          return new Promise<Response>(() => undefined)
        }
        return new Response('not found', { status: 404 })
      }),
    )

    renderDownloader('/downloads')

    const urlInput = await screen.findByLabelText('Ссылка на трек, альбом, плейлист или артиста')
    fireEvent.change(urlInput, { target: { value: 'https://www.deezer.com/album/302127' } })

    fireEvent.click(screen.getByRole('button', { name: 'Предпросмотр' }))

    await waitFor(() => {
      expect(screen.getByRole('dialog')).toBeTruthy()
    })
    expect(capturedSignal?.aborted).toBe(false)

    fireEvent.click(screen.getByRole('button', { name: 'Закрыть' }))
    expect(capturedSignal?.aborted).toBe(true)
  })

  test('handles explicit redownload request confirmation and replacement confirmation', async () => {
    const redownloadJob = makeJob({
      id: 'rd-1',
      status: 'READY',
      source: 'redownload',
      is_redownload: true,
      confirmed_redownload_tracks: [],
    })

    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: string, init?: RequestInit) => {
        const method = init?.method ?? 'GET'
        if (input === '/api/auth/me') {
          return new Response(JSON.stringify({ authenticated: true, login: 'admin', email: 'admin@example.test', role: 'admin' }), {
            headers: { 'Content-Type': 'application/json' },
          })
        }
        if (input === '/downloads/queue/summary') {
          return new Response(JSON.stringify(makeSummary()), {
            headers: { 'Content-Type': 'application/json' },
          })
        }
        if (input === '/downloads' && method === 'GET') {
          return new Response(JSON.stringify([redownloadJob]), {
            headers: { 'Content-Type': 'application/json' },
          })
        }
        if (input === '/downloads/rd-1' && method === 'GET') {
          return new Response(JSON.stringify(redownloadJob), {
            headers: { 'Content-Type': 'application/json' },
          })
        }
        if (input === '/downloads/rd-1/tracks') {
          return new Response(
            JSON.stringify({
              job_id: 'rd-1',
              album_artist: 'Daft Punk',
              album: 'Discovery',
              disc_total: 1,
              track_total: 1,
              tracks: redownloadJob.tracks,
            }),
            { headers: { 'Content-Type': 'application/json' } },
          )
        }
        if (input === '/files/redownload' && method === 'POST') {
          return new Response(
            JSON.stringify({
              success: true,
              message: 'Поставлено в очередь',
              job_id: 'rd-1',
              source_url: 'https://soundcloud.com/daft/one-more-time',
              deleted: false,
              type: 'track',
            }),
            { headers: { 'Content-Type': 'application/json' } },
          )
        }
        if (input === '/files/redownload/rd-1/confirm' && method === 'POST') {
          return new Response(
            JSON.stringify({
              results: [{ track_id: 'tr-1', path: 'Daft Punk - Discovery/01. One More Time.mp3' }],
            }),
            { headers: { 'Content-Type': 'application/json' } },
          )
        }
        return new Response('not found', { status: 404 })
      }),
    )

    renderDownloader('/downloads')

    fireEvent.click(await screen.findByRole('button', { name: /Повторная из медиатеки/ }))
    fireEvent.change(
      screen.getByLabelText('Относительный путь файла или папки альбома в медиатеке'),
      { target: { value: 'Daft Punk - Discovery/01. One More Time.mp3' } },
    )
    fireEvent.click(screen.getByRole('button', { name: 'Продолжить к подтверждению' }))
    expect(screen.getByText(/Исходные файлы в медиатеке не удаляются/)).toBeTruthy()
    fireEvent.click(screen.getByRole('button', { name: 'Скачать заново' }))

    await waitFor(() => {
      expect(screen.getByRole('button', { name: /Подтвердить замену \(1\)/ })).toBeTruthy()
    })

    fireEvent.click(screen.getByRole('button', { name: /Подтвердить замену \(1\)/ }))
    expect(await screen.findByRole('dialog', { name: 'Подтверждение замены файлов' })).toBeTruthy()
    fireEvent.click(screen.getByRole('button', { name: /Принять выбранные \(1\)/ }))

    await waitFor(() => {
      expect(screen.getByRole('status').textContent).toContain('Сохранено дорожек в медиатеку: 1')
    })
  })

  test('retries partial direct import with only remaining tracks before finishing import', async () => {
    const partialJob = makeJob({
      id: 'job-1',
      status: 'READY',
      total_tracks: 2,
      completed_tracks: 2,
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
          audio_source_url: 'https://soundcloud.com/daft/one-more-time',
          converted_path: 'job-1/converted/01.mp3',
          status: 'ready',
        },
        {
          track_id: 'tr-2',
          track_number: 2,
          disc_number: 1,
          title: 'Aerodynamic',
          artist: 'Daft Punk',
          album: 'Discovery',
          album_artist: 'Daft Punk',
          duration: 212,
          audio_source_url: 'https://soundcloud.com/daft/aerodynamic',
          converted_path: 'job-1/converted/02.mp3',
          status: 'ready',
        },
      ],
    })

    const batchPayloads: Array<{ tracks?: Array<{ path: string }> }> = []
    let finishCalls = 0
    let batchAttempt = 0
    let jobDeleted = false

    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: string, init?: RequestInit) => {
        const method = init?.method ?? 'GET'
        if (input === '/api/auth/me') {
          return new Response(JSON.stringify({ authenticated: true, login: 'admin', email: 'admin@example.test', role: 'admin' }), {
            headers: { 'Content-Type': 'application/json' },
          })
        }
        if (input === '/downloads/queue/summary') {
          return new Response(JSON.stringify(makeSummary({ completed_jobs: jobDeleted ? 0 : 1 })), {
            headers: { 'Content-Type': 'application/json' },
          })
        }
        if (input === '/downloads' && method === 'GET') {
          return new Response(JSON.stringify(jobDeleted ? [] : [partialJob]), {
            headers: { 'Content-Type': 'application/json' },
          })
        }
        if (input === '/downloads/job-1' && method === 'GET') {
          if (jobDeleted) {
            return new Response(JSON.stringify({ error: 'not found' }), { status: 404 })
          }
          return new Response(JSON.stringify(partialJob), {
            headers: { 'Content-Type': 'application/json' },
          })
        }
        if (input === '/downloads/job-1/tracks' && method === 'GET') {
          // Simulate unchanged track list from server between retries
          const tracksRes: DownloadTracksResponse = {
            job_id: 'job-1',
            album_artist: 'Daft Punk',
            album: 'Discovery',
            disc_total: 1,
            track_total: 2,
            tracks: partialJob.tracks ?? [],
          }
          return new Response(JSON.stringify(tracksRes), {
            headers: { 'Content-Type': 'application/json' },
          })
        }
        if (input === '/tags/batch' && method === 'POST') {
          const parsed = JSON.parse(String(init?.body ?? '{}')) as {
            tracks?: Array<{ path: string }>
          }
          batchPayloads.push(parsed)
          batchAttempt += 1
          if (batchAttempt === 1) {
            return new Response(
              JSON.stringify({
                success: false,
                message: 'Частичный импорт: второй файл занят',
                track_results: [
                  { source_path: 'tmp_downloads/job-1/converted/01.mp3', status: 'moved' },
                  {
                    source_path: 'tmp_downloads/job-1/converted/02.mp3',
                    status: 'failed',
                    error: 'busy',
                  },
                ],
              }),
              { headers: { 'Content-Type': 'application/json' } },
            )
          }
          return new Response(
            JSON.stringify({
              success: true,
              message: 'OK',
              track_results: [
                { source_path: 'tmp_downloads/job-1/converted/02.mp3', status: 'moved' },
              ],
            }),
            { headers: { 'Content-Type': 'application/json' } },
          )
        }
        if (input === '/downloads/job-1?imported=true' && method === 'DELETE') {
          finishCalls += 1
          jobDeleted = true
          return new Response(JSON.stringify({ status: 'deleted', message: 'Импорт завершён' }), {
            headers: { 'Content-Type': 'application/json' },
          })
        }
        return new Response('not found', { status: 404 })
      }),
    )

    renderDownloader('/downloads?job=job-1')

    const importButton = await screen.findByRole('button', { name: 'Принять в медиатеку' })
    fireEvent.click(importButton)

    await waitFor(() => {
      expect(batchPayloads).toHaveLength(1)
    })
    expect(batchPayloads[0]?.tracks?.map((item) => item.path)).toEqual([
      'job-1/converted/01.mp3',
      'job-1/converted/02.mp3',
    ])
    expect(finishCalls).toBe(0)
    await waitFor(() => {
      expect(screen.getByRole('alert').textContent).toContain('02.mp3')
    })

    // Retry direct import: already-moved 01.mp3 must NOT be re-sent even though GET /tracks still lists both.
    fireEvent.click(screen.getByRole('button', { name: 'Принять в медиатеку' }))

    await waitFor(() => {
      expect(finishCalls).toBe(1)
    })
    expect(batchPayloads).toHaveLength(2)
    expect(batchPayloads[1]?.tracks?.map((item) => item.path)).toEqual([
      'job-1/converted/02.mp3',
    ])
  })

  test('resumes queue polling after transient 503 error and stops polling on 401', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true })

    let summaryCalls = 0
    let jobsCalls = 0
    let mode: '503' | '200' | '401' = '503'

    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: string) => {
        if (input === '/api/auth/me') {
          if (mode === '401') {
            return new Response(JSON.stringify({ authenticated: false, login: '' }), {
              headers: { 'Content-Type': 'application/json' },
            })
          }
          return new Response(JSON.stringify({ authenticated: true, login: 'admin', email: 'admin@example.test', role: 'admin' }), {
            headers: { 'Content-Type': 'application/json' },
          })
        }
        if (input === '/downloads/queue/summary') {
          summaryCalls += 1
          if (mode === '503') {
            return new Response(JSON.stringify({ error: 'temporary outage' }), {
              status: 503,
              headers: { 'Content-Type': 'application/json' },
            })
          }
          if (mode === '401') {
            return new Response(JSON.stringify({ error: 'unauthorized' }), {
              status: 401,
              headers: { 'Content-Type': 'application/json' },
            })
          }
          return new Response(JSON.stringify(makeSummary()), {
            headers: { 'Content-Type': 'application/json' },
          })
        }
        if (input === '/downloads') {
          jobsCalls += 1
          if (mode === '503') {
            return new Response(JSON.stringify({ error: 'temporary outage' }), {
              status: 503,
              headers: { 'Content-Type': 'application/json' },
            })
          }
          if (mode === '401') {
            return new Response(JSON.stringify({ error: 'unauthorized' }), {
              status: 401,
              headers: { 'Content-Type': 'application/json' },
            })
          }
          return new Response(JSON.stringify([makeJob({ id: 'recovered-1', album_title: 'Recovered Album' })]), {
            headers: { 'Content-Type': 'application/json' },
          })
        }
        return new Response('not found', { status: 404 })
      }),
    )

    renderDownloader('/downloads')

    // Wait until the 503 error state is committed and polling intervals are armed.
    await screen.findByText(/temporary outage/)
    expect(summaryCalls).toBeGreaterThanOrEqual(1)
    expect(jobsCalls).toBeGreaterThanOrEqual(1)

    // Recover upstream and advance past the 10s idle/error polling interval without clicking Retry.
    mode = '200'
    await act(async () => {
      await vi.advanceTimersByTimeAsync(10_500)
    })

    await waitFor(() => {
      expect(screen.getByText(/Recovered Album/)).toBeTruthy()
    })
    const callsAfterRecovery = summaryCalls

    // Trigger 401 on the next poll: the current route offers sign-in and polling stops.
    mode = '401'
    await act(async () => {
      await vi.advanceTimersByTimeAsync(10_500)
    })

    await waitFor(() => {
      expect(screen.getByText('Для раздела «Загрузки» требуется вход.')).toBeTruthy()
    })
    expect(summaryCalls).toBeGreaterThan(callsAfterRecovery)

    const frozenSummaryCalls = summaryCalls
    const frozenJobsCalls = jobsCalls
    await act(async () => {
      await vi.advanceTimersByTimeAsync(25_000)
    })

    expect(summaryCalls).toBe(frozenSummaryCalls)
    expect(jobsCalls).toBe(frozenJobsCalls)
  })

  test('retries mixed staged and relocated tag_error/index_error tracks in separate requests without false finishImport', async () => {
    const mixedJob = makeJob({
      id: 'job-1',
      status: 'READY',
      total_tracks: 2,
      completed_tracks: 2,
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
          audio_source_url: 'https://soundcloud.com/daft/one-more-time',
          converted_path: 'job-1/converted/01.mp3',
          status: 'ready',
        },
        {
          track_id: 'tr-2',
          track_number: 2,
          disc_number: 1,
          title: 'Aerodynamic',
          artist: 'Daft Punk',
          album: 'Discovery',
          album_artist: 'Daft Punk',
          duration: 212,
          audio_source_url: 'https://soundcloud.com/daft/aerodynamic',
          converted_path: 'job-1/converted/02.mp3',
          status: 'ready',
        },
      ],
    })

    const requestLog: Array<{
      kind: 'batch' | 'finish'
      sourceDir?: string
      paths?: string[]
    }> = []
    let jobDeleted = false

    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: string, init?: RequestInit) => {
        const method = init?.method ?? 'GET'
        if (input === '/api/auth/me') {
          return new Response(JSON.stringify({ authenticated: true, login: 'admin', email: 'admin@example.test', role: 'admin' }), {
            headers: { 'Content-Type': 'application/json' },
          })
        }
        if (input === '/downloads/queue/summary') {
          return new Response(JSON.stringify(makeSummary({ completed_jobs: jobDeleted ? 0 : 1 })), {
            headers: { 'Content-Type': 'application/json' },
          })
        }
        if (input === '/downloads' && method === 'GET') {
          return new Response(JSON.stringify(jobDeleted ? [] : [mixedJob]), {
            headers: { 'Content-Type': 'application/json' },
          })
        }
        if (input === '/downloads/job-1' && method === 'GET') {
          if (jobDeleted) {
            return new Response(JSON.stringify({ error: 'not found' }), { status: 404 })
          }
          return new Response(JSON.stringify(mixedJob), {
            headers: { 'Content-Type': 'application/json' },
          })
        }
        if (input === '/downloads/job-1/tracks' && method === 'GET') {
          const tracksRes: DownloadTracksResponse = {
            job_id: 'job-1',
            album_artist: 'Daft Punk',
            album: 'Discovery',
            disc_total: 1,
            track_total: 2,
            // The real endpoint hides files after they leave tmp_downloads.
            tracks: requestLog.filter((item) => item.kind === 'batch').length === 0
              ? mixedJob.tracks ?? []
              : requestLog.filter((item) => item.kind === 'batch').length === 1
                ? (mixedJob.tracks ?? []).slice(1)
                : [],
          }
          return new Response(JSON.stringify(tracksRes), {
            headers: { 'Content-Type': 'application/json' },
          })
        }
        if (input === '/tags/batch' && method === 'POST') {
          const parsed = JSON.parse(String(init?.body ?? '{}')) as {
            source_dir?: string
            tracks?: Array<{ path: string }>
          }
          const paths = (parsed.tracks ?? []).map((item) => item.path)
          requestLog.push({ kind: 'batch', sourceDir: parsed.source_dir, paths })

          const callIndex = requestLog.filter((item) => item.kind === 'batch').length
          if (callIndex === 1) {
            // Attempt 1: 01.mp3 moved into MUSIC_DIR with tag_error; 02.mp3 failed in staging.
            return new Response(
              JSON.stringify({
                success: false,
                destination_dir: 'Discovery - Daft Punk',
                track_results: [
                  {
                    source_path: 'job-1/converted/01.mp3',
                    status: 'tag_error',
                    destination_path: 'Discovery - Daft Punk/01. One More Time.mp3',
                    error: 'tag write lock',
                  },
                  {
                    source_path: 'job-1/converted/02.mp3',
                    status: 'failed',
                    error: 'busy',
                  },
                ],
              }),
              { headers: { 'Content-Type': 'application/json' } },
            )
          }
          if (callIndex === 2) {
            // Attempt 2 (request 1): staged track 02.mp3 succeeds.
            return new Response(
              JSON.stringify({
                success: true,
                destination_dir: 'Discovery - Daft Punk',
                track_results: [
                  {
                    source_path: 'job-1/converted/02.mp3',
                    status: 'moved',
                    destination_path: 'Discovery - Daft Punk/02. Aerodynamic.mp3',
                  },
                ],
              }),
              { headers: { 'Content-Type': 'application/json' } },
            )
          }
          if (callIndex === 3) {
            // Attempt 2 (request 2): relocated track 01.mp3 hits transient index_error -> must NOT finishImport.
            return new Response(
              JSON.stringify({
                success: false,
                destination_dir: 'Discovery - Daft Punk',
                track_results: [
                  {
                    source_path: 'Discovery - Daft Punk/01. One More Time.mp3',
                    status: 'index_error',
                    destination_path: 'Discovery - Daft Punk/01. One More Time.mp3',
                    error: 'sqlite locked',
                  },
                ],
              }),
              { headers: { 'Content-Type': 'application/json' } },
            )
          }
          // Attempt 3: relocated track 01.mp3 succeeds cleanly.
          return new Response(
            JSON.stringify({
              success: true,
              destination_dir: 'Discovery - Daft Punk',
              track_results: [
                {
                  source_path: 'Discovery - Daft Punk/01. One More Time.mp3',
                  status: 'moved',
                  destination_path: 'Discovery - Daft Punk/01. One More Time.mp3',
                },
              ],
            }),
            { headers: { 'Content-Type': 'application/json' } },
          )
        }
        if (input === '/downloads/job-1?imported=true' && method === 'DELETE') {
          requestLog.push({ kind: 'finish' })
          jobDeleted = true
          return new Response(JSON.stringify({ status: 'deleted', message: 'Импорт завершён' }), {
            headers: { 'Content-Type': 'application/json' },
          })
        }
        return new Response('not found', { status: 404 })
      }),
    )

    renderDownloader('/downloads?job=job-1')

    fireEvent.click(await screen.findByRole('button', { name: 'Принять в медиатеку' }))
    await waitFor(() => {
      expect(screen.getByRole('alert').textContent).toContain('01.mp3')
    })
    expect(requestLog.some((item) => item.kind === 'finish')).toBe(false)

    // The server now lists only staged track 02; track 01 must come from the import progress.
    fireEvent.click(screen.getByRole('button', { name: 'Принять в медиатеку' }))
    await waitFor(() => {
      expect(requestLog.filter((item) => item.kind === 'batch')).toHaveLength(3)
    })
    await waitFor(() => {
      expect(screen.getByRole('alert').textContent).toContain('01. One More Time.mp3')
    })
    expect(requestLog.some((item) => item.kind === 'finish')).toBe(false)

    // The server now lists no tracks. The relocated 01.mp3 still needs a retry before finishImport.
    fireEvent.click(screen.getByRole('button', { name: 'Принять в медиатеку' }))
    await waitFor(() => {
      expect(requestLog.some((item) => item.kind === 'finish')).toBe(true)
    })

    expect(requestLog).toEqual([
      {
        kind: 'batch',
        sourceDir: 'tmp_downloads/job-1/converted',
        paths: ['job-1/converted/01.mp3', 'job-1/converted/02.mp3'],
      },
      {
        kind: 'batch',
        sourceDir: 'tmp_downloads/job-1/converted',
        paths: ['job-1/converted/02.mp3'],
      },
      {
        kind: 'batch',
        sourceDir: 'Discovery - Daft Punk',
        paths: ['Discovery - Daft Punk/01. One More Time.mp3'],
      },
      {
        kind: 'batch',
        sourceDir: 'Discovery - Daft Punk',
        paths: ['Discovery - Daft Punk/01. One More Time.mp3'],
      },
      { kind: 'finish' },
    ])
  })
})

describe('download URL contract', () => {
  test.each([
    'https://www.youtube.com/watch?v=abc&list=xyz', 'music.youtube.com/playlist?list=abc',
    'http://youtu.be/abc', 'soundcloud.com/artist/sets/album', 'on.soundcloud.com/abc',
    '//artist.bandcamp.com/track/name', 'www.deezer.com/en/track/1',
    'deezer.page.link/abc', 'link.deezer.com/s/abc', 'open.spotify.com/album/abcdef',
    'spotify.link/abc', 'music.apple.com/us/album/name/123?i=456',
    ...['ru', 'com', 'by', 'kz', 'uz'].map((region) => 'music.yandex.' + region + '/album/1/track/2'),
  ])('accepts %s', (value) => {
    const normalized = normalizeSingleUrlInput(value)
    expect(normalized.batchUrls).toBeNull()
    expect(isDownloadUrl(normalized.url)).toBe(true)
  })

  test.each([
    '', '   ', 'some text', 'https://', 'https:///youtube.com/watch', 'https://youtu.be:bad/id',
    'ftp://youtube.com/watch', 'magnet:?xt=abc', 'file:///youtube.com', 'https://unknown.example/',
    'youtube.com.example.org/watch', 'notyoutube.com', 'https://youtube.com@evil.example',
    'https://evil.example@youtube.com', 'https://youtube.com/path bad', 'https://youtube.com/%zz',
    '<iframe src="javascript:alert(1)"></iframe>', 'https://youtu.be/' + 'я'.repeat(2048),
  ])('rejects invalid input %#', (value) => {
    expect(isDownloadUrl(normalizeSingleUrlInput(value).url)).toBe(false)
  })

  test('handles multi-line iframe and preserves nested URLs as a single download', () => {
    const iframe = '<iframe\n src="//music.yandex.ru/iframe/#playlist/user/1?a=b&amp;c=d"></iframe>'
    const nested = 'https://w.soundcloud.com/player/?url=https://soundcloud.com/artist/song'
    expect(normalizeSingleUrlInput(iframe)).toEqual({
      url: 'https://music.yandex.ru/iframe/#playlist/user/1?a=b&c=d', batchUrls: null,
    })
    expect(parseBatchUrls(iframe + '\n' + nested)).toEqual([
      'https://music.yandex.ru/iframe/#playlist/user/1?a=b&c=d', nested,
    ])
    expect(normalizeSingleUrlInput(nested).batchUrls).toBeNull()
  })

  test('only routes supported artist paths to discography', () => {
    for (const value of ['www.deezer.com/en-US/artist/1', 'music.apple.com/us/artist/name/123',
      'music.youtube.com/channel/UCabc', 'music.yandex.com/artist/123']) {
      expect(supportsDiscography(value)).toBe(true)
    }
    for (const value of ['open.spotify.com/artist/abc', 'music.yandex.by/artist/123',
      'deezer.com/track/1', 'notdeezer.com/artist/1', 'youtu.be/abc?next=deezer.com/artist/1']) {
      expect(supportsDiscography(value)).toBe(false)
    }
  })
})
