import { useEffect, useRef, useState } from 'react'
import { AlertTriangle, Check, ChevronDown, Disc, Pause, Play, Radio } from 'lucide-react'
import { getStreamPathUrl, type DownloadJob, type ResolvedTrack } from '../../../shared/api'
import { Button } from '../../../shared/ui/Button'
import {
  formatDelta,
  formatDuration,
  getTrackSourceState,
  getVersionBadge,
  isSourceSelectionBusy,
} from '../utils/formatters'

type TrackItemViewProps = {
  job: DownloadJob
  track: ResolvedTrack
  index: number
  isVersionsOpen: boolean
  onToggleVersions: (trackId: string) => void
  onOpenSourcePicker: (job: DownloadJob, track: ResolvedTrack) => void
  onSwitchVersion: (track: ResolvedTrack, targetUrl: string, jobId: string) => void
  switchingTrackId: string | null
  previewingUrl: string | null
  loadingPreviewUrl: string | null
  onTogglePreview: (url: string) => void
}

export function TrackItemView({
  job,
  track,
  index,
  isVersionsOpen,
  onToggleVersions,
  onOpenSourcePicker,
  onSwitchVersion,
  switchingTrackId,
  previewingUrl,
  loadingPreviewUrl,
  onTogglePreview,
}: TrackItemViewProps) {
  const [isPlayingFull, setIsPlayingFull] = useState(false)
  const [activeSpotSec, setActiveSpotSec] = useState<number | null>(null)
  const [streamError, setStreamError] = useState<string | null>(null)
  const streamAudioRef = useRef<HTMLAudioElement | null>(null)
  const spotTimerRef = useRef<number | null>(null)
  const playablePath = track.status === 'ready' ? track.converted_path : null

  useEffect(() => {
    const audioEl = streamAudioRef.current
    return () => {
      if (spotTimerRef.current !== null) {
        window.clearTimeout(spotTimerRef.current)
        spotTimerRef.current = null
      }
      if (audioEl && !audioEl.paused) {
        audioEl.pause()
      }
      setIsPlayingFull(false)
      setActiveSpotSec(null)
    }
  }, [playablePath])

  const sourceState = getTrackSourceState(track)
  const versionBadge = track.version_status ? getVersionBadge(track.version_status) : null
  const candidates = track.candidates ?? []
  const spots = track.quick_listen_spots ?? []

  function stopStagedAudio() {
    if (spotTimerRef.current !== null) {
      window.clearTimeout(spotTimerRef.current)
      spotTimerRef.current = null
    }
    if (streamAudioRef.current) {
      streamAudioRef.current.pause()
    }
    setIsPlayingFull(false)
    setActiveSpotSec(null)
  }

  function handlePlayStagedTrack() {
    if (!playablePath) {
      return
    }
    const audio = streamAudioRef.current
    if (!audio) {
      return
    }
    setStreamError(null)
    if (isPlayingFull) {
      stopStagedAudio()
      return
    }
    if (spotTimerRef.current !== null) {
      window.clearTimeout(spotTimerRef.current)
      spotTimerRef.current = null
    }
    setActiveSpotSec(null)
    audio.currentTime = 0
    void audio
      .play()
      .then(() => {
        setIsPlayingFull(true)
      })
      .catch(() => {
        setStreamError('Не удалось воспроизвести скачанный файл')
        setIsPlayingFull(false)
      })
  }

  function handlePlaySpot(timeSec: number) {
    if (!playablePath) {
      return
    }
    const audio = streamAudioRef.current
    if (!audio) {
      return
    }
    setStreamError(null)
    if (activeSpotSec === timeSec) {
      stopStagedAudio()
      return
    }
    if (spotTimerRef.current !== null) {
      window.clearTimeout(spotTimerRef.current)
      spotTimerRef.current = null
    }
    setIsPlayingFull(false)
    const targetTime = Math.max(0, timeSec - 1)
    audio.currentTime = targetTime
    void audio
      .play()
      .then(() => {
        setActiveSpotSec(timeSec)
        spotTimerRef.current = window.setTimeout(() => {
          audio.pause()
          setActiveSpotSec(null)
        }, 6000)
      })
      .catch(() => {
        setStreamError('Не удалось воспроизвести контрольный отрывок')
        setActiveSpotSec(null)
      })
  }

  return (
    <div className="dl-track-item">
      {playablePath && (
        <audio
          ref={streamAudioRef}
          preload="none"
          src={getStreamPathUrl(playablePath)}
          onEnded={() => {
            setIsPlayingFull(false)
            setActiveSpotSec(null)
          }}
          onError={() => {
            setStreamError('Ошибка потокового воспроизведения файла')
            setIsPlayingFull(false)
            setActiveSpotSec(null)
          }}
        />
      )}

      <div className="dl-track-main">
        <div className="dl-track-identity">
          {playablePath ? (
            <button
              type="button"
              className={`ui-icon-button dl-play-btn ${isPlayingFull ? 'is-playing' : ''}`}
              aria-label={isPlayingFull ? `Пауза: ${track.title}` : `Слушать трек: ${track.title}`}
              onClick={handlePlayStagedTrack}
            >
              {isPlayingFull ? <Pause size={14} aria-hidden="true" /> : <Play size={14} aria-hidden="true" />}
            </button>
          ) : (
            <span className="dl-track-num">{track.track_number || index + 1}</span>
          )}

          <div className="dl-track-text">
            <div className="dl-track-title">{track.title}</div>
            <div className="dl-track-artist">{track.artist}</div>
          </div>
        </div>

        <div className="dl-track-meta">
          <span className="dl-mono-muted">{formatDuration(track.duration)}</span>

          {track.source_audio ? (
            <span
              className="dl-badge dl-badge--neutral"
              title="Исходный аудиопоток. Rolloff измерен на фрагменте первой звуковой дорожки."
            >
              {track.source_audio.source_codec.toUpperCase()}
              {track.source_audio.source_bitrate ? ` · ${Math.round(track.source_audio.source_bitrate / 1000)} кбит/с` : ''}
              {track.source_audio.spectral_rolloff_hz
                ? ` · Rolloff ${(track.source_audio.spectral_rolloff_hz / 1000).toFixed(1).replace('.', ',')} кГц`
                : ' · Спектр: нет данных'}
            </span>
          ) : (
            (track.converted_path || track.error || track.status === 'ready') && (
              <span className="dl-muted-small">Исходник: нет данных</span>
            )
          )}

          {versionBadge && (
            <span className={`dl-badge dl-badge--${versionBadge.tone}`} title={versionBadge.tooltip}>
              {versionBadge.label}
            </span>
          )}

          {track.is_low_match && (
            <span
              className="dl-badge dl-badge--warning"
              title={`Точность совпадения ${Math.round(track.match_score ?? 0)}%. Рекомендуется проверить источник.`}
            >
              <AlertTriangle size={12} aria-hidden="true" />
              <span>{Math.round(track.match_score ?? 0)}%</span>
            </span>
          )}

          <Button
            size="compact"
            disabled={isSourceSelectionBusy(job.status)}
            title={isSourceSelectionBusy(job.status) ? 'Источник можно сменить после завершения обработки задачи' : undefined}
            onClick={() => onOpenSourcePicker(job, track)}
            aria-label={`${sourceState.actionLabel}: ${track.title}`}
          >
            <Radio size={13} aria-hidden="true" />
            <span>{sourceState.actionLabel}</span>
          </Button>

          {candidates.length > 1 && (
            <Button
              size="compact"
              onClick={() => onToggleVersions(track.track_id)}
              aria-expanded={isVersionsOpen}
              aria-label={`Выбрать альтернативную версию: ${track.title}`}
            >
              <Disc size={13} aria-hidden="true" />
              <span>Версии ({candidates.length})</span>
              <ChevronDown
                size={13}
                aria-hidden="true"
                className={isVersionsOpen ? 'dl-chevron-open' : ''}
              />
            </Button>
          )}
        </div>
      </div>

      {sourceState.attention && (
        <div className="dl-track-attention" role="status">
          <p>{sourceState.message}</p>
          {track.error && (
            <details className="dl-error-details">
              <summary>Подробности ошибки</summary>
              <pre>{track.error}</pre>
            </details>
          )}
        </div>
      )}

      {streamError && (
        <p className="dl-inline-error" role="alert">
          {streamError}
        </p>
      )}

      {spots.length > 0 && playablePath && (
        <div className="dl-spots-row">
          <span className="dl-muted-small">Проверить (6с):</span>
          {spots.map((spot) => {
            const isSpotPlaying = activeSpotSec === spot.time_sec
            return (
              <Button
                key={`${spot.time_sec}-${spot.word}`}
                size="compact"
                onClick={() => handlePlaySpot(spot.time_sec ?? 0)}
                title={spot.line_text ? `Строка: '${spot.line_text}'` : undefined}
                aria-label={`Прослушать отрывок: ${spot.word} на ${spot.time_str}`}
              >
                {isSpotPlaying ? <Pause size={12} aria-hidden="true" /> : <Play size={12} aria-hidden="true" />}
                <span>{spot.time_str}</span>
                <span>«{spot.word}»</span>
              </Button>
            )
          })}
        </div>
      )}

      {isVersionsOpen && candidates.length > 0 && (
        <div className="dl-versions-panel">
          <div className="dl-versions-header">
            <span>Кандидаты аудио ({candidates.length})</span>
            <span className="dl-muted-small">Предпрослушайте или выберите замену</span>
          </div>
          <div className="dl-versions-list">
            {candidates.map((candidate, candidateIndex) => {
              const candUrl = candidate.url ?? ''
              const isCurrent = candUrl === track.audio_source_url
              const isPreviewPlaying = previewingUrl === candUrl
              const isPreviewLoading = loadingPreviewUrl === candUrl
              const delta = candidate.delta ?? 0

              return (
                <div
                  key={candUrl || candidateIndex}
                  className={`dl-version-row ${isCurrent ? 'is-current' : ''}`}
                >
                  <div className="dl-version-info">
                    <div className="dl-version-title">
                      {isCurrent && <span className="dl-badge dl-badge--info">Текущая</span>}
                      <span>{candidate.title || 'Без названия'}</span>
                    </div>
                    <div className="dl-version-meta">
                      {candidate.uploader && <span>Автор: {candidate.uploader}</span>}
                      <span>Длит: {formatDuration(candidate.duration)}</span>
                      <span>Δ: {formatDelta(delta)}</span>
                    </div>
                  </div>
                  <div className="dl-version-actions">
                    <Button
                      size="compact"
                      loading={isPreviewLoading}
                      onClick={() => onTogglePreview(candUrl)}
                      aria-label={`${isPreviewPlaying ? 'Остановить' : 'Предпрослушать'} ${candidate.title ?? ''}`}
                    >
                      {isPreviewPlaying ? <Pause size={12} aria-hidden="true" /> : <Play size={12} aria-hidden="true" />}
                      <span>{isPreviewPlaying ? 'Стоп' : 'Превью'}</span>
                    </Button>
                    {isCurrent ? (
                      <span className="dl-selected-label">
                        <Check size={13} aria-hidden="true" />
                        <span>Выбрана</span>
                      </span>
                    ) : (
                      <Button
                        size="compact"
                        variant="primary"
                        loading={switchingTrackId === track.track_id}
                        disabled={!candUrl || switchingTrackId === track.track_id || isSourceSelectionBusy(job.status)}
                        onClick={() => onSwitchVersion(track, candUrl, job.id)}
                      >
                        Выбрать
                      </Button>
                    )}
                  </div>
                </div>
              )
            })}
          </div>
        </div>
      )}
    </div>
  )
}
