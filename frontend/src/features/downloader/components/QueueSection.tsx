import { Link } from 'react-router'
import { useState } from 'react'
import {
  CheckCheck,
  ChevronDown,
  Disc,
  ExternalLink,
  FolderInput,
  Pause,
  Play,
  RefreshCw,
  ShieldCheck,
  Trash2,
  X,
} from 'lucide-react'
import type { DownloadJob, QueueSummary, ResolvedTrack } from '../../../shared/api'
import { Button } from '../../../shared/ui/Button'
import type { FeedbackMessage } from '../types'
import {
  getHumanStatus,
  isSourceSelectionBusy,
  getStatusTone,
  getUnconfirmedRedownloadTracks,
  sortQueueJobs,
} from '../utils/formatters'
import { TrackItemView } from './TrackItemView'

type QueueSectionProps = {
  isAdmin: boolean
  summary: QueueSummary | undefined
  jobs: DownloadJob[]
  selectedJobId: string | null
  onSelectJob: (jobId: string) => void
  isLoading: boolean
  errorMessage: string | null
  onRetryLoad: () => void
  onPauseQueue: () => void
  onResumeQueue: () => void
  isTogglingPause: boolean
  onRetryAllFailed: () => void
  isRetryingFailed: boolean
  onClearCompleted: () => void
  isClearingCompleted: boolean
  clearCompletedFeedback: FeedbackMessage | null
  onAcceptAllReady: () => void
  isAcceptingAll: boolean
  importingJobId: string | null
  retryingJobId: string | null
  deletingJobId: string | null
  onDirectImport: (jobId: string) => void
  onRetryJob: (jobId: string) => void
  onCancelOrDeleteJob: (jobId: string) => void
  onOpenReleaseSourcePicker: (job: DownloadJob) => void
  onOpenTrackSourcePicker: (job: DownloadJob, track: ResolvedTrack) => void
  onOpenRedownloadConfirm: (jobId: string) => void
  openVersionTrackId: string | null
  onToggleVersions: (trackId: string) => void
  switchingTrackId: string | null
  onSwitchVersion: (track: ResolvedTrack, targetUrl: string, jobId: string) => void
  previewingUrl: string | null
  loadingPreviewUrl: string | null
  onTogglePreview: (url: string) => void
}

