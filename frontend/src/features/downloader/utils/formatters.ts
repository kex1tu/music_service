import type {
  ApiError,
  BatchSaveTagsRequest,
  DownloadJob,
  DownloadJobStatus,
  DownloadTracksResponse,
  MatchEvaluation,
  ResolvedTrack,
  TrackTags,
} from '../../../shared/api'
import type { PipelineStepState, StatusTone } from '../types'

const TERMINAL_JOB_STATUSES: ReadonlySet<DownloadJobStatus> = new Set([
  'READY',
  'PARTIAL_READY',
  'ERROR',
  'CANCELLED',
])

const SOURCE_SELECTION_BUSY_STATUSES: ReadonlySet<DownloadJobStatus> = new Set([
  'QUEUED', 'RESOLVING', 'DOWNLOADING', 'CONVERTING', 'TAGGING',
])

export function isSourceSelectionBusy(status: DownloadJobStatus): boolean {
  return SOURCE_SELECTION_BUSY_STATUSES.has(status)
}

const CONFLICT_NAMES: Record<string, string> = {
  title_mismatch: 'Другое название',
  artist_mismatch: 'Другой исполнитель',
  version_mismatch: 'Другая версия записи',
  duration_mismatch: 'Существенное отличие длительности',
  short_title_mismatch: 'Короткое название не совпало',
  remix_identity_unknown: 'Не подтверждён тот же ремикс',
  version_detail_mismatch: 'Другая редакция версии',
}

export function isTerminalJobStatus(status: DownloadJobStatus | undefined): boolean {
  return status !== undefined && TERMINAL_JOB_STATUSES.has(status)
}

export function formatDuration(seconds: number | undefined | null): string {
  if (typeof seconds !== 'number' || !Number.isFinite(seconds) || seconds <= 0) {
    return '0:00'
  }
  const total = Math.round(seconds)
  const mins = Math.floor(total / 60)
  const secs = total % 60
  return `${mins}:${secs.toString().padStart(2, '0')}`
}

export function formatDelta(delta: number | undefined | null): string {
  if (typeof delta !== 'number' || !Number.isFinite(delta) || delta === 0) {
    return '0с'
  }
  return delta > 0 ? `+${delta}с` : `${delta}с`
}

export function getDurationDeltaTier(
  targetDuration: number | undefined,
  candidateDuration: number | undefined,
): { text: string; tone: 'success' | 'warning' | 'error' | 'neutral' } {
  if (!targetDuration || !candidateDuration) {
    return { text: '—', tone: 'neutral' }
  }
  const diff = candidateDuration - targetDuration
  const abs = Math.abs(diff)
  const text = formatDelta(diff)
  if (abs <= 2) {
    return { text, tone: 'success' }
  }
  if (abs <= 12) {
    return { text, tone: 'warning' }
  }
  return { text, tone: 'error' }
}

export function explainConflicts(evaluation: MatchEvaluation | undefined | null): string {
  if (!evaluation?.conflicts || evaluation.conflicts.length === 0) {
    return ''
  }
  return evaluation.conflicts.map((key) => CONFLICT_NAMES[key] ?? key).join(' · ')
}

export function getHumanStatus(status: DownloadJobStatus | string | undefined): string {
  switch (status) {
    case 'QUEUED':
      return 'В очереди'
    case 'RESOLVING':
      return 'Поиск релиза'
    case 'WAITING_SOURCE':
      return 'Выбор источника'
    case 'DOWNLOADING':
      return 'Скачивание'
    case 'CONVERTING':
      return 'Конвертация MP3'
    case 'TAGGING':
      return 'Проверка тегов'
    case 'READY':
      return 'Готово к импорту'
    case 'PARTIAL_READY':
      return 'Готово частично'
    case 'CANCELLED':
      return 'Отменено'
    case 'ERROR':
      return 'Ошибка'
    default:
      return status || '—'
  }
}

export function getStatusTone(status: DownloadJobStatus | string | undefined): StatusTone {
  switch (status) {
    case 'READY':
      return 'success'
    case 'PARTIAL_READY':
    case 'WAITING_SOURCE':
    case 'QUEUED':
    case 'RESOLVING':
      return 'warning'
    case 'DOWNLOADING':
    case 'CONVERTING':
    case 'TAGGING':
      return 'info'
    case 'ERROR':
      return 'error'
    default:
      return 'neutral'
  }
}

