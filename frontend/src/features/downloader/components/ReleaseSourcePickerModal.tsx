import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { Check, Link2 } from 'lucide-react'
import {
  downloadsApi,
  type ReleaseCandidateItem,
  type ResolvedTrack,
  type VersionPolicy,
} from '../../../shared/api'
import { Button } from '../../../shared/ui/Button'
import { Modal } from '../../../shared/ui/Dialog'
import { Input } from '../../../shared/ui/Input'
import { useSwitchReleaseSourceMutation } from '../hooks/useDownloaderQueries'
import type { ReleasePickerContext } from '../types'
import {
  explainConflicts,
  formatApiError,
  formatDuration,
  getDurationDeltaTier,
  getSourceLabel,
} from '../utils/formatters'

type ReleaseSourcePickerModalProps = {
  context: ReleasePickerContext | null
  onClose: () => void
  onApplied: (message: string) => void
}

type CandidateTrackOption = NonNullable<ReleaseCandidateItem['tracks']>[number]

const POLICY_OPTIONS: Array<{ value: VersionPolicy; label: string }> = [
  { value: 'release', label: 'Как в выбранном релизе' },
  { value: 'uncensored', label: 'Предпочитать без цензуры' },
  { value: 'clean', label: 'Предпочитать clean' },
]

