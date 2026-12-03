import { useCallback, useEffect, useRef, useState } from 'react'
import { Check, Link2, Pause, Play, Search } from 'lucide-react'
import {
  downloadsApi,
  type CandidateTrackItem,
  type VersionPolicy,
} from '../../../shared/api'
import { Button } from '../../../shared/ui/Button'
import { Modal } from '../../../shared/ui/Dialog'
import { Input } from '../../../shared/ui/Input'
import { useAudioPreview } from '../hooks/useAudioPreview'
import { useSwitchTrackVersionMutation } from '../hooks/useDownloaderQueries'
import type { TrackPickerContext } from '../types'
import {
  explainConflicts,
  formatApiError,
  formatDelta,
  formatDuration,
  getSourceLabel,
} from '../utils/formatters'

type TrackSourcePickerModalProps = {
  context: TrackPickerContext | null
  onClose: () => void
  onApplied: (message: string) => void
}

const POLICY_OPTIONS: Array<{ value: VersionPolicy; label: string }> = [
  { value: 'release', label: 'Как в выбранном релизе' },
  { value: 'uncensored', label: 'Предпочитать без цензуры' },
  { value: 'clean', label: 'Предпочитать clean' },
]

export function TrackSourcePickerModal({
  context,
  onClose,
  onApplied,
}: TrackSourcePickerModalProps) {
  const [activeTab, setActiveTab] = useState<'search' | 'direct'>('search')
  const [versionPolicy, setVersionPolicy] = useState<VersionPolicy>('release')
  const [searchQuery, setSearchQuery] = useState('')
  const [directUrl, setDirectUrl] = useState('')
  const [soundCloudLimit, setSoundCloudLimit] = useState(30)
  const [hasMoreSoundCloud, setHasMoreSoundCloud] = useState(false)
  const [candidates, setCandidates] = useState<CandidateTrackItem[]>([])
  const [isLoading, setIsLoading] = useState(false)
  const [searchError, setSearchError] = useState<string | null>(null)
  const [submitError, setSubmitError] = useState<string | null>(null)

  const searchAbortRef = useRef<AbortController | null>(null)
  const switchMutation = useSwitchTrackVersionMutation()
  const preview = useAudioPreview()
  const { stopPreview } = preview

  const runSearch = useCallback(
    async (
      ctx: TrackPickerContext,
      query: string,
      policy: VersionPolicy,
      limit: number,
    ) => {
      const q = query.trim()
      if (!q && !ctx.title && !ctx.artist) {
        return
      }
      searchAbortRef.current?.abort()
      const controller = new AbortController()
      searchAbortRef.current = controller

      setIsLoading(true)
      setSearchError(null)
      stopPreview()

      const res = await downloadsApi.getCandidates(
        {
          q,
          artist: ctx.artist,
          title: ctx.title,
          duration: ctx.expectedDuration || 0,
          isrc: ctx.isrc || undefined,
          version_policy: policy,
          soundcloud_limit: limit,
        },
        controller.signal,
      )

      if (controller.signal.aborted) {
        return
      }
      setIsLoading(false)

      if (!res.ok) {
        if (res.error.kind !== 'aborted') {
          setSearchError(formatApiError(res.error, 'Ошибка поиска кандидатов'))
        }
        return
      }

      const list = res.data.candidates ?? []
      setCandidates(list)
      const scCount = list.filter((item) => item.source === 'soundcloud').length
      setHasMoreSoundCloud(limit < 100 && scCount >= limit)
      if (list.length === 0) {
        setSearchError('По запросу кандидатов не найдено. Попробуйте уточнить поисковый запрос или вставьте прямую ссылку.')
      }
    },
    [stopPreview],
  )

  useEffect(() => {
    if (!context) {
      searchAbortRef.current?.abort()
      stopPreview()
      return
    }
    const initialQuery = [context.artist, context.title].filter(Boolean).join(' - ')
    setActiveTab('search')
    setVersionPolicy('release')
    setSearchQuery(initialQuery)
    setDirectUrl('')
    setSoundCloudLimit(30)
    setHasMoreSoundCloud(false)
    setCandidates([])
    setSearchError(null)
    setSubmitError(null)
    void runSearch(context, initialQuery, 'release', 30)

    return () => {
      searchAbortRef.current?.abort()
    }
  }, [context, runSearch, stopPreview])

  async function applySource(targetUrl: string) {
    if (!context) {
      return
    }
    const trimmed = targetUrl.trim()
    if (!trimmed) {
      setSubmitError('Вставьте ссылку на аудиоисточник')
      return
    }
    setSubmitError(null)
    preview.stopPreview()

    const result = await switchMutation.mutateAsync({
      trackId: context.trackId,
      payload: {
        job_id: context.jobId ?? undefined,
        target_url: trimmed,
        version_policy: versionPolicy,
      },
    })

    if (!result.ok) {
      setSubmitError(formatApiError(result.error, 'Не удалось привязать источник трека'))
      return
    }

    onApplied(`Источник обновлён для «${context.title || context.trackId}».`)
    onClose()
  }

  return (
    <Modal
      open={Boolean(context)}
      onOpenChange={(nextOpen) => {
        if (!nextOpen) {
          preview.stopPreview()
          onClose()
        }
      }}
      title="Выбор источника дорожки"
      description={
        context
          ? `#${context.trackNumber} · ${context.title}${context.artist ? ` — ${context.artist}` : ''}${
              context.expectedDuration > 0 ? ` · Эталон: ${formatDuration(context.expectedDuration)}` : ''
            }`
          : undefined
      }
      size="large"
    >
      {context && (
        <div className="dl-picker-layout">
          <div className="dl-picker-tabs" role="tablist" aria-label="Режим выбора источника">
            <button
              type="button"
              role="tab"
              aria-selected={activeTab === 'search'}
              className={`ui-tab ${activeTab === 'search' ? 'is-active' : ''}`}
              onClick={() => setActiveTab('search')}
            >
              Мульти-поиск кандидатов (SC + YTM + YT)
            </button>
            <button
              type="button"
              role="tab"
              aria-selected={activeTab === 'direct'}
              className={`ui-tab ${activeTab === 'direct' ? 'is-active' : ''}`}
              onClick={() => setActiveTab('direct')}
            >
              Прямая ссылка
            </button>
          </div>

          {activeTab === 'search' ? (
            <div className="dl-picker-body" role="tabpanel">
              <div className="dl-picker-controls">
                <label className="dl-field-label">
                  <span>Политика версии</span>
                  <select
                    className="ui-select"
                    value={versionPolicy}
                    onChange={(event) => {
                      const nextPolicy = event.target.value as VersionPolicy
                      setVersionPolicy(nextPolicy)
                      setSoundCloudLimit(30)
                      void runSearch(context, searchQuery, nextPolicy, 30)
                    }}
                  >
                    {POLICY_OPTIONS.map((opt) => (
                      <option key={opt.value} value={opt.value}>
                        {opt.label}
                      </option>
                    ))}
                  </select>
                </label>

                <div className="dl-search-row">
                  <div className="dl-search-input-wrap dl-search-input-wrap--grow">
                    <Search size={14} aria-hidden="true" />
                    <input
                      type="search"
                      className="ui-input dl-search-input"
                      value={searchQuery}
                      onChange={(event) => setSearchQuery(event.target.value)}
                      onKeyDown={(event) => {
                        if (event.key === 'Enter') {
                          event.preventDefault()
                          setSoundCloudLimit(30)
                          void runSearch(context, searchQuery, versionPolicy, 30)
                        }
                      }}
                      aria-label="Поисковый запрос трека"
                      placeholder="Исполнитель - Название…"
                    />
                  </div>
                  <Button
                    loading={isLoading}
                    onClick={() => {
                      setSoundCloudLimit(30)
                      void runSearch(context, searchQuery, versionPolicy, 30)
                    }}
                  >
                    Искать
                  </Button>
                </div>
              </div>

              {preview.previewError && (
                <div className="dl-alert-box" role="alert">
                  <p>{preview.previewError}</p>
                </div>
              )}

              {isLoading && candidates.length === 0 ? (
                <div className="dl-modal-state" role="status">
                  Поиск кандидатов на YouTube Music, SoundCloud и YouTube…
                </div>
              ) : searchError && candidates.length === 0 ? (
                <div className="dl-notice-box" role="status">
                  {searchError}
                </div>
              ) : (
                <>
                  <ul className="dl-candidate-list">
                    {candidates.map((cand, idx) => {
                      const isPlaying = preview.previewingUrl === cand.url
                      const isLoadingClip = preview.loadingUrl === cand.url
                      const conflictText = explainConflicts(cand.evaluation)
                      return (
                        <li key={cand.url || `${cand.id}-${idx}`} className="dl-candidate-card">
                          <div className="dl-candidate-main">
                            <div className="dl-selected-badges">
                              <span className="dl-badge dl-badge--info">{getSourceLabel(cand.source)}</span>
                              {cand.is_topic && <span className="dl-badge dl-badge--success">Topic</span>}
                              <span className="dl-mono-muted">Совпадение: {cand.score}/100</span>
                              {cand.bitrate_info && (
                                <span className="dl-badge dl-badge--neutral">{cand.bitrate_info}</span>
                              )}
                            </div>
                            <strong className="dl-candidate-title">{cand.title}</strong>
                            <div className="dl-version-meta">
                              <span>Автор: {cand.uploader || 'Не указан'}</span>
                              <span>Длит: {formatDuration(cand.duration)}</span>
                              {context.expectedDuration > 0 && (
                                <span>Δ = {formatDelta(cand.delta_seconds)}</span>
                              )}
                            </div>
                            {cand.search_incomplete && (
                              <p className="dl-text-warning dl-muted-small">
                                Часть источников недоступна; выдача неполная.
                              </p>
                            )}
                            {conflictText && (
                              <p className="dl-text-warning dl-muted-small">{conflictText}</p>
                            )}
                          </div>

                          <div className="dl-version-actions">
                            <Button
                              size="compact"
                              loading={isLoadingClip}
                              onClick={() => void preview.togglePreview(cand.url)}
                              aria-label={`${isPlaying ? 'Остановить' : 'Предпрослушать'} ${cand.title}`}
                            >
                              {isPlaying ? <Pause size={13} aria-hidden="true" /> : <Play size={13} aria-hidden="true" />}
                              <span>{isPlaying ? 'Стоп' : 'Превью'}</span>
                            </Button>
                            <Button
                              size="compact"
                              variant="primary"
                              loading={switchMutation.isPending}
                              disabled={switchMutation.isPending}
                              onClick={() => void applySource(cand.url)}
                            >
                              <Check size={13} aria-hidden="true" />
                              <span>Выбрать</span>
                            </Button>
                          </div>
                        </li>
                      )
                    })}
                  </ul>

                  {hasMoreSoundCloud && (
                    <div className="dl-action-row">
                      <Button
                        loading={isLoading}
                        onClick={() => {
                          const nextLimit = Math.min(100, soundCloudLimit + 30)
                          setSoundCloudLimit(nextLimit)
                          void runSearch(context, searchQuery, versionPolicy, nextLimit)
                        }}
                      >
                        Больше треков SoundCloud
                      </Button>
                    </div>
                  )}
                </>
              )}
            </div>
          ) : (
            <div className="dl-picker-body" role="tabpanel">
              <div className="dl-direct-box">
                <Input
                  id="track-direct-source-url"
                  label="Прямая ссылка на трек (YouTube, YouTube Music, SoundCloud или Bandcamp)"
                  placeholder="https://soundcloud.com/artist/track или https://music.youtube.com/watch?v=..."
                  value={directUrl}
                  onChange={(event) => setDirectUrl(event.target.value)}
                />
                <div className="dl-action-row">
                  <Button
                    variant="primary"
                    loading={switchMutation.isPending}
                    onClick={() => void applySource(directUrl)}
                  >
                    <Link2 size={14} aria-hidden="true" />
                    <span>Привязать и скачать</span>
                  </Button>
                </div>
              </div>
            </div>
          )}

          {submitError && (
            <div className="dl-alert-box" role="alert">
              <p>{submitError}</p>
            </div>
          )}

          <div className="dl-modal-footer">
            <span className="dl-muted-small">Выбранный источник сохраняется для этой задачи.</span>
            <Button onClick={onClose}>Закрыть</Button>
          </div>
        </div>
      )}
    </Modal>
  )
}