export function getHumanError(errorText: string | null | undefined): string {
  if (!errorText) {
    return 'Произошла непредвиденная ошибка при обработке релиза.'
  }
  const err = errorText.toLowerCase()
  if (err.includes('geo') || err.includes('country') || err.includes('region') || err.includes('not available in your country')) {
    return 'Трек или видео заблокировано в текущем регионе сервиса. Выберите альтернативный источник из списка релизов или укажите другую прямую ссылку.'
  }
  if (err.includes('timeout') || err.includes('timed out') || err.includes('context deadline exceeded')) {
    return 'Превышено время ожидания ответа от сервера источника. Попробуйте нажать «Повторить».'
  }
  if (err.includes('private') || err.includes('login') || err.includes('sign in') || err.includes('member-only')) {
    return 'Доступ к аудиозаписи ограничен автором (приватный трек, релиз для спонсоров или требуется авторизация).'
  }
  if (err.includes('404') || err.includes('not found') || err.includes('does not exist')) {
    return 'Аудиозапись не найдена по указанному адресу либо была удалена правообладателем.'
  }
  if (err.includes('ffmpeg') || err.includes('conversion failed')) {
    return 'Сбой декодирования/конвертации аудиопотока в MP3 320 kbps. Рекомендуется повторить или выбрать другой источник.'
  }
  return errorText
}

export function getPipelineStep(job: DownloadJob | undefined | null): number {
  if (!job) {
    return 0
  }
  switch (job.status) {
    case 'RESOLVING':
      return 1
    case 'WAITING_SOURCE':
      return 2
    case 'DOWNLOADING':
    case 'CONVERTING':
      return 3
    case 'TAGGING':
      return 4
    case 'READY':
    case 'PARTIAL_READY':
      return 5
    default:
      return 0
  }
}

export function getPipelineStepState(job: DownloadJob | undefined | null, stepIndex: number): PipelineStepState {
  const current = getPipelineStep(job)
  if (!current) {
    return 'pending'
  }
  if (stepIndex < current) {
    return 'completed'
  }
  if (stepIndex === current) {
    return job?.status === 'WAITING_SOURCE' ? 'waiting' : 'active'
  }
  return 'pending'
}

export function getVersionBadge(status: string | undefined): {
  label: string
  tooltip: string
  tone: StatusTone
} {
  switch (status) {
    case 'marked':
      return {
        label: 'Заявлен оригинал',
        tooltip: 'Помечена в названии как оригинал',
        tone: 'success',
      }
    case 'likely':
      return {
        label: 'Совпадение',
        tooltip: 'Близкая длительность; версия не проверена',
        tone: 'warning',
      }
    case 'unverified':
      return {
        label: 'Не проверено',
        tooltip: 'Версия не подтверждена эталоном',
        tone: 'neutral',
      }
    case 'auto_release':
      return {
        label: 'Автовыбор релиза',
        tooltip: 'Источник назначен по метаданным дорожки в найденном релизе',
        tone: 'info',
      }
    case 'manual':
      return {
        label: 'Ручной выбор',
        tooltip: 'Выбрано вручную',
        tone: 'info',
      }
    case 'link_dead':
      return {
        label: 'Недоступна',
        tooltip: 'Ссылка недоступна на SoundCloud',
        tone: 'error',
      }
    default:
      return {
        label: status || 'Стандарт',
        tooltip: 'Версия аудиофайла',
        tone: 'neutral',
      }
  }
}

export function getTrackSourceState(track: ResolvedTrack): {
  selected: boolean
  attention: boolean
  actionLabel: string
  message: string
} {
  const url = track.audio_source_url || ''
  const selected = Boolean(url) && !url.includes('deezer.com')
  const waiting = track.status === 'waiting_source'
  const failed = track.status === 'error'
  let message = ''
  if (waiting) {
    message = selected
      ? 'Источник выбран, но скачивание не удалось.'
      : 'Для этого трека источник не назначен. Выберите его отдельно или в сопоставлении релиза.'
  } else if (failed) {
    message = selected
      ? 'Ошибка обработки трека. Выбранный источник сохранён.'
      : 'Ошибка обработки трека.'
  }
  return {
    selected,
    attention: waiting || failed,
    actionLabel: selected ? 'Сменить источник' : 'Выбрать источник',
    message,
  }
}

export function getSourceLabel(source: string): string {
  switch (source) {
    case 'ytmusic':
    case 'ytmusic_album':
      return 'YT Music'
    case 'soundcloud':
    case 'soundcloud_set':
      return 'SoundCloud'
    case 'bandcamp':
      return 'Bandcamp'
    case 'deezer':
      return 'Deezer'
    case 'yandex':
      return 'Яндекс Музыка'
    case 'spotify':
      return 'Spotify'
    case 'applemusic':
    case 'apple':
      return 'Apple Music'
    case 'redownload':
      return 'Повторная'
    default:
      return source ? 'YouTube' : 'Источник'
  }
}