export function QueueSection({
  isAdmin,
  summary,
  jobs,
  selectedJobId,
  onSelectJob,
  isLoading,
  errorMessage,
  onRetryLoad,
  onPauseQueue,
  onResumeQueue,
  isTogglingPause,
  onRetryAllFailed,
  isRetryingFailed,
  onClearCompleted,
  isClearingCompleted,
  clearCompletedFeedback,
  onAcceptAllReady,
  isAcceptingAll,
  importingJobId,
  retryingJobId,
  deletingJobId,
  onDirectImport,
  onRetryJob,
  onCancelOrDeleteJob,
  onOpenReleaseSourcePicker,
  onOpenTrackSourcePicker,
  onOpenRedownloadConfirm,
  openVersionTrackId,
  onToggleVersions,
  switchingTrackId,
  onSwitchVersion,
  previewingUrl,
  loadingPreviewUrl,
  onTogglePreview,
}: QueueSectionProps) {
  const [expandedJobIds, setExpandedJobIds] = useState<Record<string, boolean>>({})
  const sortedJobs = sortQueueJobs(jobs)

  const activeCount = (summary?.active_jobs ?? 0) + (summary?.queued_jobs ?? 0)
  const readyJobs = sortedJobs.filter(
    (job) => !job.is_redownload && (job.status === 'READY' || job.status === 'PARTIAL_READY'),
  )
  const errorCount = sortedJobs.filter((job) => job.status === 'ERROR').length
  const totalTracks = summary?.total_tracks ?? 0
  const isPaused = Boolean(summary?.is_paused)
  const overallProgress = Math.min(100, Math.max(0, Math.round(summary?.overall_progress ?? 0)))

  function toggleExpanded(jobId: string) {
    setExpandedJobIds((prev) => ({ ...prev, [jobId]: !prev[jobId] }))
  }

  return (
    <section className="dl-card" aria-labelledby="queue-heading">
      <div className="dl-card-head">
        <div>
          <div className="dl-card-title-group">
            <h2 id="queue-heading" className="dl-card-title">
              Очередь задач
            </h2>
            {isPaused && <span className="dl-badge dl-badge--warning">Пауза</span>}
            {totalTracks > 0 && <span className="dl-mono-muted">{overallProgress}%</span>}
          </div>
          <p className="dl-muted-small">
            Активно: {activeCount} · Готово: {readyJobs.length} · Треков: {totalTracks}
          </p>
        </div>

        <div className="dl-action-row">
          {isAdmin && <Button
            size="compact"
            loading={isTogglingPause}
            onClick={isPaused ? onResumeQueue : onPauseQueue}
          >
            {isPaused ? <Play size={14} aria-hidden="true" /> : <Pause size={14} aria-hidden="true" />}
            <span>{isPaused ? 'Возобновить' : 'Пауза'}</span>
          </Button>}

          {isAdmin && errorCount > 0 && (
            <Button size="compact" loading={isRetryingFailed} onClick={onRetryAllFailed}>
              <RefreshCw size={14} aria-hidden="true" />
              <span>Ошибки ({errorCount})</span>
            </Button>
          )}

          {readyJobs.length > 0 && (
            <>
              <Button size="compact" variant="primary" loading={isAcceptingAll} onClick={onAcceptAllReady}>
                <CheckCheck size={14} aria-hidden="true" />
                <span>Принять все ({readyJobs.length})</span>
              </Button>
              <Link className="ui-button ui-button--compact dl-link-button" to="/library/staging?all=1">
                <ExternalLink size={14} aria-hidden="true" />
                <span>В теги всё ({readyJobs.length})</span>
              </Link>
            </>
          )}

          {isAdmin && <Button size="compact" loading={isClearingCompleted} onClick={onClearCompleted} title="Задачи с файлами для импорта останутся в очереди">
            <Trash2 size={14} aria-hidden="true" />
            <span>Очистить завершённые</span>
          </Button>}
        </div>
      </div>

      {clearCompletedFeedback && (
        <div className={clearCompletedFeedback.kind === 'error' ? 'dl-alert-box' : 'dl-notice-box'} role={clearCompletedFeedback.kind === 'error' ? 'alert' : 'status'}>
          {clearCompletedFeedback.text}
        </div>
      )}

      {errorMessage ? (
        <div className="dl-alert-box" role="alert">
          <p>{errorMessage}</p>
          <div className="dl-action-row">
            <Button size="compact" onClick={onRetryLoad}>
              Повторить
            </Button>
          </div>
        </div>
      ) : isLoading && sortedJobs.length === 0 ? (
        <div className="dl-empty-box" role="status">
          Загрузка очереди…
        </div>
      ) : sortedJobs.length === 0 ? (
        <div className="dl-empty-box">
          Очередь загрузок пуста. Вставьте ссылку выше, чтобы поставить трек или релиз в работу.
        </div>
      ) : (
        <ul className="dl-queue-list">
          {sortedJobs.map((job) => {
            const isSelected = selectedJobId === job.id
            const isExpanded = Boolean(expandedJobIds[job.id])
            const progress = Math.min(100, Math.max(0, Math.round(job.progress || 0)))
            const isReadyLike = job.status === 'READY' || job.status === 'PARTIAL_READY'
            const unconfirmed = getUnconfirmedRedownloadTracks(job)
            const canPickReleaseSource =
              job.status !== 'CANCELLED' &&
              (!job.is_redownload || (job.status === 'WAITING_SOURCE' && job.total_tracks > 1))
            const tracks = job.tracks ?? []
            const title = job.album_title
              ? `${job.artist_name ? `${job.artist_name} — ` : ''}${job.album_title}`
              : job.url

            return (
              <li key={job.id} className={`dl-queue-row ${isSelected ? 'is-selected' : ''}`}>
                <div className="dl-queue-row-top">
                  <div className="dl-queue-info">
                    <div className="dl-selected-badges">
                      <span className={`dl-badge dl-badge--${getStatusTone(job.status)}`}>
                        {getHumanStatus(job.status)}
                      </span>
                      {job.is_backfill && <span className="dl-badge dl-badge--info">Дозагрузка</span>}
                      {job.is_redownload && <span className="dl-badge dl-badge--warning">Повторная</span>}
                    </div>
                    <button
                      type="button"
                      className="dl-job-select-btn"
                      aria-current={isSelected ? 'true' : undefined}
                      onClick={() => onSelectJob(job.id)}
                    >
                      {title}
                    </button>
                    <p className={`dl-muted-small ${job.status === 'ERROR' ? 'dl-text-error' : ''}`}>
                      {job.status === 'ERROR'
                        ? `Ошибка: ${job.error || 'Сбой'}`
                        : job.current_step || 'Обработка...'}
                    </p>
                  </div>

                  <div className="dl-queue-progress">
                    {tracks.length > 0 && (
                      <Button
                        size="compact"
                        onClick={() => toggleExpanded(job.id)}
                        aria-expanded={isExpanded}
                      >
                        <span>Треки ({tracks.length})</span>
                        <ChevronDown
                          size={13}
                          aria-hidden="true"
                          className={isExpanded ? 'dl-chevron-open' : ''}
                        />
                      </Button>
                    )}
                    <div className="dl-mini-progress" aria-hidden="true">
                      <div className="dl-progress-fill" style={{ width: `${progress}%` }} />
                    </div>
                    <span className="dl-mono-muted">{progress}%</span>
                  </div>

                  <div className="dl-action-row">
                    {canPickReleaseSource && (
                      <Button size="compact" disabled={isSourceSelectionBusy(job.status)} title={isSourceSelectionBusy(job.status) ? 'Источник можно сменить после завершения обработки задачи' : undefined} onClick={() => onOpenReleaseSourcePicker(job)}>
                        <Disc size={13} aria-hidden="true" />
                        <span>Источник</span>
                      </Button>
                    )}

                    {isAdmin && isReadyLike && job.is_redownload && unconfirmed.length > 0 && (
                      <Button size="compact" variant="primary" onClick={() => onOpenRedownloadConfirm(job.id)}>
                        <ShieldCheck size={13} aria-hidden="true" />
                        <span>Подтвердить замену</span>
                      </Button>
                    )}

                    {isReadyLike && !job.is_redownload && (
                      <>
                        <Button
                          size="compact"
                          variant="primary"
                          loading={importingJobId === job.id}
                          onClick={() => onDirectImport(job.id)}
                        >
                          <FolderInput size={13} aria-hidden="true" />
                          <span>Принять</span>
                        </Button>
                        {job.is_backfill ? <Link className="ui-button ui-button--compact dl-link-button" to={`/library/backfill?job=${encodeURIComponent(job.id)}`}>
                          <ExternalLink size={13} aria-hidden="true" />
                          <span>В теги</span>
                        </Link> : <Link className="ui-button ui-button--compact dl-link-button" to={`/library/staging?job=${encodeURIComponent(job.id)}`}>
                          <ExternalLink size={13} aria-hidden="true" />
                          <span>В теги</span>
                        </Link>}
                      </>
                    )}

                    {job.status === 'ERROR' && (
                      <Button
                        size="compact"
                        loading={retryingJobId === job.id}
                        onClick={() => onRetryJob(job.id)}
                      >
                        <RefreshCw size={13} aria-hidden="true" />
                        <span>Повторить</span>
                      </Button>
                    )}

                    {(job.status === 'ERROR' || job.status === 'CANCELLED') && (
                      <Button
                        size="compact"
                        variant="danger"
                        loading={deletingJobId === job.id}
                        onClick={() => onCancelOrDeleteJob(job.id)}
                      >
                        <Trash2 size={13} aria-hidden="true" />
                        <span>Удалить</span>
                      </Button>
                    )}

                    {job.status !== 'READY' && job.status !== 'ERROR' && job.status !== 'CANCELLED' && (
                      <Button
                        size="compact"
                        variant="danger"
                        loading={deletingJobId === job.id}
                        onClick={() => onCancelOrDeleteJob(job.id)}
                      >
                        <X size={13} aria-hidden="true" />
                        <span>Отмена</span>
                      </Button>
                    )}
                  </div>
                </div>

                {isExpanded && tracks.length > 0 && (
                  <div className="dl-queue-tracks">
                    {tracks.map((track, idx) => (
                      <TrackItemView
                        key={track.track_id || `${job.id}-${idx}`}
                        job={job}
                        track={track}
                        index={idx}
                        isVersionsOpen={openVersionTrackId === track.track_id}
                        onToggleVersions={onToggleVersions}
                        onOpenSourcePicker={onOpenTrackSourcePicker}
                        onSwitchVersion={onSwitchVersion}
                        switchingTrackId={switchingTrackId}
                        previewingUrl={previewingUrl}
                        loadingPreviewUrl={loadingPreviewUrl}
                        onTogglePreview={onTogglePreview}
                      />
                    ))}
                  </div>
                )}
              </li>
            )
          })}
        </ul>
      )}
    </section>
  )
}
