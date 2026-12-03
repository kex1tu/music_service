import { getJson, postJson, request, requestBinary, type ApiResult, type BinaryResponse } from './client'
import type { components, paths } from './generated/openapi'

export type DownloadJob = components['schemas']['DownloadJob']
export type DownloadJobStatus = DownloadJob['status']
export type ResolvedTrack = components['schemas']['ResolvedTrack']
export type QueueSummary = components['schemas']['QueueSummary']
export type CreateDownloadRequest = components['schemas']['CreateDownloadRequest']
export type CreateBatchDownloadRequest = components['schemas']['CreateBatchDownloadRequest']
export type BatchJobResponse =
  paths['/downloads/batch']['post']['responses'][200]['content']['application/json']
export type DownloadPreflightRequest = components['schemas']['DownloadPreflightRequest']
export type DownloadPreflightResponse = components['schemas']['DownloadPreflightResponse']
export type PreflightTrack = NonNullable<DownloadPreflightResponse['tracks']>[number]
export type DiscographyResponse = components['schemas']['DiscographyResponse']
export type DiscographyRelease = components['schemas']['DiscographyRelease']
export type DownloadTracksResponse =
  paths['/downloads/{id}/tracks']['get']['responses'][200]['content']['application/json']
export type DeleteJobResponse =
  paths['/downloads/{id}']['delete']['responses'][200]['content']['application/json']
export type ClearDownloadsResponse =
  paths['/downloads/clear-completed']['post']['responses'][200]['content']['application/json']
export type QueuePauseResponse =
  paths['/downloads/pause']['post']['responses'][200]['content']['application/json']
export type RetryFailedResponse = components['schemas']['RetryFailedResponse']
export type VersionPolicy = components['schemas']['VersionPolicy']
export type MatchEvaluation = components['schemas']['MatchEvaluation']
export type CandidateTrackItem = components['schemas']['CandidateTrackItem']
export type CandidatesResponse = components['schemas']['CandidatesResponse']
export type SwitchVersionRequest = components['schemas']['SwitchVersionRequest']
export type SwitchVersionResult = components['schemas']['SwitchVersionResult']
export type ReleaseCandidateItem = components['schemas']['ReleaseCandidateItem']
export type ReleaseCandidatesResponse = components['schemas']['ReleaseCandidatesResponse']
export type ParseReleaseURLRequest = components['schemas']['ParseReleaseURLRequest']
export type SwitchReleaseSourceRequest = components['schemas']['SwitchReleaseSourceRequest']
export type SwitchReleaseSourceResult = components['schemas']['SwitchReleaseSourceResult']
export type TrackTags = components['schemas']['TrackTags']
export type BatchSaveTagsRequest = components['schemas']['BatchSaveTagsRequest']
export type BatchSaveTagsResponse = components['schemas']['BatchSaveTagsResponse']
export type RedownloadRequest =
  paths['/files/redownload']['post']['requestBody']['content']['application/json']
export type RedownloadResponse =
  paths['/files/redownload']['post']['responses'][200]['content']['application/json']
export type ConfirmRedownloadRequest = components['schemas']['ConfirmRedownloadRequest']
export type ConfirmRedownloadResponse = components['schemas']['ConfirmRedownloadResponse']

export type CandidatesQuery = {
  q?: string
  artist?: string
  title?: string
  duration?: number
  isrc?: string
  version_policy?: VersionPolicy
  soundcloud_limit?: number
}

export type ReleaseCandidatesQuery = {
  artist?: string
  album?: string
  job_id?: string
  path?: string
  missing_only?: boolean
  album_offset?: number
  playlist_offset?: number
  album_token?: string
  playlist_token?: string
  soundcloud_limit?: number
  version_policy?: VersionPolicy
}

function isPlainRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

function normalizeTrack(track: ResolvedTrack): ResolvedTrack {
  return {
    ...track,
    candidates: Array.isArray(track.candidates) ? track.candidates : [],
    quick_listen_spots: Array.isArray(track.quick_listen_spots) ? track.quick_listen_spots : [],
  }
}

function normalizeJob(job: DownloadJob): DownloadJob {
  return {
    ...job,
    tracks: Array.isArray(job.tracks) ? job.tracks.map(normalizeTrack) : [],
    selected_track_indices: Array.isArray(job.selected_track_indices) ? job.selected_track_indices : [],
    confirmed_redownload_tracks: Array.isArray(job.confirmed_redownload_tracks)
      ? job.confirmed_redownload_tracks
      : [],
  }
}

export function decodeDownloadJob(raw: unknown): DownloadJob | null {
  if (!isPlainRecord(raw) || typeof raw.id !== 'string' || typeof raw.status !== 'string') {
    return null
  }
  return normalizeJob(raw as unknown as DownloadJob)
}