export function ReleaseSourcePickerModal({
  context,
  onClose,
  onApplied,
}: ReleaseSourcePickerModalProps) {
  const [activeTab, setActiveTab] = useState<'candidates' | 'direct'>('candidates')
  const [versionPolicy, setVersionPolicy] = useState<VersionPolicy>('release')
  const [artist, setArtist] = useState('')
  const [album, setAlbum] = useState('')
  const [targetTracks, setTargetTracks] = useState<ResolvedTrack[]>([])
  const [candidates, setCandidates] = useState<ReleaseCandidateItem[]>([])
  const [selectedCandidateIndex, setSelectedCandidateIndex] = useState(-1)
  const [manualOverrides, setManualOverrides] = useState<Record<number, CandidateTrackOption | null>>({})
  const [hasMoreSoundCloud, setHasMoreSoundCloud] = useState(false)
  const [albumOffset, setAlbumOffset] = useState(0)
  const [playlistOffset, setPlaylistOffset] = useState(0)
  const [albumToken, setAlbumToken] = useState('')
  const [playlistToken, setPlaylistToken] = useState('')
  const [isLoading, setIsLoading] = useState(false)
  const [isParsingUrl, setIsParsingUrl] = useState(false)
  const [directUrl, setDirectUrl] = useState('')
  const [directError, setDirectError] = useState<string | null>(null)
  const [errorMessage, setErrorMessage] = useState<string | null>(null)

  const abortRef = useRef<AbortController | null>(null)
  const switchReleaseMutation = useSwitchReleaseSourceMutation()

  const loadCandidates = useCallback(
    async (
      ctx: ReleasePickerContext,
      policy: VersionPolicy,
      expand = false,
      paging?: {
        albumOffset: number
        playlistOffset: number
        albumToken: string
        playlistToken: string
      },
    ) => {
      abortRef.current?.abort()
      const controller = new AbortController()
      abortRef.current = controller

      setIsLoading(true)
      setErrorMessage(null)

      const res = await downloadsApi.getReleaseCandidates(
        {
          job_id: ctx.jobId,
          artist: ctx.artist || undefined,
          album: ctx.album || undefined,
          version_policy: policy,
          soundcloud_limit: 30,
          ...(expand && paging
            ? {
                album_offset: paging.albumOffset,
                playlist_offset: paging.playlistOffset,
                album_token: paging.albumToken || undefined,
                playlist_token: paging.playlistToken || undefined,
              }
            : {}),
        },
        controller.signal,
      )

      if (controller.signal.aborted) {
        return
      }
      setIsLoading(false)

      if (!res.ok) {
        if (res.error.kind !== 'aborted') {
          setErrorMessage(formatApiError(res.error, 'Ошибка загрузки кандидатов релиза'))
        }
        return
      }

      const data = res.data
      if (data.artist) setArtist(data.artist)
      if (data.album) setAlbum(data.album)
      if (data.target_tracks && data.target_tracks.length > 0) {
        setTargetTracks(data.target_tracks)
      }

      const incoming = data.candidates ?? []
      if (expand) {
        setCandidates((prev) => {
          const seen = new Set(prev.map((item) => item.url))
          const merged = [...prev]
          for (const item of incoming) {
            if (!seen.has(item.url)) {
              merged.push(item)
              seen.add(item.url)
            }
          }
          return merged
        })
      } else {
        setCandidates(incoming)
        setSelectedCandidateIndex(incoming.length > 0 ? 0 : -1)
        setManualOverrides({})
      }

      setHasMoreSoundCloud(Boolean(data.has_more_soundcloud))
      setAlbumOffset(data.album_offset)
      setPlaylistOffset(data.playlist_offset)
      setAlbumToken(data.album_token ?? '')
      setPlaylistToken(data.playlist_token ?? '')

      if (!expand && incoming.length === 0) {
        setErrorMessage(
          'Кандидатов цельного релиза не найдено. Вы можете вставить прямую ссылку на сет или альбом.',
        )
      }
    },
    [],
  )

  useEffect(() => {
    if (!context) {
      abortRef.current?.abort()
      return
    }
    setActiveTab('candidates')
    setVersionPolicy(context.initialPolicy)
    setArtist(context.artist)
    setAlbum(context.album)
    setTargetTracks(context.targetTracks)
    setCandidates([])
    setSelectedCandidateIndex(-1)
    setManualOverrides({})
    setDirectUrl('')
    setDirectError(null)
    setErrorMessage(null)

    void loadCandidates(context, context.initialPolicy, false)

    return () => {
      abortRef.current?.abort()
    }
  }, [context, loadCandidates])

  const selectedCandidate =
    selectedCandidateIndex >= 0 && selectedCandidateIndex < candidates.length
      ? candidates[selectedCandidateIndex]
      : null

  const candidateGroups = useMemo(() => {
    const albums: Array<{ candidate: ReleaseCandidateItem; index: number }> = []
    const playlists: Array<{ candidate: ReleaseCandidateItem; index: number }> = []
    candidates.forEach((candidate, index) => {
      const type =
        candidate.result_type || (candidate.source === 'soundcloud_set' ? 'playlist' : 'album')
      if (type === 'playlist') {
        playlists.push({ candidate, index })
      } else {
        albums.push({ candidate, index })
      }
    })
    return [
      { type: 'album', label: 'Альбомы', items: albums },
      { type: 'playlist', label: 'Плейлисты', items: playlists },
    ].filter((group) => group.items.length > 0)
  }, [candidates])

  const getMappedTrack = useCallback(
    (targetIdx: number): CandidateTrackOption | null => {
      if (Object.prototype.hasOwnProperty.call(manualOverrides, targetIdx)) {
        return manualOverrides[targetIdx] ?? null
      }
      if (!selectedCandidate) {
        return null
      }
      const url = selectedCandidate.track_mapping[String(targetIdx)]
      if (!url || !selectedCandidate.tracks) {
        return null
      }
      return selectedCandidate.tracks.find((track) => track.direct_url === url) ?? null
    },
    [manualOverrides, selectedCandidate],
  )

  const matchedCount = useMemo(() => {
    let count = 0
    for (let i = 0; i < targetTracks.length; i += 1) {
      if (getMappedTrack(i)?.direct_url) {
        count += 1
      }
    }
    return count
  }, [getMappedTrack, targetTracks.length])

  async function handleParseDirectUrl() {
    const trimmed = directUrl.trim()
    if (!trimmed) {
      setDirectError('Вставьте ссылку на сет SoundCloud или альбом YouTube Music')
      return
    }
    setDirectError(null)
    setIsParsingUrl(true)

    const res = await downloadsApi.parseReleaseUrl({
      url: trimmed,
      artist,
      album,
      target_tracks: targetTracks,
      version_policy: versionPolicy,
    })

    setIsParsingUrl(false)
    if (!res.ok) {
      setDirectError(formatApiError(res.error, 'Не удалось разобрать ссылку на релиз'))
      return
    }

    setCandidates((prev) => [res.data, ...prev])
    setSelectedCandidateIndex(0)
    setManualOverrides({})
    setDirectUrl('')
    setActiveTab('candidates')
  }

  async function handleApply() {
    if (!context || (!selectedCandidate && Object.keys(manualOverrides).length === 0)) {
      return
    }
    setErrorMessage(null)
    const trackMapping: Record<string, string> = {}
    for (let i = 0; i < targetTracks.length; i += 1) {
      const mapped = getMappedTrack(i)
      if (mapped?.direct_url) {
        trackMapping[String(i)] = mapped.direct_url
      }
    }

    const res = await switchReleaseMutation.mutateAsync({
      job_id: context.jobId,
      version_policy: versionPolicy,
      missing_only: false,
      target_tracks: targetTracks,
      source_url: selectedCandidate?.url ?? '',
      track_mapping: trackMapping,
    })

    if (!res.ok) {
      setErrorMessage(res.error.kind === 'http' && res.error.status === 409
        ? 'Задача ещё обрабатывается. Дождитесь её завершения, затем повторите выбор источника.'
        : formatApiError(res.error, 'Не удалось применить источник релиза'))
      return
    }

    onApplied(
      `Источник релиза применён: обновлено дорожек ${res.data.updated_count} из ${res.data.total_tracks}.`,
    )
    onClose()
  }

  const selectableCandidateTracks = (selectedCandidate?.tracks ?? []).filter((t) => Boolean(t.direct_url))

  return (
    <Modal
      open={Boolean(context)}
      onOpenChange={(nextOpen) => {
        if (!nextOpen) {
          onClose()
        }
      }}
      title="Выбор цельного источника релиза"
      description={
        album || artist
          ? `${album || 'Без названия'}${artist ? ` — ${artist}` : ''}`
          : 'Сопоставление треклиста с кандидатами альбомов и сетов'
      }
      size="large"
    >
      {context && (
        <div className="dl-picker-layout">
          <div className="dl-picker-controls">
            <label className="dl-field-label">
              <span>Политика этой загрузки</span>
              <select
                className="ui-select"
                value={versionPolicy}
                onChange={(event) => {
                  const nextPolicy = event.target.value as VersionPolicy
                  setVersionPolicy(nextPolicy)
                  void loadCandidates(context, nextPolicy, false)
                }}
              >
                {POLICY_OPTIONS.map((opt) => (
                  <option key={opt.value} value={opt.value}>
                    {opt.label}
                  </option>
                ))}
              </select>
            </label>
          </div>

          <div className="dl-picker-tabs" role="tablist" aria-label="Источник цельного релиза">
            <button
              type="button"
              role="tab"
              aria-selected={activeTab === 'candidates'}
              className={`ui-tab ${activeTab === 'candidates' ? 'is-active' : ''}`}
              onClick={() => setActiveTab('candidates')}
            >
              Найденные релизы ({candidates.length})
            </button>
            <button
              type="button"
              role="tab"
              aria-selected={activeTab === 'direct'}
              className={`ui-tab ${activeTab === 'direct' ? 'is-active' : ''}`}
              onClick={() => setActiveTab('direct')}
            >
              Прямая ссылка на сет / альбом
            </button>
          </div>

          {activeTab === 'direct' ? (
            <div className="dl-picker-body" role="tabpanel">
              <div className="dl-direct-box">
                <Input
                  id="release-direct-url"
                  label="Ссылка на альбом или сет (SoundCloud, YouTube Music, Bandcamp)"
                  placeholder="https://soundcloud.com/artist/sets/album или https://music.youtube.com/playlist?list=..."
                  value={directUrl}
                  error={directError ?? undefined}
                  onChange={(event) => setDirectUrl(event.target.value)}
                />
                <div className="dl-action-row">
                  <Button
                    variant="primary"
                    loading={isParsingUrl}
                    onClick={() => void handleParseDirectUrl()}
                  >
                    <Link2 size={14} aria-hidden="true" />
                    <span>Разобрать и сопоставить</span>
                  </Button>
                </div>
              </div>
            </div>
          ) : (
            <div className="dl-picker-body" role="tabpanel">
              {isLoading && candidates.length === 0 ? (
                <div className="dl-modal-state" role="status">
                  Поиск альбомов и плейлистов на SoundCloud и YouTube Music…
                </div>
              ) : (
                <>
                  {errorMessage && (
                    <div className="dl-notice-box" role="status">
                      {errorMessage}
                    </div>
                  )}

                  {candidateGroups.map((group) => (
                    <div key={group.type} className="dl-release-group">
                      <h3>{group.label}</h3>
                      <div className="dl-release-candidates-grid">
                        {group.items.map(({ candidate, index }) => {
                          const isSelected = selectedCandidateIndex === index
                          const conflict = explainConflicts(candidate.evaluation)
                          const censorTone =
                            candidate.censor_status === 'red_flag'
                              ? 'error'
                              : candidate.censor_status === 'recommended'
                                ? 'success'
                                : 'neutral'
                          return (
                            <button
                              key={candidate.url || `${candidate.id}-${index}`}
                              type="button"
                              className={`dl-rel-cand-card ${isSelected ? 'is-selected' : ''}`}
                              aria-pressed={isSelected}
                              onClick={() => {
                                setSelectedCandidateIndex(index)
                                setManualOverrides({})
                              }}
                            >
                              <div className="dl-rel-cand-top">
                                <span className="dl-badge dl-badge--info">
                                  {getSourceLabel(candidate.source)}
                                </span>
                                <span className="dl-badge dl-badge--neutral">
                                  {candidate.matched_count}/{candidate.total_count} (
                                  {Math.round(candidate.matched_ratio * 100)}%)
                                </span>
                              </div>
                              <strong className="dl-release-title">{candidate.title}</strong>
                              <span className="dl-muted-small">{candidate.artist}</span>
                              <div className="dl-selected-badges">
                                {candidate.censor_badge && (
                                  <span className={`dl-badge dl-badge--${censorTone}`}>
                                    {candidate.censor_badge}
                                  </span>
                                )}
                                <span className="dl-mono-muted">Оценка: {candidate.score}/100</span>
                              </div>
                              <span className="dl-muted-small">
                                Пропусков: {candidate.missing_tracks} · доп: {candidate.extra_tracks}
                                {candidate.ambiguous_tracks ? ` · спорных: ${candidate.ambiguous_tracks}` : ''}
                              </span>
                              {candidate.mapping_limited && (
                                <span className="dl-text-warning dl-muted-small">
                                  Треклист слишком большой для цельного сопоставления
                                </span>
                              )}
                              {conflict && <span className="dl-text-warning dl-muted-small">{conflict}</span>}
                            </button>
                          )
                        })}
                      </div>
                    </div>
                  ))}

                  {hasMoreSoundCloud && (
                    <div className="dl-action-row">
                      <Button
                        loading={isLoading}
                        onClick={() =>
                          void loadCandidates(context, versionPolicy, true, {
                            albumOffset,
                            playlistOffset,
                            albumToken,
                            playlistToken,
                          })
                        }
                      >
                        Больше альбомов и плейлистов SoundCloud
                      </Button>
                    </div>
                  )}

                  {selectedCandidate && targetTracks.length > 0 && (
                    <div className="dl-side-by-side">
                      <div className="dl-tracks-head">
                        <h3>Сравнение треклистов</h3>
                        <span className="dl-mono-muted">
                          Сопоставлено: {matchedCount} из {targetTracks.length}
                        </span>
                      </div>

                      <ul className="dl-mapping-list">
                        {targetTracks.map((target, tIdx) => {
                          const mapped = getMappedTrack(tIdx)
                          const delta = getDurationDeltaTier(target.duration, mapped?.duration)
                          const selectedValue = mapped?.direct_url ?? '__none__'

                          return (
                            <li key={target.track_id || tIdx} className="dl-mapping-row">
                              <div className="dl-mapping-target">
                                <span className="dl-track-num">{target.track_number || tIdx + 1}</span>
                                <div className="dl-track-text">
                                  <div className="dl-track-title">{target.title}</div>
                                  <div className="dl-track-artist">
                                    {target.artist} · {formatDuration(target.duration)}
                                  </div>
                                </div>
                              </div>

                              <div className="dl-mapping-cand">
                                {mapped ? (
                                  <div className="dl-track-text">
                                    <div className="dl-track-title dl-text-success">{mapped.title}</div>
                                    <div className="dl-track-artist">
                                      {mapped.artist || '—'} · {formatDuration(mapped.duration)} (
                                      <span className={`dl-text-${delta.tone}`}>{delta.text}</span>)
                                    </div>
                                  </div>
                                ) : (
                                  <span className="dl-muted-small dl-text-error">
                                    Нет совпадения (будет найден поштучно)
                                  </span>
                                )}

                                <select
                                  className="ui-select dl-mapping-select"
                                  aria-label={`Выбрать дорожку кандидата для ${target.title}`}
                                  value={selectedValue}
                                  onChange={(event) => {
                                    const val = event.target.value
                                    if (val === '__none__') {
                                      setManualOverrides((prev) => ({ ...prev, [tIdx]: null }))
                                      return
                                    }
                                    const found = selectableCandidateTracks.find((t) => t.direct_url === val)
                                    if (found) {
                                      setManualOverrides((prev) => ({ ...prev, [tIdx]: found }))
                                    }
                                  }}
                                >
                                  <option value="__none__">Исключить (поштучный поиск)</option>
                                  {selectableCandidateTracks.map((cTrack) => (
                                    <option key={cTrack.direct_url} value={cTrack.direct_url}>
                                      {cTrack.index ? `${cTrack.index}. ` : ''}
                                      {cTrack.title} ({formatDuration(cTrack.duration)})
                                    </option>
                                  ))}
                                </select>
                              </div>
                            </li>
                          )
                        })}
                      </ul>
                    </div>
                  )}
                </>
              )}
            </div>
          )}

          <div className="dl-modal-footer">
            <span className="dl-muted-small">
              {selectedCandidate
                ? `Будет взято из релиза: ${matchedCount} из ${targetTracks.length}`
                : 'Выберите релиз-кандидат'}
            </span>
            <div className="dl-action-row">
              <Button onClick={onClose} disabled={switchReleaseMutation.isPending}>
                Отмена
              </Button>
              <Button
                variant="primary"
                loading={switchReleaseMutation.isPending}
                disabled={
                  switchReleaseMutation.isPending ||
                  (!selectedCandidate && Object.keys(manualOverrides).length === 0)
                }
                onClick={() => void handleApply()}
              >
                <Check size={14} aria-hidden="true" />
                <span>Применить и скачать релиз</span>
              </Button>
            </div>
          </div>
        </div>
      )}
    </Modal>
  )
}