function statusPriority(status: DownloadJobStatus): number {
  switch (status) {
    case 'QUEUED':
    case 'WAITING_SOURCE':
      return 1
    case 'RESOLVING':
    case 'DOWNLOADING':
    case 'CONVERTING':
    case 'TAGGING':
      return 2
    case 'READY':
    case 'PARTIAL_READY':
      return 3
    case 'ERROR':
      return 4
    case 'CANCELLED':
      return 5
    default:
      return 6
  }
}

export function sortQueueJobs(jobs: DownloadJob[]): DownloadJob[] {
  return [...jobs].sort((a, b) => {
    const pA = statusPriority(a.status)
    const pB = statusPriority(b.status)
    if (pA !== pB) {
      return pA - pB
    }
    if (a.created_at !== b.created_at) {
      return a.created_at > b.created_at ? -1 : 1
    }
    return a.id.localeCompare(b.id)
  })
}

export function normalizeSingleUrlInput(raw: string): {
  url: string
  batchUrls: string[] | null
} {
  let clean = raw.trim()
  if (!clean) {
    return { url: '', batchUrls: null }
  }
  if (clean.toLowerCase().includes('<iframe')) {
    const match = /src\s*=\s*["']?([^"'>\s]+)["']?/i.exec(clean)
    if (match?.[1]) {
      clean = match[1].trim()
      if (clean.startsWith('//')) {
        clean = `https:${clean}`
      }
    }
  }
  if (clean.includes('\n') || clean.split(/https?:\/\/|magnet:/i).length > 2) {
    return { url: clean, batchUrls: parseBatchUrls(clean) }
  }
  if (!/^https?:\/\//i.test(clean) && !/^magnet:/i.test(clean) && clean.includes('.')) {
    clean = `https://${clean}`
  }
  return { url: clean, batchUrls: null }
}

