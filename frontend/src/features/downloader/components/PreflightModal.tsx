import { useEffect, useRef, useState } from 'react'
import { Download, Music } from 'lucide-react'
import type { DownloadPreflightResponse, PreflightTrack } from '../../../shared/api'
import { Button } from '../../../shared/ui/Button'
import { Modal } from '../../../shared/ui/Dialog'
import { formatDuration } from '../utils/formatters'

type PreflightModalProps = {
  open: boolean
  url: string
  isLoading: boolean
  isStarting: boolean
  errorMessage: string | null
  data: DownloadPreflightResponse | null
  onClose: () => void
  onConfirmDownload: (selectedIndices: number[], preflightId: string) => void
}

function getStatusBadge(status: PreflightTrack['status']): { label: string; tone: 'success' | 'warning' | 'neutral' } {
  switch (status) {
    case 'NEW':
      return { label: 'Новый', tone: 'success' }
    case 'EXISTS_UPGRADE_AVAILABLE':
      return { label: 'Улучшение', tone: 'warning' }
    case 'EXISTS_HIGH_QUALITY':
    default:
      return { label: 'В базе (320k)', tone: 'neutral' }
  }
}

export function PreflightModal({
  open,
  url,
  isLoading,
  isStarting,
  errorMessage,
  data,
  onClose,
  onConfirmDownload,
}: PreflightModalProps) {
  const [selectedIndices, setSelectedIndices] = useState<Record<number, boolean>>({})
  const [hideExisting320k, setHideExisting320k] = useState(false)
  const selectAllRef = useRef<HTMLInputElement | null>(null)

  const tracks = data?.tracks ?? []
  const release = data?.release
  const summary = data?.summary

  useEffect(() => {
    if (!open || !data?.tracks) {
      setSelectedIndices({})
      setHideExisting320k(false)
      return
    }
    const next: Record<number, boolean> = {}
    for (const track of data.tracks) {
      if (track.index !== undefined && track.default_selected) {
        next[track.index] = true
      }
    }
    setSelectedIndices(next)
    setHideExisting320k(false)
  }, [data, open])

  const selectedList = tracks
    .map((track) => track.index)
    .filter((idx): idx is number => idx !== undefined && Boolean(selectedIndices[idx]))
    .sort((a, b) => a - b)

  const isAllSelected = tracks.length > 0 && selectedList.length === tracks.length
  const isIndeterminate = selectedList.length > 0 && selectedList.length < tracks.length

  useEffect(() => {
    if (selectAllRef.current) {
      selectAllRef.current.indeterminate = isIndeterminate
    }
  }, [isIndeterminate])

  const visibleTracks = hideExisting320k
    ? tracks.filter((track) => track.status !== 'EXISTS_HIGH_QUALITY')
    : tracks

  function toggleTrack(index: number | undefined) {
    if (index === undefined) {
      return
    }
    setSelectedIndices((prev) => {
      const next = { ...prev }
      if (next[index]) {
        delete next[index]
      } else {
        next[index] = true
      }
      return next
    })
  }

  function toggleAll(checked: boolean) {
    if (!checked) {
      setSelectedIndices({})
      return
    }
    const next: Record<number, boolean> = {}
    for (const track of tracks) {
      if (track.index !== undefined) {
        next[track.index] = true
      }
    }
    setSelectedIndices(next)
  }

  function selectOnlyNewAndUpgrade() {
    const next: Record<number, boolean> = {}
    for (const track of tracks) {
      if (
        track.index !== undefined &&
        (track.status === 'NEW' || track.status === 'EXISTS_UPGRADE_AVAILABLE')
      ) {
        next[track.index] = true
      }
    }
    setSelectedIndices(next)
  }

  function selectOnlyNew() {
    const next: Record<number, boolean> = {}
    for (const track of tracks) {
      if (track.index !== undefined && track.status === 'NEW') {
        next[track.index] = true
      }
    }
    setSelectedIndices(next)
  }

  return (
    <Modal
      open={open}
      onOpenChange={(nextOpen) => {
        if (!nextOpen) {
          onClose()
        }
      }}
      title="Предпросмотр релиза (Pre-Flight)"
      description={url}
      size="large"
    >
      {isLoading ? (
        <div className="dl-modal-state" role="status">
          Анализ релиза и проверка медиатеки…
        </div>
      ) : errorMessage ? (
        <div className="dl-alert-box" role="alert">
          <p>{errorMessage}</p>
        </div>
      ) : release ? (
        <div className="dl-preflight-layout">
          <aside className="dl-preflight-aside">
            <div className="dl-cover-box">
              {release.cover_url ? (
                <img src={release.cover_url} alt={`Обложка ${release.title ?? ''}`} />
              ) : (
                <div className="dl-cover-placeholder" aria-hidden="true">
                  <Music size={28} />
                </div>
              )}
            </div>
            <div className="dl-preflight-meta">
              <div className="dl-selected-badges">
                {release.is_playlist && <span className="dl-badge dl-badge--warning">Плейлист</span>}
              </div>
              <h3>{release.title || 'Неизвестный релиз'}</h3>
              <p className="dl-muted-small">{release.artist || 'Неизвестный артист'}</p>
              <p className="dl-muted-small">
                {release.year ? `${release.year}` : ''}
                {release.year && release.genre ? ' · ' : ''}
                {release.genre ?? ''}
              </p>

              <dl className="dl-stats-list">
                <div>
                  <dt>Всего треков</dt>
                  <dd>{release.total_tracks ?? tracks.length}</dd>
                </div>
                {summary?.fetched_tracks_count !== undefined && summary.fetched_tracks_count > 0 && (
                  <div>
                    <dt>Получено</dt>
                    <dd>{summary.fetched_tracks_count}</dd>
                  </div>
                )}
                {summary?.skipped_tracks_count !== undefined && summary.skipped_tracks_count > 0 && (
                  <div>
                    <dt>Пропущено</dt>
                    <dd className="dl-text-warning">{summary.skipped_tracks_count}</dd>
                  </div>
                )}
                <div>
                  <dt>Новые</dt>
                  <dd className="dl-text-success">{summary?.new_tracks_count ?? 0}</dd>
                </div>
                <div>
                  <dt>Кандидаты на улучшение</dt>
                  <dd className="dl-text-warning">{summary?.upgrade_available_count ?? 0}</dd>
                </div>
                <div>
                  <dt>В базе (320k)</dt>
                  <dd>{summary?.existing_high_quality_count ?? 0}</dd>
                </div>
              </dl>
            </div>
          </aside>

          <div className="dl-preflight-main">
            <div className="dl-preflight-filters">
              <div className="dl-action-row">
                <Button size="compact" onClick={selectOnlyNewAndUpgrade}>
                  Новые + кандидаты (
                  {(summary?.new_tracks_count ?? 0) + (summary?.upgrade_available_count ?? 0)})
                </Button>
                <Button size="compact" onClick={selectOnlyNew}>
                  Только новые ({summary?.new_tracks_count ?? 0})
                </Button>
              </div>
              {(summary?.existing_high_quality_count ?? 0) > 0 && (
                <label className="dl-checkbox-label">
                  <input
                    type="checkbox"
                    checked={hideExisting320k}
                    onChange={(event) => setHideExisting320k(event.target.checked)}
                  />
                  <span>Скрыть треки 320k ({summary?.existing_high_quality_count})</span>
                </label>
              )}
            </div>

            {tracks.length === 1 && tracks[0]?.status === 'EXISTS_HIGH_QUALITY' && (
              <div className="dl-notice-box" role="status">
                Этот трек уже есть в медиатеке в 320 kbps. Отметьте его вручную, если нужна повторная загрузка.
              </div>
            )}

            <div className="dl-preflight-list-wrap">
              <div className="dl-preflight-select-all">
                <label className="dl-checkbox-label">
                  <input
                    ref={selectAllRef}
                    type="checkbox"
                    checked={isAllSelected}
                    onChange={(event) => toggleAll(event.target.checked)}
                    aria-label="Выбрать все треки"
                  />
                  <span>Выбрать все треки</span>
                </label>
                <span className="dl-mono-muted">
                  Выбрано: {selectedList.length} из {tracks.length}
                </span>
              </div>

              <ul className="dl-preflight-tracks">
                {visibleTracks.map((track, idx) => {
                  const trackIdx = track.index ?? idx
                  const checked = Boolean(selectedIndices[trackIdx])
                  const badge = getStatusBadge(track.status)
                  return (
                    <li key={trackIdx} className={`dl-preflight-row ${checked ? 'is-selected' : ''}`}>
                      <label className="dl-preflight-check">
                        <input
                          type="checkbox"
                          checked={checked}
                          onChange={() => toggleTrack(trackIdx)}
                          aria-label={`Выбрать трек ${track.title ?? ''}`}
                        />
                        <span className="dl-track-num">{track.track_number || trackIdx + 1}</span>
                      </label>
                      <div className="dl-preflight-track-info">
                        <div className="dl-track-title">{track.title || 'Без названия'}</div>
                        <div className="dl-track-artist">{track.artist || '—'}</div>
                      </div>
                      <span className="dl-mono-muted">{formatDuration(track.duration)}</span>
                      <span
                        className={`dl-badge dl-badge--${badge.tone}`}
                        title={track.existing_track?.file_path}
                      >
                        {badge.label}
                      </span>
                    </li>
                  )
                })}
              </ul>
            </div>

            <div className="dl-modal-footer">
              <Button onClick={onClose} disabled={isStarting}>
                Отмена
              </Button>
              <Button
                variant="primary"
                loading={isStarting}
                disabled={selectedList.length === 0 || isStarting}
                onClick={() => onConfirmDownload(selectedList, data?.preflight_id ?? '')}
              >
                <Download size={15} aria-hidden="true" />
                <span>
                  {selectedList.length > 0
                    ? `Скачать выбранные (${selectedList.length})`
                    : 'Ничего не выбрано (0)'}
                </span>
              </Button>
            </div>
          </div>
        </div>
      ) : null}
    </Modal>
  )
}