export function decodeDownloadJobs(raw: unknown): DownloadJob[] | null {
  if (!Array.isArray(raw)) {
    if (isPlainRecord(raw) && Array.isArray(raw.jobs)) {
      return raw.jobs.map((item) => normalizeJob(item as DownloadJob))
    }
    return null
  }
  return raw.map((item) => normalizeJob(item as DownloadJob))
}

export function decodeQueueSummary(raw: unknown): QueueSummary | null {
  if (!isPlainRecord(raw)) {
    return null
  }
  const candidate = raw as unknown as QueueSummary
  if (typeof candidate.active_jobs !== 'number' || typeof candidate.queued_jobs !== 'number') {
    return null
  }
  return candidate
}

export function decodeDownloadTracks(raw: unknown): DownloadTracksResponse | null {
  if (!isPlainRecord(raw) || typeof raw.job_id !== 'string') {
    return null
  }
  const candidate = raw as unknown as DownloadTracksResponse
  return {
    ...candidate,
    tracks: Array.isArray(candidate.tracks) ? candidate.tracks.map(normalizeTrack) : [],
  }
}

export function decodePreflight(raw: unknown): DownloadPreflightResponse | null {
  if (!isPlainRecord(raw)) {
    return null
  }
  const candidate = raw as unknown as DownloadPreflightResponse
  return {
    ...candidate,
    tracks: Array.isArray(candidate.tracks) ? candidate.tracks : [],
  }
}

export function decodeDiscography(raw: unknown): DiscographyResponse | null {
  if (!isPlainRecord(raw)) {
    return null
  }
  const candidate = raw as unknown as DiscographyResponse
  return {
    ...candidate,
    releases: Array.isArray(candidate.releases) ? candidate.releases : [],
  }
}

export function decodeCandidates(raw: unknown): CandidatesResponse | null {
  if (!isPlainRecord(raw)) {
    return null
  }
  const candidate = raw as unknown as CandidatesResponse
  return {
    ...candidate,
    candidates: Array.isArray(candidate.candidates) ? candidate.candidates : [],
  }
}

export function decodeReleaseCandidates(raw: unknown): ReleaseCandidatesResponse | null {
  if (!isPlainRecord(raw)) {
    return null
  }
  const candidate = raw as unknown as ReleaseCandidatesResponse
  return {
    ...candidate,
    target_tracks: Array.isArray(candidate.target_tracks)
      ? candidate.target_tracks.map(normalizeTrack)
      : [],
    candidates: Array.isArray(candidate.candidates) ? candidate.candidates : [],
  }
}

export function requireCompleteBatch(result: BatchSaveTagsResponse): void {
  if (result.success) {
    return
  }
  const failed = (result.track_results ?? []).filter((track) => track.status !== 'moved')
  const names = failed
    .map((track) => track.source_path.split('/').pop() ?? track.source_path)
    .filter(Boolean)
    .join(', ')
  if (result.error && !names) {
    throw new Error(result.error)
  }
  throw new Error(
    names
      ? `Сохранение завершено не для всех треков. Проверьте ${names}`
      : 'Ошибка сохранения треков в медиатеку',
  )
}

export function getPreviewAudioUrl(targetUrl: string): string {
  return `/api/downloads/preview?url=${encodeURIComponent(targetUrl)}`
}

export function getStreamPathUrl(relPath: string): string {
  return `/api/stream?path=${encodeURIComponent(relPath)}`
}