export function parseBatchUrls(rawText: string): string[] {
  const raw = rawText.trim()
  if (!raw) {
    return []
  }
  const lines = raw.split(/[\r\n]+/)
  const urls: string[] = []
  for (const line of lines) {
    const trimmed = line.trim()
    if (!trimmed) {
      continue
    }
    const tokens = trimmed.split(/[\s,]+/)
    if (
      tokens.length > 1 &&
      tokens.every((token) => /^https?:\/\//i.test(token) || /^magnet:/i.test(token) || token.includes('.'))
    ) {
      urls.push(...tokens)
    } else {
      urls.push(trimmed)
    }
  }
  return urls
    .filter((item) => item.length > 0)
    .map((item) => (!/^https?:\/\//i.test(item) && !/^magnet:/i.test(item) && item.includes('.') ? `https://${item}` : item))
}

export function isArtistUrl(rawUrl: string): boolean {
  const url = rawUrl.trim()
  if (!url) {
    return false
  }
  if (/deezer\.com\/(?:[a-zA-Z]{2}\/)?artist\/\d+/i.test(url)) return true
  if (/spotify\.com\/(?:[a-zA-Z]{2}\/)?artist\/[a-zA-Z0-9]+/i.test(url)) return true
  if (/music\.yandex\.[a-zA-Z.]+\/artist\/\d+/i.test(url)) return true
  if (/music\.apple\.com\/[a-zA-Z]{2}\/artist\/(?:[^/]+\/)?\d+/i.test(url)) return true
  if (/(?:music\.)?youtube\.com\/(?:channel\/|@|c\/)/i.test(url)) return true
  return false
}

export function formatApiError(error: ApiError, fallback = 'Не удалось выполнить запрос'): string {
  switch (error.kind) {
    case 'unauthorized':
      return 'Требуется авторизация (401).'
    case 'http':
      return error.detail ? `${error.message} (${error.detail})` : `${error.message} (HTTP ${error.status})`
    case 'server':
      return error.message || `Ошибка сервера (HTTP ${error.status})`
    case 'network':
      return 'Сервер недоступен. Проверьте подключение.'
    case 'decode':
      return error.message || 'Некорректный ответ сервера'
    case 'aborted':
      return 'Запрос отменён'
    default:
      return fallback
  }
}

export function isTrackReadyForImport(track: ResolvedTrack): boolean {
  return track.status !== 'error' && (Boolean(track.converted_path) || track.status === 'ok' || track.status === 'ready')
}

export function normalizeStagedTrackPath(path: string | null | undefined, jobId: string, fallbackTrackNumber: number): string {
  const raw = (path ?? '').trim()
  if (!raw) {
    return `tmp_downloads/${jobId}/converted/${fallbackTrackNumber}.mp3`
  }
  if (raw.startsWith('tmp_downloads/') || raw.startsWith('tmp/')) {
    return raw
  }
  return `tmp_downloads/${raw.replace(/^\/+/, '')}`
}

export function buildAlbumBatchMetadata(
  data: DownloadTracksResponse,
  tracks: ResolvedTrack[],
): {
  albumArtist: string
  albumTitle: string
  year: number | null
  genre: string
} {
  const firstTrack = tracks[0]
  return {
    albumArtist: data.album_artist || firstTrack?.artist || '',
    albumTitle: data.album || firstTrack?.album || firstTrack?.title || '',
    year: data.year ?? firstTrack?.year ?? null,
    genre: data.genre || firstTrack?.genre || '',
  }
}

function buildTrackTagsBatchItem(
  track: ResolvedTrack,
  index: number,
  data: DownloadTracksResponse,
  path: string,
  validCount: number,
  meta: ReturnType<typeof buildAlbumBatchMetadata>,
): TrackTags {
  const trackNumber = track.track_number ?? index + 1
  return {
    path,
    track_number: trackNumber,
    track_total: track.track_total ?? (data.track_total || validCount),
    disc_number: track.disc_number || 1,
    disc_total: track.disc_total ?? (data.disc_total || 1),
    title: track.title || '',
    artist: track.artist || meta.albumArtist,
    album: track.album || meta.albumTitle,
    album_artist: track.album_artist || meta.albumArtist,
    ...(track.year ?? meta.year ? { year: (track.year ?? meta.year) as number } : {}),
    genre: track.genre || meta.genre,
    duration: track.duration || 0,
    lyrics_status: 'none',
  }
}

export function buildDirectImportPayload(jobId: string, data: DownloadTracksResponse): {
  payload: BatchSaveTagsRequest
  validCount: number
} {
  const rawTracks = data.tracks ?? []
  const validTracks = rawTracks.filter(isTrackReadyForImport)
  if (validTracks.length === 0) {
    throw new Error('Нет готовых треков для перемещения в медиатеку')
  }

  const meta = buildAlbumBatchMetadata(data, validTracks)
  const isBackfill = Boolean(data.is_backfill && data.target_album_path)
  const sourceDir = `tmp_downloads/${jobId}/converted`

  const tracks: TrackTags[] = validTracks.map((track, index) => {
    const trackNumber = track.track_number ?? index + 1
    const fallbackPath = `tmp_downloads/${jobId}/converted/${trackNumber}.mp3`
    const path = isBackfill
      ? normalizeStagedTrackPath(track.converted_path, jobId, trackNumber)
      : track.converted_path || fallbackPath
    return buildTrackTagsBatchItem(track, index, data, path, validTracks.length, meta)
  })

  const payload: BatchSaveTagsRequest = {
    ...(isBackfill && data.target_album_path ? { target_album_path: data.target_album_path } : { source_dir: sourceDir }),
    album: {
      album_artist: meta.albumArtist,
      album: meta.albumTitle,
      year: meta.year,
      genre: meta.genre,
    },
    tracks,
    cover_base64: '',
    reorganize: true,
  }

  return { payload, validCount: validTracks.length }
}

export function buildRelocatedImportPayload(
  data: DownloadTracksResponse,
  sourceDir: string,
  entries: Array<{ track: ResolvedTrack; destinationPath: string }>,
): BatchSaveTagsRequest {
  if (entries.length === 0) {
    throw new Error('Нет готовых треков для перемещения в медиатеку')
  }

  const entryTracks = entries.map((entry) => entry.track)
  const meta = buildAlbumBatchMetadata(data, entryTracks)
  const isBackfill = Boolean(data.is_backfill && data.target_album_path)

  const tracks: TrackTags[] = entries.map((entry, index) =>
    buildTrackTagsBatchItem(entry.track, index, data, entry.destinationPath, entries.length, meta),
  )

  return {
    ...(isBackfill && data.target_album_path
      ? { target_album_path: data.target_album_path }
      : { source_dir: sourceDir }),
    album: {
      album_artist: meta.albumArtist,
      album: meta.albumTitle,
      year: meta.year,
      genre: meta.genre,
    },
    tracks,
    cover_base64: '',
    reorganize: true,
  }
}

export function getUnconfirmedRedownloadTracks(job: DownloadJob | undefined | null): ResolvedTrack[] {
  if (!job || !job.is_redownload) {
    return []
  }
  const confirmed = new Set(job.confirmed_redownload_tracks ?? [])
  return (job.tracks ?? []).filter(
    (track) => track.status === 'ready' && Boolean(track.converted_path) && !confirmed.has(track.track_id),
  )
}
