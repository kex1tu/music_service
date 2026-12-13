import { Link } from 'react-router'
import {
  Check,
  Disc,
  ExternalLink,
  FolderInput,
  RefreshCw,
  ShieldCheck,
  Trash2,
  X,
} from 'lucide-react'
import type { DownloadJob, DownloadTracksResponse, ResolvedTrack } from '../../../shared/api'
import { Button } from '../../../shared/ui/Button'
import {
  getHumanError,
  getHumanStatus,
  isSourceSelectionBusy,
  getPipelineStepState,
  getSourceLabel,
  getStatusTone,
  getUnconfirmedRedownloadTracks,
} from '../utils/formatters'
import { TrackItemView } from './TrackItemView'

type SelectedJobPanelProps = {
  isAdmin: boolean
  job: DownloadJob
  tracksData: DownloadTracksResponse | undefined
  isLoadingTracks: boolean
  tracksError: string | null
  readyCount: number
  isImporting: boolean
  isRetrying: boolean
  isDeleting: boolean
  openVersionTrackId: string | null
  onToggleVersions: (trackId: string) => void
  switchingTrackId: string | null
  onSwitchVersion: (track: ResolvedTrack, targetUrl: string, jobId: string) => void
  previewingUrl: string | null
  loadingPreviewUrl: string | null
  previewError: string | null
  onTogglePreview: (url: string) => void
  onOpenTrackSourcePicker: (job: DownloadJob, track: ResolvedTrack) => void
  onOpenReleaseSourcePicker: (job: DownloadJob) => void
  onDirectImport: (jobId: string) => void
  onOpenRedownloadConfirm: (jobId: string) => void
  onRetryJob: (jobId: string) => void
  onCancelOrDeleteJob: (jobId: string) => void
  onCloseSelection: () => void
}

const PIPELINE_STEPS = ['Поиск', 'Источник', 'Скачивание', 'Теги', 'Медиатека']

