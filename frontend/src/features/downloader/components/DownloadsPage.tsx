import { useEffect, useRef, useState } from 'react'
import { Link, useSearchParams } from 'react-router'
import {
  type DiscographyResponse,
  type DownloadJob,
  type DownloadPreflightResponse,
  type RedownloadResponse,
  type ResolvedTrack,
  downloadsApi,
} from '../../../shared/api'
import { Button } from '../../../shared/ui/Button'
import { useSessionQuery } from '../../auth'
import { useAudioPreview } from '../hooks/useAudioPreview'
import {
  useCancelOrDeleteJobMutation,
  useClearCompletedMutation,
  useCreateBatchMutation,
  useCreateJobMutation,
  useDirectImportMutation,
  useJobQuery,
  useJobTracksQuery,
  usePauseQueueMutation,
  usePreflightMutation,
  useQueueJobsQuery,
  useQueueSummaryQuery,
  useResumeQueueMutation,
  useRetryFailedMutation,
  useRetryJobMutation,
  useSwitchTrackVersionMutation,
} from '../hooks/useDownloaderQueries'
import type {
  FeedbackMessage,
  InputMode,
  ReleasePickerContext,
  SourceOption,
  TrackPickerContext,
} from '../types'
import {
  formatApiError,
  isArtistUrl,
  isDownloadUrl,
  supportsDiscography,
  isTerminalJobStatus,
  normalizeSingleUrlInput,
  parseBatchUrls,
} from '../utils/formatters'
import { DiscographyModal } from './DiscographyModal'
import { DownloadForm } from './DownloadForm'
import { PreflightModal } from './PreflightModal'
import { QueueSection } from './QueueSection'
import { RedownloadConfirmModal, RedownloadRequestModal } from './RedownloadModals'
import { ReleaseSourcePickerModal } from './ReleaseSourcePickerModal'
import { SelectedJobPanel } from './SelectedJobPanel'
import { TrackSourcePickerModal } from './TrackSourcePickerModal'

