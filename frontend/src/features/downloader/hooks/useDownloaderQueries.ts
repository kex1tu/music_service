import { useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import {
  downloadsApi,
  requireCompleteBatch,
  type ApiResult,
  type BatchJobResponse,
  type ClearDownloadsResponse,
  type ConfirmRedownloadRequest,
  type ConfirmRedownloadResponse,
  type CreateBatchDownloadRequest,
  type CreateDownloadRequest,
  type DeleteJobResponse,
  type DownloadJob,
  type DownloadPreflightRequest,
  type DownloadPreflightResponse,
  type DownloadTracksResponse,
  type QueuePauseResponse,
  type QueueSummary,
  type RedownloadRequest,
  type RedownloadResponse,
  type ResolvedTrack,
  type RetryFailedResponse,
  type SwitchReleaseSourceRequest,
  type SwitchReleaseSourceResult,
  type SwitchVersionRequest,
  type SwitchVersionResult,
  type TrackTags,
} from '../../../shared/api'
import {
  buildDirectImportPayload,
  buildRelocatedImportPayload,
  isTerminalJobStatus,
  isTrackReadyForImport,
  normalizeStagedTrackPath,
} from '../utils/formatters'

export const DOWNLOADER_KEYS = {
  queueAll: ['queue'] as const,
  summary: ['queue', 'summary'] as const,
  jobs: ['queue', 'jobs'] as const,
  job: (id: string) => ['downloads', id] as const,
  jobTracks: (id: string) => ['downloads', id, 'tracks'] as const,
}

type RelocatedTrackInfo = {
  destinationPath: string
  destinationDir: string
  track: ResolvedTrack
}

type PartialImportProgress = {
  moved: Set<string>
  pending: Set<string>
  relocated: Map<string, RelocatedTrackInfo>
}

const partialImportByClient = new WeakMap<QueryClient, Map<string, PartialImportProgress>>()

function getPartialImportMap(queryClient: QueryClient): Map<string, PartialImportProgress> {
  let map = partialImportByClient.get(queryClient)
  if (!map) {
    map = new Map()
    partialImportByClient.set(queryClient, map)
  }
  return map
}

function normalizeTrackKey(path: string | null | undefined): string {
  return (path ?? '')
    .trim()
    .replace(/^\/+/, '')
    .replace(/^tmp_downloads\//, '')
    .replace(/^tmp\//, '')
}

function normalizeMusicPathKey(path: string | null | undefined): string {
  return (path ?? '').trim().replace(/^\/+/, '')
}

function isStagingDirOrUuid(dir: string): boolean {
  return (
    dir === 'tmp_downloads' ||
    dir.startsWith('tmp_downloads/') ||
    dir === 'tmp' ||
    dir.startsWith('tmp/') ||
    (dir.length === 36 && dir.includes('-'))
  )
}

function getRelocatedSourceDir(destinationPath: string, fallbackDestinationDir: string): string {
  const clean = normalizeMusicPathKey(destinationPath)
  const lastSlash = clean.lastIndexOf('/')
  if (lastSlash > 0) {
    const parent = clean.slice(0, lastSlash)
    if (!isStagingDirOrUuid(parent)) {
      return parent
    }
  }
  const fallback = normalizeMusicPathKey(fallbackDestinationDir)
  if (fallback && !isStagingDirOrUuid(fallback)) {
    return fallback
  }
  // Empty source_dir skips staging/UUID matching in organizer.resolveTrackSource and resolves in musicSandbox.
  return ''
}

function clearPartialImportProgress(queryClient: QueryClient, jobId?: string | null) {
  const map = partialImportByClient.get(queryClient)
  if (!map) {
    return
  }
  if (jobId) {
    map.delete(jobId)
  } else {
    map.clear()
  }
}

export function useQueueSummaryQuery(enabled: boolean) {
  return useQuery({
    queryKey: DOWNLOADER_KEYS.summary,
    queryFn: ({ signal }): Promise<ApiResult<QueueSummary>> => downloadsApi.getQueueSummary(signal),
    enabled,
    retry: false,
    refetchIntervalInBackground: false,
    refetchInterval: (query) => {
      const result = query.state.data
      if (!result) {
        return false
      }
      if (!result.ok) {
        return result.error.kind === 'unauthorized' ? false : 10000
      }
      const active = result.data.active_jobs + result.data.queued_jobs
      return active > 0 ? 2000 : 10000
    },
  })
}

export function useQueueJobsQuery(enabled: boolean, hasActive: boolean) {
  return useQuery({
    queryKey: DOWNLOADER_KEYS.jobs,
    queryFn: ({ signal }): Promise<ApiResult<DownloadJob[]>> => downloadsApi.listJobs(signal),
    enabled,
    retry: false,
    refetchIntervalInBackground: false,
    refetchInterval: (query) => {
      const result = query.state.data
      if (!result) {
        return false
      }
      if (!result.ok) {
        if (result.error.kind === 'unauthorized') {
          return false
        }
        return hasActive ? 2000 : 10000
      }
      const listHasActive = result.data.some((job) => !isTerminalJobStatus(job.status))
      return hasActive || listHasActive ? 2000 : 10000
    },
  })
}

export function useJobQuery(jobId: string | null, enabled: boolean) {
  return useQuery({
    queryKey: DOWNLOADER_KEYS.job(jobId ?? ''),
    queryFn: ({ signal }): Promise<ApiResult<DownloadJob>> => downloadsApi.getJob(jobId ?? '', signal),
    enabled: enabled && Boolean(jobId),
    retry: false,
    refetchIntervalInBackground: false,
    refetchInterval: (query) => {
      const result = query.state.data
      if (!result) {
        return false
      }
      if (!result.ok) {
        if (
          result.error.kind === 'unauthorized' ||
          (result.error.kind === 'http' && result.error.status === 404)
        ) {
          return false
        }
        return 1000
      }
      return isTerminalJobStatus(result.data.status) ? false : 1000
    },
  })
}

export function useJobTracksQuery(jobId: string | null, enabled: boolean) {
  return useQuery({
    queryKey: DOWNLOADER_KEYS.jobTracks(jobId ?? ''),
    queryFn: ({ signal }): Promise<ApiResult<DownloadTracksResponse>> =>
      downloadsApi.getJobTracks(jobId ?? '', signal),
    enabled: enabled && Boolean(jobId),
    retry: false,
  })
}

export function useInvalidateQueue() {
  const queryClient = useQueryClient()
  return async (jobId?: string | null) => {
    await queryClient.invalidateQueries({ queryKey: DOWNLOADER_KEYS.queueAll })
    if (jobId) {
      await queryClient.invalidateQueries({ queryKey: DOWNLOADER_KEYS.job(jobId) })
      await queryClient.invalidateQueries({ queryKey: DOWNLOADER_KEYS.jobTracks(jobId) })
    }
  }
}

export function usePreflightMutation() {
  return useMutation({
    mutationFn: ({
      payload,
      signal,
    }: {
      payload: DownloadPreflightRequest
      signal?: AbortSignal
    }): Promise<ApiResult<DownloadPreflightResponse>> => downloadsApi.preflight(payload, signal),
  })
}

export function useCreateJobMutation() {
  const invalidate = useInvalidateQueue()
  return useMutation({
    mutationFn: ({
      payload,
      signal,
    }: {
      payload: CreateDownloadRequest
      signal?: AbortSignal
    }): Promise<ApiResult<DownloadJob>> => downloadsApi.createJob(payload, signal),
    onSuccess: async (result) => {
      if (result.ok) {
        await invalidate(result.data.id)
      }
    },
  })
}

export function useCreateBatchMutation() {
  const invalidate = useInvalidateQueue()
  return useMutation({
    mutationFn: ({
      payload,
      signal,
    }: {
      payload: CreateBatchDownloadRequest
      signal?: AbortSignal
    }): Promise<ApiResult<BatchJobResponse>> => downloadsApi.createBatch(payload, signal),
    onSuccess: async (result) => {
      if (result.ok) {
        await invalidate()
      }
    },
  })
}

export function usePauseQueueMutation() {
  const invalidate = useInvalidateQueue()
  return useMutation({
    mutationFn: (): Promise<ApiResult<QueuePauseResponse>> => downloadsApi.pauseQueue(),
    onSuccess: async (result) => {
      if (result.ok) {
        await invalidate()
      }
    },
  })
}

export function useResumeQueueMutation() {
  const invalidate = useInvalidateQueue()
  return useMutation({
    mutationFn: (): Promise<ApiResult<QueuePauseResponse>> => downloadsApi.resumeQueue(),
    onSuccess: async (result) => {
      if (result.ok) {
        await invalidate()
      }
    },
  })
}

export function useClearCompletedMutation() {
  const queryClient = useQueryClient()
  const invalidate = useInvalidateQueue()
  return useMutation({
    mutationFn: (): Promise<ApiResult<ClearDownloadsResponse>> => downloadsApi.clearCompleted(),
    onSuccess: async (result) => {
      if (result.ok) {
        clearPartialImportProgress(queryClient)
        await invalidate()
      }
    },
  })
}

export function useRetryFailedMutation() {
  const queryClient = useQueryClient()
  const invalidate = useInvalidateQueue()
  return useMutation({
    mutationFn: (): Promise<ApiResult<RetryFailedResponse>> => downloadsApi.retryFailed(),
    onSuccess: async (result) => {
      if (result.ok) {
        for (const id of result.data.job_ids ?? []) {
          clearPartialImportProgress(queryClient, id)
        }
        await invalidate()
      }
    },
  })
}

export function useRetryJobMutation() {
  const queryClient = useQueryClient()
  const invalidate = useInvalidateQueue()
  return useMutation({
    mutationFn: (jobId: string): Promise<ApiResult<DownloadJob>> => downloadsApi.retryJob(jobId),
    onSuccess: async (result, jobId) => {
      if (result.ok) {
        clearPartialImportProgress(queryClient, jobId)
        await invalidate(jobId)
      }
    },
  })
}

export function useCancelOrDeleteJobMutation() {
  const queryClient = useQueryClient()
  const invalidate = useInvalidateQueue()
  return useMutation({
    mutationFn: (jobId: string): Promise<ApiResult<DeleteJobResponse>> => downloadsApi.deleteJob(jobId),
    onSuccess: async (result, jobId) => {
      if (result.ok) {
        clearPartialImportProgress(queryClient, jobId)
        await invalidate(jobId)
      }
    },
  })
}

export type DirectImportOutcome =
  | { ok: true; status: 'deleted' | 'pending'; movedCount: number }
  | { ok: false; message: string }

export type BackfillEditorImport = {
  jobId: string
  targetAlbumPath: string
  selected: TrackTags[]
  retryRelocated?: boolean
}

export function getRelocatedImportPaths(queryClient: QueryClient, jobId: string): string[] {
  return [...(getPartialImportMap(queryClient).get(jobId)?.relocated.values() ?? [])].map((item) => item.destinationPath)
}

export function useDirectImportMutation() {
  const queryClient = useQueryClient()
  const invalidate = useInvalidateQueue()
  return useMutation({
    mutationFn: async (request: string | BackfillEditorImport): Promise<DirectImportOutcome> => {
      const jobId = typeof request === 'string' ? request : request.jobId
      const editor = typeof request === 'string' ? null : request
      if (editor) {
        const job = await downloadsApi.getJob(jobId)
        if (!job.ok) return { ok: false, message: job.error.message }
        if (!job.data.is_backfill || job.data.is_redownload || job.data.cleanup_pending ||
            (job.data.status !== 'READY' && job.data.status !== 'PARTIAL_READY') ||
            job.data.target_album_path !== editor.targetAlbumPath) {
          return { ok: false, message: 'Задача или целевой релиз изменились. Обновите редактор.' }
        }
      }
      const tracksRes = await downloadsApi.getJobTracks(jobId)
      if (!tracksRes.ok) {
        return { ok: false, message: tracksRes.error.message }
      }

      const progressMap = getPartialImportMap(queryClient)
      const jobProgress = progressMap.get(jobId)
      const isBackfill = Boolean(tracksRes.data.is_backfill && tracksRes.data.target_album_path)

      const rawTracks = tracksRes.data.tracks ?? []
      const allReady = rawTracks.filter(isTrackReadyForImport)
      const editorDrafts = new Map<string, TrackTags>()
      if (editor) {
        if (!isBackfill || tracksRes.data.target_album_path !== editor.targetAlbumPath) {
          return { ok: false, message: 'Целевой релиз изменился. Обновите редактор.' }
        }
        for (const draft of editor.selected) {
          if (!draft.path || editorDrafts.has(draft.path)) return { ok: false, message: 'Некорректный выбор дорожек' }
          const match = allReady.find((track) => track.converted_path &&
            normalizeStagedTrackPath(track.converted_path, jobId, track.track_number) === draft.path)
          if (!match || match.track_number !== draft.track_number || match.disc_number !== draft.disc_number) {
            return { ok: false, message: 'Выбранная дорожка или позиция изменились. Обновите редактор.' }
          }
          editorDrafts.set(draft.path, draft)
        }
        if (!editorDrafts.size && !editor.retryRelocated) return { ok: false, message: 'Выберите скачанные дорожки' }
      }
      const readyTracks = editor
        ? allReady.filter((track) => track.converted_path && editorDrafts.has(normalizeStagedTrackPath(track.converted_path, jobId, track.track_number)))
        : allReady
      if (readyTracks.length === 0 && !jobProgress) {
        return { ok: false, message: 'Нет готовых треков для перемещения в медиатеку' }
      }

      const currentProgress: PartialImportProgress = jobProgress ?? {
        moved: new Set<string>(),
        pending: new Set<string>(),
        relocated: new Map<string, RelocatedTrackInfo>(),
      }
      const tracksByKey = new Map<string, ResolvedTrack>()

      const stagedTracks: typeof readyTracks = []
      const relocatedEntries: Array<{
        track: (typeof readyTracks)[number]
        stagedKey: string
        destinationPath: string
        destinationDir: string
      }> = []

      for (let idx = 0; idx < readyTracks.length; idx += 1) {
        const track = readyTracks[idx]!
        const trackNumber = track.track_number ?? idx + 1
        const fallbackPath = `tmp_downloads/${jobId}/converted/${trackNumber}.mp3`
        const rawPath = isBackfill
          ? normalizeStagedTrackPath(track.converted_path, jobId, trackNumber)
          : track.converted_path || fallbackPath
        const key = normalizeTrackKey(rawPath)
        tracksByKey.set(key, track)
        if (currentProgress.moved.has(key)) {
          continue
        }
        const relocatedInfo = currentProgress.relocated.get(key)
        if (relocatedInfo) {
          relocatedEntries.push({
            track,
            stagedKey: key,
            destinationPath: relocatedInfo.destinationPath,
            destinationDir: relocatedInfo.destinationDir,
          })
        } else {
          stagedTracks.push(track)
        }
      }
      for (const [key, info] of currentProgress.relocated) {
        if (!tracksByKey.has(key) && (!editor || editor.retryRelocated)) {
          relocatedEntries.push({
            track: info.track,
            stagedKey: key,
            destinationPath: info.destinationPath,
            destinationDir: info.destinationDir,
          })
        }
      }

      let movedInThisSession = 0
      const batchErrors: string[] = []

      function recordTrackResults(
        results: Array<{
          source_path: string
          status: string
          destination_path?: string | null
        }> | undefined | null,
        destinationDir: string | undefined | null,
        relocatedKeyLookup?: Map<string, string>,
      ) {
        for (const tr of results ?? []) {
          const mappedKey = relocatedKeyLookup
            ? relocatedKeyLookup.get(normalizeMusicPathKey(tr.source_path))
            : undefined
          const origKey = mappedKey ?? normalizeTrackKey(tr.source_path)
          if (!origKey) {
            continue
          }
          if (tr.status === 'moved') {
            currentProgress.moved.add(origKey)
            currentProgress.pending.delete(origKey)
            currentProgress.relocated.delete(origKey)
            movedInThisSession += 1
          } else if (
            (tr.status === 'tag_error' || tr.status === 'index_error') &&
            tr.destination_path
          ) {
            const track = tracksByKey.get(origKey) ?? currentProgress.relocated.get(origKey)?.track
            if (track) {
              currentProgress.pending.delete(origKey)
              currentProgress.relocated.set(origKey, {
                destinationPath: tr.destination_path,
                destinationDir: destinationDir ?? '',
                track,
              })
            }
          }
        }
        if (currentProgress.moved.size > 0 || currentProgress.pending.size > 0 || currentProgress.relocated.size > 0) {
          progressMap.set(jobId, currentProgress)
        }
      }

      if (stagedTracks.length > 0) {
        for (const track of stagedTracks) {
          const trackNumber = track.track_number ?? stagedTracks.indexOf(track) + 1
          const rawPath = isBackfill
            ? normalizeStagedTrackPath(track.converted_path, jobId, trackNumber)
            : track.converted_path || `tmp_downloads/${jobId}/converted/${trackNumber}.mp3`
          currentProgress.pending.add(normalizeTrackKey(rawPath))
        }
        progressMap.set(jobId, currentProgress)
        let built: ReturnType<typeof buildDirectImportPayload>
        try {
          built = buildDirectImportPayload(jobId, {
            ...tracksRes.data,
            tracks: stagedTracks,
          })
        } catch (error) {
          return {
            ok: false,
            message: error instanceof Error ? error.message : 'Нет готовых треков для перемещения',
          }
        }

        if (editor) {
          built.payload.tracks = (built.payload.tracks ?? []).map((track) => {
            const draft = editorDrafts.get(track.path ?? '')
            // Paths and disc/track positions always come from the current job.
            return draft ? { ...track, ...draft, path: track.path, disc_number: track.disc_number, track_number: track.track_number } : track
          })
        }
        const stagedRes = await downloadsApi.batchSaveTags(built.payload)
        if (!stagedRes.ok) {
          await invalidate(jobId)
          return { ok: false, message: stagedRes.error.message }
        }

        recordTrackResults(stagedRes.data.track_results, stagedRes.data.destination_dir)
        try {
          requireCompleteBatch(stagedRes.data)
        } catch (error) {
          batchErrors.push(
            error instanceof Error ? error.message : 'Сохранение завершено с ошибками',
          )
        }
      }

      if (relocatedEntries.length > 0) {
        const groups = new Map<string, typeof relocatedEntries>()
        for (const entry of relocatedEntries) {
          const sourceDir = isBackfill
            ? tracksRes.data.target_album_path ?? ''
            : getRelocatedSourceDir(entry.destinationPath, entry.destinationDir)
          const bucket = groups.get(sourceDir)
          if (bucket) {
            bucket.push(entry)
          } else {
            groups.set(sourceDir, [entry])
          }
        }

        for (const [sourceDir, groupEntries] of groups) {
          let payload: ReturnType<typeof buildRelocatedImportPayload>
          try {
            payload = buildRelocatedImportPayload(tracksRes.data, sourceDir, groupEntries)
          } catch (error) {
            return {
              ok: false,
              message:
                error instanceof Error ? error.message : 'Нет готовых треков для перемещения',
            }
          }

          const relocRes = await downloadsApi.batchSaveTags(payload)
          if (!relocRes.ok) {
            await invalidate(jobId)
            return { ok: false, message: relocRes.error.message }
          }

          const keyLookup = new Map<string, string>()
          for (const entry of groupEntries) {
            keyLookup.set(normalizeMusicPathKey(entry.destinationPath), entry.stagedKey)
          }
          recordTrackResults(
            relocRes.data.track_results,
            relocRes.data.destination_dir ?? sourceDir,
            keyLookup,
          )
          try {
            requireCompleteBatch(relocRes.data)
          } catch (error) {
            batchErrors.push(
              error instanceof Error ? error.message : 'Сохранение завершено с ошибками',
            )
          }
        }
      }

      if (batchErrors.length > 0) {
        await invalidate(jobId)
        return { ok: false, message: batchErrors[0]! }
      }

      if (currentProgress.pending.size > 0 || currentProgress.relocated.size > 0) {
        await invalidate(jobId)
        return { ok: false, message: 'Не все дорожки перенесены. Повторите импорт или проверьте файлы в медиатеке.' }
      }

      if (editor && allReady.some((track) => !track.converted_path ||
          !editorDrafts.has(normalizeStagedTrackPath(track.converted_path, jobId, track.track_number)))) {
        await invalidate(jobId)
        return { ok: true, status: 'pending', movedCount: movedInThisSession }
      }
      const finishRes = await downloadsApi.finishImport(jobId)
      if (!finishRes.ok) {
        await invalidate(jobId)
        return { ok: false, message: finishRes.error.message }
      }

      if (finishRes.data.status === 'deleted') {
        clearPartialImportProgress(queryClient, jobId)
      }
      await invalidate(jobId)
      return {
        ok: true,
        status: finishRes.data.status,
        movedCount: movedInThisSession > 0 ? movedInThisSession : readyTracks.length,
      }
    },
  })
}

export function useSwitchTrackVersionMutation() {
  const invalidate = useInvalidateQueue()
  return useMutation({
    mutationFn: ({
      trackId,
      payload,
    }: {
      trackId: string
      payload: SwitchVersionRequest
    }): Promise<ApiResult<SwitchVersionResult>> => downloadsApi.switchTrackVersion(trackId, payload),
    onSuccess: async (result, variables) => {
      if (result.ok) {
        await invalidate(variables.payload.job_id)
      }
    },
  })
}

export function useSwitchReleaseSourceMutation() {
  const invalidate = useInvalidateQueue()
  return useMutation({
    mutationFn: (payload: SwitchReleaseSourceRequest): Promise<ApiResult<SwitchReleaseSourceResult>> =>
      downloadsApi.switchReleaseSource(payload),
    onSuccess: async (result, variables) => {
      if (result.ok) {
        await invalidate(result.data.job_id || variables.job_id)
      }
    },
  })
}

export function useStartRedownloadMutation() {
  const invalidate = useInvalidateQueue()
  return useMutation({
    mutationFn: (payload: RedownloadRequest): Promise<ApiResult<RedownloadResponse>> =>
      downloadsApi.redownload(payload),
    onSuccess: async (result) => {
      if (result.ok) {
        await invalidate(result.data.job_id)
      }
    },
  })
}

export function useConfirmRedownloadMutation() {
  const invalidate = useInvalidateQueue()
  return useMutation({
    mutationFn: ({
      jobId,
      payload,
    }: {
      jobId: string
      payload: ConfirmRedownloadRequest
    }): Promise<ApiResult<ConfirmRedownloadResponse>> => downloadsApi.confirmRedownload(jobId, payload),
    onSuccess: async (result, variables) => {
      if (result.ok) {
        await invalidate(variables.jobId)
      }
    },
  })
}