export function SelectedJobPanel({
  isAdmin,
  job,
  tracksData,
  isLoadingTracks,
  tracksError,
  readyCount,
  isImporting,
  isRetrying,
  isDeleting,
  openVersionTrackId,
  onToggleVersions,
  switchingTrackId,
  onSwitchVersion,
  previewingUrl,
  loadingPreviewUrl,
  previewError,
  onTogglePreview,
  onOpenTrackSourcePicker,
  onOpenReleaseSourcePicker,
  onDirectImport,
  onOpenRedownloadConfirm,
  onRetryJob,
  onCancelOrDeleteJob,
  onCloseSelection,
}: SelectedJobPanelProps) {
  const isReadyLike = job.status === 'READY' || job.status === 'PARTIAL_READY'
  const statusTone = getStatusTone(job.status)
  const progress = Math.min(100, Math.max(0, Math.round(job.progress || 0)))
  const tracks = (isReadyLike && tracksData?.tracks ? tracksData.tracks : job.tracks) ?? []
  const unconfirmedRedownload = getUnconfirmedRedownloadTracks(job)
  const canPickReleaseSource =
    job.status !== 'CANCELLED' && (!job.is_redownload || (job.status === 'WAITING_SOURCE' && job.total_tracks > 1))
  const sourceSelectionBusy = isSourceSelectionBusy(job.status)

  const displayTitle = job.album_title
    ? `${job.artist_name ? `${job.artist_name} — ` : ''}${job.album_title}`
    : tracksData?.album
      ? `${tracksData.album_artist ? `${tracksData.album_artist} — ` : ''}${tracksData.album}`
      : job.url

  return (
    <section className="dl-card dl-selected-panel" aria-labelledby="selected-job-title">
      <div className="dl-selected-head">
        <div className="dl-selected-title-wrap">
          <div className="dl-selected-badges">
            <span className={`dl-badge dl-badge--${statusTone}`}>{getHumanStatus(job.status)}</span>
            <span className="dl-badge dl-badge--neutral">{getSourceLabel(job.source)}</span>
            {job.is_backfill && <span className="dl-badge dl-badge--info">Дозагрузка</span>}
            {job.is_redownload && <span className="dl-badge dl-badge--warning">Повторная загрузка</span>}
          </div>
          <h2 id="selected-job-title" className="dl-selected-title">
            {displayTitle}
          </h2>
          <p className="dl-muted-small dl-break-url">{job.current_step || 'Обработка...'}</p>
        </div>

        <Button
          size="compact"
          variant="ghost"
          onClick={onCloseSelection}
          aria-label="Скрыть детали выбранной задачи"
        >
          <X size={15} aria-hidden="true" />
          <span>Скрыть</span>
        </Button>
      </div>

      <div className="dl-progress-block">
        <div className="dl-progress-track" role="progressbar" aria-valuenow={progress} aria-valuemin={0} aria-valuemax={100}>
          <div className="dl-progress-fill" style={{ width: `${progress}%` }} />
        </div>
        <span className="dl-mono-muted">
          {job.total_tracks > 0 ? `${job.completed_tracks}/${job.total_tracks} · ` : ''}
          {progress}%
        </span>
      </div>

      <ol className="dl-pipeline" aria-label="Этапы конвейера загрузки">
        {PIPELINE_STEPS.map((label, idx) => {
          const stepNumber = idx + 1
          const state = getPipelineStepState(job, stepNumber)
          return (
            <li key={label} className={`dl-pipeline-step is-${state}`}>
              <span className="dl-pipeline-dot" aria-hidden="true">
                {state === 'completed' ? <Check size={12} /> : stepNumber}
              </span>
              <span className="dl-pipeline-label">{label}</span>
            </li>
          )
        })}
      </ol>

      {job.status === 'ERROR' && (
        <div className="dl-alert-box" role="alert">
          <h3>Сбой при обработке релиза</h3>
          <p>{getHumanError(job.error)}</p>
          {job.error && <p className="dl-tech-log">Технический лог: {job.error}</p>}
          <div className="dl-action-row">
            <Button size="compact" variant="primary" loading={isRetrying} onClick={() => onRetryJob(job.id)}>
              <RefreshCw size={14} aria-hidden="true" />
              <span>Повторить</span>
            </Button>
            {canPickReleaseSource && (
              <Button size="compact" onClick={() => onOpenReleaseSourcePicker(job)}>
                <Disc size={14} aria-hidden="true" />
                <span>Выбрать другой источник</span>
              </Button>
            )}
          </div>
        </div>
      )}

      {job.status === 'PARTIAL_READY' && (
        <div className="dl-notice-box" role="status">
          Готово частично: {job.completed_tracks} из {job.total_tracks} треков. Для оставшихся дорожек выберите источник вручную или примите готовые дорожки.
        </div>
      )}

      {previewError && (
        <div className="dl-alert-box" role="alert">
          <p>{previewError}</p>
        </div>
      )}

      {tracksError && (
        <div className="dl-alert-box" role="alert">
          <p>{tracksError}</p>
        </div>
      )}

      <div className="dl-action-row dl-action-row--toolbar">
        {canPickReleaseSource && sourceSelectionBusy && <span className="dl-muted-small">Источник можно сменить после завершения обработки задачи.</span>}
        {canPickReleaseSource && (
          <Button size="compact" disabled={sourceSelectionBusy} title={sourceSelectionBusy ? 'Дождитесь завершения обработки задачи' : undefined} onClick={() => onOpenReleaseSourcePicker(job)}>
            <Disc size={14} aria-hidden="true" />
            <span>{!job.is_backfill && !job.is_redownload && job.tracks?.length === 1 ? 'Источник трека' : 'Источник релиза'}</span>
          </Button>
        )}

        {isAdmin && isReadyLike && job.is_redownload && unconfirmedRedownload.length > 0 && (
          <Button size="compact" variant="primary" onClick={() => onOpenRedownloadConfirm(job.id)}>
            <ShieldCheck size={14} aria-hidden="true" />
            <span>Подтвердить замену ({unconfirmedRedownload.length})</span>
          </Button>
        )}

        {isReadyLike && !job.is_redownload && (
          <>
            <Button
              size="compact"
              variant="primary"
              loading={isImporting}
              disabled={isImporting}
              onClick={() => onDirectImport(job.id)}
            >
              <FolderInput size={14} aria-hidden="true" />
              <span>Принять в медиатеку</span>
            </Button>
            {job.is_backfill ? <Link className="ui-button ui-button--compact dl-link-button" to={`/library/backfill?job=${encodeURIComponent(job.id)}`}>
              <ExternalLink size={14} aria-hidden="true" />
              <span>Открыть в редакторе тегов</span>
            </Link> : <Link className="ui-button ui-button--compact dl-link-button" to={`/library/staging?job=${encodeURIComponent(job.id)}`}>
              <ExternalLink size={14} aria-hidden="true" />
              <span>Открыть в редакторе тегов</span>
            </Link>}
            {readyCount > 1 && (
              <Link className="ui-button ui-button--compact dl-link-button" to="/library/staging?all=1">
                <ExternalLink size={14} aria-hidden="true" />
                <span>В теги всё ({readyCount})</span>
              </Link>
            )}
          </>
        )}

        {job.status === 'ERROR' || job.status === 'CANCELLED' ? (
          <>
            {job.status === 'ERROR' && (
              <Button size="compact" loading={isRetrying} onClick={() => onRetryJob(job.id)}>
                <RefreshCw size={14} aria-hidden="true" />
                <span>Повторить</span>
              </Button>
            )}
            <Button size="compact" variant="danger" loading={isDeleting} onClick={() => onCancelOrDeleteJob(job.id)}>
              <Trash2 size={14} aria-hidden="true" />
              <span>Удалить</span>
            </Button>
          </>
        ) : job.status !== 'READY' ? (
          <Button size="compact" variant="danger" loading={isDeleting} onClick={() => onCancelOrDeleteJob(job.id)}>
            <X size={14} aria-hidden="true" />
            <span>Отменить</span>
          </Button>
        ) : null}
      </div>

      {isLoadingTracks && tracks.length === 0 ? (
        <p className="dl-muted-small">Загрузка дорожек задачи…</p>
      ) : (
        tracks.length > 0 && (
          <div className="dl-tracks-section">
            <div className="dl-tracks-head">
              <h3>
                Дорожки релиза ({tracks.length})
              </h3>
              {tracksData && (
                <span className="dl-muted-small">
                  {tracksData.album_artist ? `${tracksData.album_artist} · ` : ''}
                  {tracksData.album}
                  {tracksData.year ? ` (${tracksData.year})` : ''}
                </span>
              )}
            </div>
            <div className="dl-track-list">
              {tracks.map((track, idx) => (
                <TrackItemView
                  key={track.track_id || `${idx}-${track.title}`}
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
          </div>
        )
      )}
    </section>
  )
}