export function DownloadsPage() {
  const sessionQuery = useSessionQuery()
  const [searchParams, setSearchParams] = useSearchParams()
  const selectedJobId = searchParams.get('job')?.trim() || null

  const sessionResult = sessionQuery.data
  const isAuthenticated = Boolean(sessionResult?.ok && sessionResult.data.authenticated)
  const isAdmin = Boolean(sessionResult?.ok && sessionResult.data.role === "admin")

  const [mode, setMode] = useState<InputMode>('single')
  const [url, setUrl] = useState('')
  const [batchText, setBatchText] = useState('')
  const [source, setSource] = useState<SourceOption>('auto')
  const [feedback, setFeedback] = useState<FeedbackMessage | null>(null)
  const [clearCompletedFeedback, setClearCompletedFeedback] = useState<FeedbackMessage | null>(null)

  const [openVersionTrackId, setOpenVersionTrackId] = useState<string | null>(null)
  const [switchingTrackId, setSwitchingTrackId] = useState<string | null>(null)
  const [importingJobId, setImportingJobId] = useState<string | null>(null)
  const [retryingJobId, setRetryingJobId] = useState<string | null>(null)
  const [deletingJobId, setDeletingJobId] = useState<string | null>(null)
  const [isAcceptingAll, setIsAcceptingAll] = useState(false)

  // Preflight modal state
  const [preflightOpen, setPreflightOpen] = useState(false)
  const [preflightUrl, setPreflightUrl] = useState('')
  const [preflightSource, setPreflightSource] = useState<SourceOption>('auto')
  const [preflightData, setPreflightData] = useState<DownloadPreflightResponse | null>(null)
  const [preflightError, setPreflightError] = useState<string | null>(null)
  const preflightAbortRef = useRef<AbortController | null>(null)

  // Discography modal state
  const [discographyOpen, setDiscographyOpen] = useState(false)
  const [discographyLoading, setDiscographyLoading] = useState(false)
  const [discographyData, setDiscographyData] = useState<DiscographyResponse | null>(null)
  const [discographyError, setDiscographyError] = useState<string | null>(null)
  const discographyAbortRef = useRef<AbortController | null>(null)

  // Pickers & Redownload modals
  const [trackPickerContext, setTrackPickerContext] = useState<TrackPickerContext | null>(null)
  const [releasePickerContext, setReleasePickerContext] = useState<ReleasePickerContext | null>(null)
  const [redownloadRequestOpen, setRedownloadRequestOpen] = useState(false)
  const [redownloadConfirmJobId, setRedownloadConfirmJobId] = useState<string | null>(null)

  const preview = useAudioPreview()

  useEffect(() => {
    return () => {
      preflightAbortRef.current?.abort()
      discographyAbortRef.current?.abort()
    }
  }, [])

  const summaryQuery = useQueueSummaryQuery(isAuthenticated)
  const hasActiveSummary = Boolean(
    summaryQuery.data?.ok &&
      summaryQuery.data.data.active_jobs + summaryQuery.data.data.queued_jobs > 0,
  )
  const jobsQuery = useQueueJobsQuery(isAuthenticated, hasActiveSummary)

  const selectedJobQuery = useJobQuery(selectedJobId, isAuthenticated)
  const selectedJob =
    selectedJobQuery.data?.ok
      ? selectedJobQuery.data.data
      : jobsQuery.data?.ok
        ? jobsQuery.data.data.find((j) => j.id === selectedJobId)
        : undefined

  const shouldLoadJobTracks = Boolean(
    isAuthenticated &&
      selectedJobId &&
      (selectedJob?.status === 'READY' || selectedJob?.status === 'PARTIAL_READY'),
  )
  const selectedTracksQuery = useJobTracksQuery(selectedJobId, shouldLoadJobTracks)

  const preflightMutation = usePreflightMutation()
  const createJobMutation = useCreateJobMutation()
  const createBatchMutation = useCreateBatchMutation()
  const pauseQueueMutation = usePauseQueueMutation()
  const resumeQueueMutation = useResumeQueueMutation()
  const retryFailedMutation = useRetryFailedMutation()
  const clearCompletedMutation = useClearCompletedMutation()
  const retryJobMutation = useRetryJobMutation()
  const cancelOrDeleteJobMutation = useCancelOrDeleteJobMutation()
  const directImportMutation = useDirectImportMutation()
  const switchVersionMutation = useSwitchTrackVersionMutation()

  const jobs = jobsQuery.data?.ok ? jobsQuery.data.data : []
  const summary = summaryQuery.data?.ok ? summaryQuery.data.data : undefined
  const readyCount = jobs.filter(
    (job) => !job.is_redownload && (job.status === 'READY' || job.status === 'PARTIAL_READY'),
  ).length

  function selectJobInUrl(jobId: string | null) {
    setSearchParams((prev) => {
      const next = new URLSearchParams(prev)
      if (jobId) {
        next.set('job', jobId)
      } else {
        next.delete('job')
      }
      return next
    })
  }

  function showFeedback(kind: FeedbackMessage['kind'], text: string) {
    setFeedback({ kind, text })
  }

  async function openDiscographyForUrl(targetUrl: string) {
    const normalized = normalizeSingleUrlInput(targetUrl).url
    if (!supportsDiscography(normalized)) {
      showFeedback('error', 'Для дискографии укажите артиста Deezer, Apple Music, YouTube или Яндекс Музыки (.ru, .com)')
      return
    }
    discographyAbortRef.current?.abort()
    const controller = new AbortController()
    discographyAbortRef.current = controller

    setDiscographyOpen(true)
    setDiscographyLoading(true)
    setDiscographyData(null)
    setDiscographyError(null)

    const res = await downloadsApi.getDiscography(normalized, controller.signal)
    if (controller.signal.aborted) {
      return
    }
    setDiscographyLoading(false)
    if (!res.ok) {
      if (res.error.kind !== 'aborted') {
        setDiscographyError(formatApiError(res.error, 'Не удалось получить дискографию'))
      }
      return
    }
    setDiscographyData(res.data)
  }

  async function openExplicitPreflight() {
    const normalized = normalizeSingleUrlInput(url)
    if (!normalized.batchUrls && !isDownloadUrl(normalized.url)) {
      showFeedback('error', 'Для предпросмотра нужна корректная ссылка на поддерживаемый источник')
      return
    }
    if (normalized.batchUrls) {
      setMode('batch')
      setBatchText(url)
      setUrl('')
      showFeedback('info', 'Обнаружено несколько ссылок: включён пакетный режим')
      return
    }

    preflightAbortRef.current?.abort()
    const controller = new AbortController()
    preflightAbortRef.current = controller

    setPreflightUrl(normalized.url)
    setPreflightSource(source)
    setPreflightData(null)
    setPreflightError(null)
    setPreflightOpen(true)

    const res = await preflightMutation.mutateAsync({
      payload: { url: normalized.url, source },
      signal: controller.signal,
    })
    if (controller.signal.aborted) {
      return
    }
    if (!res.ok) {
      if (res.error.kind !== 'aborted') {
        setPreflightError(formatApiError(res.error, 'Не удалось выполнить pre-flight проверку'))
      }
      return
    }
    setPreflightData(res.data)
  }

  function closePreflightModal() {
    preflightAbortRef.current?.abort()
    preflightAbortRef.current = null
    setPreflightOpen(false)
  }

  async function handleSubmitSingle() {
    const normalized = normalizeSingleUrlInput(url)
    if (!normalized.batchUrls && !isDownloadUrl(normalized.url)) {
      showFeedback('error', 'Введите корректную ссылку на поддерживаемый источник')
      return
    }
    if (normalized.batchUrls) {
      setMode('batch')
      setBatchText(url)
      setUrl('')
      await handleSubmitBatch(normalized.batchUrls)
      return
    }
    if (isArtistUrl(normalized.url)) {
      await openDiscographyForUrl(normalized.url)
      return
    }

    preflightAbortRef.current?.abort()
    const controller = new AbortController()
    preflightAbortRef.current = controller

    const preRes = await preflightMutation.mutateAsync({
      payload: { url: normalized.url, source },
      signal: controller.signal,
    })
    if (controller.signal.aborted) {
      return
    }

    if (preRes.ok) {
      const preTracks = preRes.data.tracks ?? []
      if (
        preTracks.length > 1 ||
        (preTracks.length === 1 && preTracks[0]?.status === 'EXISTS_HIGH_QUALITY')
      ) {
        setPreflightUrl(normalized.url)
        setPreflightSource(source)
        setPreflightError(null)
        setPreflightData(preRes.data)
        setPreflightOpen(true)
        if (preTracks.length === 1) {
          showFeedback(
            'warning',
            'Этот трек уже есть в медиатеке в 320 kbps. Подтвердите выбор в предпросмотре.',
          )
        }
        return
      }
    } else if (preRes.error.kind === 'unauthorized') {
      return
    }

    const createRes = await createJobMutation.mutateAsync({
      payload: { url: normalized.url, source },
    })
    if (!createRes.ok) {
      showFeedback('error', formatApiError(createRes.error, 'Ошибка запуска задачи загрузки'))
      return
    }

    setUrl('')
    selectJobInUrl(createRes.data.id)
    showFeedback('info', 'Задача открыта в очереди')
  }

  async function handleConfirmPreflight(selectedIndices: number[], preflightId: string) {
    const createRes = await createJobMutation.mutateAsync({
      payload: {
        url: preflightUrl,
        source: preflightSource,
        selected_track_indices: selectedIndices,
        ...(preflightId ? { preflight_id: preflightId } : {}),
      },
    })

    if (!createRes.ok) {
      setPreflightError(formatApiError(createRes.error, 'Ошибка постановки задачи в очередь'))
      return
    }

    closePreflightModal()
    setUrl('')
    selectJobInUrl(createRes.data.id)
    showFeedback('success', 'Задача открыта в очереди')
  }

  async function handleSubmitBatch(urls = parseBatchUrls(batchText), fromDiscography = false) {
    if (urls.length === 0) {
      showFeedback('error', 'Введите хотя бы одну ссылку в список')
      return
    }
    const invalid = urls.flatMap((item, index) => isDownloadUrl(item) ? [] : [index + 1])
    if (invalid.length) {
      const message = 'Некорректные ссылки в списке: № ' + invalid.join(', ')
      if (fromDiscography) setDiscographyError(message)
      else showFeedback('error', message)
      return
    }
    const res = await createBatchMutation.mutateAsync({
      payload: { urls, source: fromDiscography ? 'auto' : source },
    })
    if (!res.ok) {
      showFeedback('error', formatApiError(res.error, 'Ошибка пакетной загрузки'))
      return
    }
    if (!fromDiscography) {
      setBatchText('')
    } else {
      setDiscographyOpen(false)
      setUrl('')
    }
    if (res.data.job_ids.length > 0 && !selectedJobId) {
      selectJobInUrl(res.data.job_ids[0] ?? null)
    }
    showFeedback('success', `Поставлено в очередь задач: ${res.data.total_queued}`)
  }

  async function handlePauseQueue() {
    const res = await pauseQueueMutation.mutateAsync()
    if (!res.ok) {
      showFeedback('error', formatApiError(res.error, 'Ошибка приостановки очереди'))
      return
    }
    showFeedback('info', 'Очередь загрузок приостановлена')
  }

  async function handleResumeQueue() {
    const res = await resumeQueueMutation.mutateAsync()
    if (!res.ok) {
      showFeedback('error', formatApiError(res.error, 'Ошибка возобновления очереди'))
      return
    }
    showFeedback('success', 'Очередь загрузок возобновлена')
  }

  async function handleRetryFailed() {
    const res = await retryFailedMutation.mutateAsync()
    if (!res.ok) {
      showFeedback('error', formatApiError(res.error, 'Ошибка перезапуска упавших задач'))
      return
    }
    showFeedback('info', `Перезапущено задач: ${res.data.retried_count}`)
  }

  async function handleClearCompleted() {
    setClearCompletedFeedback(null)
    const res = await clearCompletedMutation.mutateAsync()
    if (!res.ok) {
      setClearCompletedFeedback({ kind: 'error', text: formatApiError(res.error, 'Ошибка очистки очереди') })
      return
    }
    if (selectedJobId && selectedJob && isTerminalJobStatus(selectedJob.status)) {
      const refreshedJobs = await jobsQuery.refetch()
      if (refreshedJobs.data?.ok && !refreshedJobs.data.data.some((job) => job.id === selectedJobId)) {
        selectJobInUrl(null)
      }
    }
    setClearCompletedFeedback({
      kind: 'info',
      text: `Очищено завершённых задач: ${res.data.cleared}`,
    })
  }

  async function handleRetryJob(jobId: string) {
    setRetryingJobId(jobId)
    const res = await retryJobMutation.mutateAsync(jobId)
    setRetryingJobId(null)
    if (!res.ok) {
      showFeedback('error', formatApiError(res.error, 'Ошибка перезапуска задачи'))
      return
    }
    selectJobInUrl(res.data.id)
    showFeedback('info', 'Задача перезапущена')
  }

  async function handleCancelOrDeleteJob(jobId: string) {
    setDeletingJobId(jobId)
    const res = await cancelOrDeleteJobMutation.mutateAsync(jobId)
    setDeletingJobId(null)
    if (!res.ok) {
      showFeedback('error', formatApiError(res.error, 'Ошибка удаления задачи'))
      return
    }
    if (selectedJobId === jobId) {
      selectJobInUrl(null)
    }
    showFeedback('info', 'Задача удалена из очереди')
  }

  async function handleDirectImport(jobId: string) {
    setImportingJobId(jobId)
    const outcome = await directImportMutation.mutateAsync(jobId)
    setImportingJobId(null)
    if (!outcome.ok) {
      showFeedback('error', outcome.message)
      return
    }
    if (outcome.status === 'pending') {
      showFeedback(
        'warning',
        `Перенесено треков: ${outcome.movedCount}. Часть файлов ещё ожидает импорта.`,
      )
    } else {
      if (selectedJobId === jobId) {
        selectJobInUrl(null)
      }
      showFeedback('success', 'Релиз успешно принят в медиатеку!')
    }
  }

  async function handleAcceptAllReady() {
    const targetJobs = jobs.filter(
      (job) => !job.is_redownload && (job.status === 'READY' || job.status === 'PARTIAL_READY'),
    )
    if (targetJobs.length === 0) {
      showFeedback('warning', 'Нет готовых релизов для принятия')
      return
    }

    setIsAcceptingAll(true)
    let accepted = 0
    let lastError: string | null = null
    for (const job of targetJobs) {
      const outcome = await directImportMutation.mutateAsync(job.id)
      if (outcome.ok) {
        accepted += 1
      } else {
        lastError = outcome.message
      }
    }
    setIsAcceptingAll(false)

    if (lastError) {
      showFeedback('warning', `Принято релизов: ${accepted} из ${targetJobs.length}. Ошибка: ${lastError}`)
    } else {
      showFeedback('success', `Успешно принято релизов: ${accepted}`)
    }
  }

  async function handleSwitchTrackVersion(track: ResolvedTrack, targetUrl: string, jobId: string) {
    setSwitchingTrackId(track.track_id)
    const res = await switchVersionMutation.mutateAsync({
      trackId: track.track_id,
      payload: {
        job_id: jobId,
        target_url: targetUrl,
        version_policy: track.version_policy ?? 'release',
      },
    })
    setSwitchingTrackId(null)
    if (!res.ok) {
      showFeedback('error', formatApiError(res.error, 'Не удалось переключить версию трека'))
      return
    }
    setOpenVersionTrackId(null)
    showFeedback('success', `Версия трека «${track.title}» обновлена`)
  }

  function handleOpenTrackSourcePicker(job: DownloadJob, track: ResolvedTrack) {
    setTrackPickerContext({
      jobId: job.id,
      trackId: track.track_id,
      trackNumber: track.track_number || 1,
      title: track.title || '',
      artist: track.artist || job.artist_name || '',
      album: track.album || job.album_title || '',
      expectedDuration: track.duration || 0,
      isrc: track.isrc ?? '',
    })
  }

  function handleOpenReleaseSourcePicker(job: DownloadJob) {
    if (!job.is_backfill && !job.is_redownload && job.tracks?.length === 1) {
      handleOpenTrackSourcePicker(job, job.tracks[0])
      return
    }
    setReleasePickerContext({
      jobId: job.id,
      artist: job.artist_name ?? '',
      album: job.album_title ?? '',
      targetTracks: job.tracks ?? [],
      initialPolicy:
        job.tracks && job.tracks.length > 0 && job.tracks[0]?.version_policy
          ? job.tracks[0].version_policy
          : 'release',
    })
  }

  async function handleRedownloadCreated(response: RedownloadResponse) {
    showFeedback('success', response.message || 'Задача повторной загрузки поставлена в очередь')
    selectJobInUrl(response.job_id)

    if (response.type === 'album' || !response.source_url) {
      const jobRes = await downloadsApi.getJob(response.job_id)
      if (jobRes.ok) {
        if (response.type === 'album') {
          handleOpenReleaseSourcePicker(jobRes.data)
        } else if (jobRes.data.tracks && jobRes.data.tracks.length > 0 && jobRes.data.tracks[0]) {
          handleOpenTrackSourcePicker(jobRes.data, jobRes.data.tracks[0])
        }
      }
    }
  }

  const redownloadConfirmJob =
    redownloadConfirmJobId
      ? (selectedJob?.id === redownloadConfirmJobId
          ? selectedJob
          : jobs.find((j) => j.id === redownloadConfirmJobId)) ?? null
      : null

  const queueErrorMessage =
    jobsQuery.data && !jobsQuery.data.ok
      ? formatApiError(jobsQuery.data.error, 'Не удалось загрузить очередь')
      : summaryQuery.data && !summaryQuery.data.ok
        ? formatApiError(summaryQuery.data.error, 'Не удалось загрузить сводку очереди')
        : null

  const selectedJobError =
    selectedJobId && selectedJobQuery.data && !selectedJobQuery.data.ok
      ? formatApiError(selectedJobQuery.data.error, 'Не удалось загрузить задачу')
      : null

  const selectedTracksError =
    selectedTracksQuery.data && !selectedTracksQuery.data.ok
      ? formatApiError(selectedTracksQuery.data.error, 'Не удалось загрузить треклист задачи')
      : null

  return (
    <section className="section-page dl-page" aria-labelledby="page-title">
      <div className="section-heading">
        <p>Добавление ссылок, предварительная проверка релиза, выбор источников и управление очередью.</p>
      </div>

      {sessionQuery.isPending ? (
        <div className="account-card" role="status">
          <h2>Проверяем сессию</h2>
          <p className="account-muted">Ожидаем ответ сервера авторизации…</p>
        </div>
      ) : !sessionResult || !sessionResult.ok ? (
        <div className="account-card">
          <h2>Не удалось проверить статус сессии</h2>
          <p className="account-alert" role="alert">
            {sessionResult && !sessionResult.ok ? sessionResult.error.message : 'Сервер недоступен'}
          </p>
          <div className="account-actions">
            <Button onClick={() => void sessionQuery.refetch()} loading={sessionQuery.isFetching}>
              Повторить
            </Button>
          </div>
        </div>
      ) : !isAuthenticated ? (
        <div className="account-card">
          <h2>Требуется вход</h2>
          <p className="account-muted">
            Войдите, чтобы загружать музыку и управлять собственными заданиями.
          </p>
          <div className="account-actions">
            <Link className="legacy-link" to="/account">
              Перейти ко входу
            </Link>
          </div>
        </div>
      ) : (
        <div className="dl-stack">
          {feedback && (
            <div
              className={feedback.kind === 'error' ? 'dl-alert-box' : 'dl-notice-box'}
              role={feedback.kind === 'error' ? 'alert' : 'status'}
            >
              <div className="dl-feedback-row">
                <span>{feedback.text}</span>
                <Button size="compact" variant="ghost" onClick={() => setFeedback(null)} aria-label="Скрыть сообщение">
                  Скрыть
                </Button>
              </div>
            </div>
          )}

          {!selectedJobId && (
            <DownloadForm
              isAdmin={isAdmin}
              mode={mode}
              onModeChange={setMode}
              url={url}
              onUrlChange={setUrl}
              batchText={batchText}
              onBatchTextChange={setBatchText}
              source={source}
              onSourceChange={setSource}
              isSubmitting={createJobMutation.isPending || createBatchMutation.isPending}
              isLoadingPreflight={preflightMutation.isPending && !preflightOpen}
              isLoadingDiscography={discographyLoading}
              onSubmitSingle={() => void handleSubmitSingle()}
              onSubmitBatch={() => void handleSubmitBatch()}
              onOpenPreflight={() => void openExplicitPreflight()}
              onOpenDiscography={() => void openDiscographyForUrl(url)}
              onOpenRedownload={() => setRedownloadRequestOpen(true)}
              onFeedback={(kind, text) => showFeedback(kind, text)}
            />
          )}

          {selectedJobId && !selectedJob && (
            <div className="dl-card">
              <div className="dl-action-row">
                <Button size="compact" onClick={() => selectJobInUrl(null)}>
                  К очереди
                </Button>
              </div>
              {selectedJobError ? (
                <p className="dl-alert-box" role="alert">{selectedJobError}</p>
              ) : (
                <p className="dl-muted-small" role="status">Загрузка задачи…</p>
              )}
            </div>
          )}

          {selectedJob && (
            <SelectedJobPanel
              isAdmin={isAdmin}
              job={selectedJob}
              tracksData={selectedTracksQuery.data?.ok ? selectedTracksQuery.data.data : undefined}
              isLoadingTracks={selectedTracksQuery.isPending && shouldLoadJobTracks}
              tracksError={selectedTracksError}
              readyCount={readyCount}
              isImporting={importingJobId === selectedJob.id}
              isRetrying={retryingJobId === selectedJob.id}
              isDeleting={deletingJobId === selectedJob.id}
              openVersionTrackId={openVersionTrackId}
              onToggleVersions={(trackId) =>
                setOpenVersionTrackId((prev) => (prev === trackId ? null : trackId))
              }
              switchingTrackId={switchingTrackId}
              onSwitchVersion={(track, targetUrl, jobId) =>
                void handleSwitchTrackVersion(track, targetUrl, jobId)
              }
              previewingUrl={preview.previewingUrl}
              loadingPreviewUrl={preview.loadingUrl}
              previewError={preview.previewError}
              onTogglePreview={(targetUrl) => void preview.togglePreview(targetUrl)}
              onOpenTrackSourcePicker={handleOpenTrackSourcePicker}
              onOpenReleaseSourcePicker={handleOpenReleaseSourcePicker}
              onDirectImport={(jobId) => void handleDirectImport(jobId)}
              onOpenRedownloadConfirm={(jobId) => setRedownloadConfirmJobId(jobId)}
              onRetryJob={(jobId) => void handleRetryJob(jobId)}
              onCancelOrDeleteJob={(jobId) => void handleCancelOrDeleteJob(jobId)}
              onCloseSelection={() => selectJobInUrl(null)}
            />
          )}

          {!selectedJobId && (
            <QueueSection
              isAdmin={isAdmin}
              summary={summary}
              jobs={jobs}
              selectedJobId={selectedJobId}
              onSelectJob={(jobId) => selectJobInUrl(jobId)}
              isLoading={jobsQuery.isPending || summaryQuery.isPending}
              errorMessage={queueErrorMessage}
              onRetryLoad={() => {
                void summaryQuery.refetch()
                void jobsQuery.refetch()
              }}
              onPauseQueue={() => void handlePauseQueue()}
              onResumeQueue={() => void handleResumeQueue()}
              isTogglingPause={pauseQueueMutation.isPending || resumeQueueMutation.isPending}
              onRetryAllFailed={() => void handleRetryFailed()}
              isRetryingFailed={retryFailedMutation.isPending}
              onClearCompleted={() => void handleClearCompleted()}
              isClearingCompleted={clearCompletedMutation.isPending}
              clearCompletedFeedback={clearCompletedFeedback}
              onAcceptAllReady={() => void handleAcceptAllReady()}
              isAcceptingAll={isAcceptingAll}
              importingJobId={importingJobId}
              retryingJobId={retryingJobId}
              deletingJobId={deletingJobId}
              onDirectImport={(jobId) => void handleDirectImport(jobId)}
              onRetryJob={(jobId) => void handleRetryJob(jobId)}
              onCancelOrDeleteJob={(jobId) => void handleCancelOrDeleteJob(jobId)}
              onOpenReleaseSourcePicker={handleOpenReleaseSourcePicker}
              onOpenTrackSourcePicker={handleOpenTrackSourcePicker}
              onOpenRedownloadConfirm={(jobId) => setRedownloadConfirmJobId(jobId)}
              openVersionTrackId={openVersionTrackId}
              onToggleVersions={(trackId) =>
                setOpenVersionTrackId((prev) => (prev === trackId ? null : trackId))
              }
              switchingTrackId={switchingTrackId}
              onSwitchVersion={(track, targetUrl, jobId) =>
                void handleSwitchTrackVersion(track, targetUrl, jobId)
              }
              previewingUrl={preview.previewingUrl}
              loadingPreviewUrl={preview.loadingUrl}
              onTogglePreview={(targetUrl) => void preview.togglePreview(targetUrl)}
            />
          )}

          <PreflightModal
            open={preflightOpen}
            url={preflightUrl}
            isLoading={preflightMutation.isPending && !preflightData}
            isStarting={createJobMutation.isPending}
            errorMessage={preflightError}
            data={preflightData}
            onClose={closePreflightModal}
            onConfirmDownload={(indices, pfId) => void handleConfirmPreflight(indices, pfId)}
          />

          <DiscographyModal
            open={discographyOpen}
            isLoading={discographyLoading}
            isSubmitting={createBatchMutation.isPending}
            errorMessage={discographyError}
            data={discographyData}
            onClose={() => {
              discographyAbortRef.current?.abort()
              setDiscographyOpen(false)
            }}
            onSubmitReleases={(urls) => void handleSubmitBatch(urls, true)}
          />

          <TrackSourcePickerModal
            context={trackPickerContext}
            onClose={() => setTrackPickerContext(null)}
            onApplied={(msg) => showFeedback('success', msg)}
          />

          <ReleaseSourcePickerModal
            context={releasePickerContext}
            onClose={() => setReleasePickerContext(null)}
            onApplied={(msg) => showFeedback('success', msg)}
          />

          <RedownloadRequestModal
            open={redownloadRequestOpen}
            onClose={() => setRedownloadRequestOpen(false)}
            onCreated={(res) => void handleRedownloadCreated(res)}
          />

          <RedownloadConfirmModal
            job={redownloadConfirmJob}
            onClose={() => setRedownloadConfirmJobId(null)}
            onConfirmed={(count) => showFeedback('success', `Сохранено дорожек в медиатеку: ${count}`)}
          />
        </div>
      )}
    </section>
  )
}