export const downloadsApi = {
  listJobs(signal?: AbortSignal): Promise<ApiResult<DownloadJob[]>> {
    return getJson<DownloadJob[]>('/downloads', {
      signal,
      decode: decodeDownloadJobs,
    })
  },

  getJob(id: string, signal?: AbortSignal): Promise<ApiResult<DownloadJob>> {
    return getJson<DownloadJob>(`/downloads/${encodeURIComponent(id)}`, {
      signal,
      decode: decodeDownloadJob,
    })
  },

  getJobTracks(id: string, signal?: AbortSignal): Promise<ApiResult<DownloadTracksResponse>> {
    return getJson<DownloadTracksResponse>(`/downloads/${encodeURIComponent(id)}/tracks`, {
      signal,
      decode: decodeDownloadTracks,
    })
  },

  getQueueSummary(signal?: AbortSignal): Promise<ApiResult<QueueSummary>> {
    return getJson<QueueSummary>('/downloads/queue/summary', {
      signal,
      decode: decodeQueueSummary,
    })
  },

  preflight(
    payload: DownloadPreflightRequest,
    signal?: AbortSignal,
  ): Promise<ApiResult<DownloadPreflightResponse>> {
    return postJson<DownloadPreflightResponse>('/downloads/preflight', payload, {
      signal,
      decode: decodePreflight,
    })
  },

  createJob(payload: CreateDownloadRequest, signal?: AbortSignal): Promise<ApiResult<DownloadJob>> {
    return postJson<DownloadJob>('/downloads', payload, {
      signal,
      decode: decodeDownloadJob,
    })
  },

  createBatch(
    payload: CreateBatchDownloadRequest,
    signal?: AbortSignal,
  ): Promise<ApiResult<BatchJobResponse>> {
    return postJson<BatchJobResponse>('/downloads/batch', payload, { signal })
  },

  getDiscography(url: string, signal?: AbortSignal): Promise<ApiResult<DiscographyResponse>> {
    return getJson<DiscographyResponse>('/downloads/discography', {
      query: { url },
      signal,
      decode: decodeDiscography,
    })
  },

  deleteJob(id: string, signal?: AbortSignal): Promise<ApiResult<DeleteJobResponse>> {
    return request<DeleteJobResponse>(`/downloads/${encodeURIComponent(id)}`, {
      method: 'DELETE',
      signal,
    })
  },

  finishImport(id: string, signal?: AbortSignal): Promise<ApiResult<DeleteJobResponse>> {
    return request<DeleteJobResponse>(`/downloads/${encodeURIComponent(id)}`, {
      method: 'DELETE',
      query: { imported: true },
      signal,
    })
  },

  retryJob(id: string, signal?: AbortSignal): Promise<ApiResult<DownloadJob>> {
    return postJson<DownloadJob>(`/downloads/${encodeURIComponent(id)}/retry`, undefined, {
      signal,
      decode: decodeDownloadJob,
    })
  },

  pauseQueue(signal?: AbortSignal): Promise<ApiResult<QueuePauseResponse>> {
    return postJson<QueuePauseResponse>('/downloads/pause', undefined, { signal })
  },

  resumeQueue(signal?: AbortSignal): Promise<ApiResult<QueuePauseResponse>> {
    return postJson<QueuePauseResponse>('/downloads/resume', undefined, { signal })
  },

  clearCompleted(signal?: AbortSignal): Promise<ApiResult<ClearDownloadsResponse>> {
    return postJson<ClearDownloadsResponse>('/downloads/clear-completed', undefined, { signal })
  },

  retryFailed(signal?: AbortSignal): Promise<ApiResult<RetryFailedResponse>> {
    return postJson<RetryFailedResponse>('/downloads/retry-failed', undefined, { signal })
  },

  getCandidates(
    query: CandidatesQuery,
    signal?: AbortSignal,
  ): Promise<ApiResult<CandidatesResponse>> {
    return getJson<CandidatesResponse>('/api/downloads/candidates', {
      query,
      signal,
      decode: decodeCandidates,
    })
  },

  switchTrackVersion(
    trackId: string,
    payload: SwitchVersionRequest,
    signal?: AbortSignal,
  ): Promise<ApiResult<SwitchVersionResult>> {
    return postJson<SwitchVersionResult>(
      `/api/downloads/tracks/${encodeURIComponent(trackId)}/switch-version`,
      payload,
      { signal },
    )
  },

  getReleaseCandidates(
    query: ReleaseCandidatesQuery,
    signal?: AbortSignal,
  ): Promise<ApiResult<ReleaseCandidatesResponse>> {
    return getJson<ReleaseCandidatesResponse>('/api/downloads/release-candidates', {
      query,
      signal,
      decode: decodeReleaseCandidates,
    })
  },

  parseReleaseUrl(
    payload: ParseReleaseURLRequest,
    signal?: AbortSignal,
  ): Promise<ApiResult<ReleaseCandidateItem>> {
    return postJson<ReleaseCandidateItem>('/api/downloads/release-candidates/parse-url', payload, {
      signal,
    })
  },

  switchReleaseSource(
    payload: SwitchReleaseSourceRequest,
    signal?: AbortSignal,
  ): Promise<ApiResult<SwitchReleaseSourceResult>> {
    return postJson<SwitchReleaseSourceResult>('/api/downloads/releases/switch-source', payload, {
      signal,
    })
  },

  fetchPreviewAudio(targetUrl: string, signal?: AbortSignal): Promise<ApiResult<BinaryResponse>> {
    return requestBinary('/api/downloads/preview', {
      query: { url: targetUrl },
      signal,
    })
  },

  batchSaveTags(
    payload: BatchSaveTagsRequest,
    signal?: AbortSignal,
  ): Promise<ApiResult<BatchSaveTagsResponse>> {
    return postJson<BatchSaveTagsResponse>('/tags/batch', payload, { signal })
  },

  redownload(
    payload: RedownloadRequest,
    signal?: AbortSignal,
  ): Promise<ApiResult<RedownloadResponse>> {
    return postJson<RedownloadResponse>('/files/redownload', payload, { signal })
  },

  confirmRedownload(
    jobId: string,
    payload: ConfirmRedownloadRequest,
    signal?: AbortSignal,
  ): Promise<ApiResult<ConfirmRedownloadResponse>> {
    return postJson<ConfirmRedownloadResponse>(
      `/files/redownload/${encodeURIComponent(jobId)}/confirm`,
      payload,
      { signal },
    )
  },
}
