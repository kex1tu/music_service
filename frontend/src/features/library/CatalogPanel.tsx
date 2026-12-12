import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { libraryApi, type CatalogReleaseSummary, type TrackTags } from '../../shared/api'
import { useConfirm } from '../../shared/ui/ConfirmProvider'

export function CatalogPanel({ track, onApply }: { track: TrackTags | null; onApply: (updates: Partial<TrackTags>) => void }) {
  const queryClient = useQueryClient()
  const confirm = useConfirm()
  const [query, setQuery] = useState('')
  const [submitted, setSubmitted] = useState('')
  const [release, setRelease] = useState<CatalogReleaseSummary | null>(null)
  const [matchedIndex, setMatchedIndex] = useState(0)
  const search = useQuery({ queryKey: ['library', 'catalog', submitted], queryFn: ({ signal }) => libraryApi.searchCatalog(submitted, signal), enabled: Boolean(submitted), retry: false })
  const details = useQuery({ queryKey: ['library', 'catalog-detail', release?.source, release?.id], queryFn: ({ signal }) => libraryApi.catalogRelease(release?.source === 'musicbrainz' ? 'musicbrainz' : 'deezer', release?.id ?? '', signal), enabled: Boolean(release && release.source !== 'shazam'), retry: false })
  const recognition = useMutation({ mutationFn: (path: string) => libraryApi.recognizeAudio(path) })
  const musicBrainz = useQuery({ queryKey: ['library', 'musicbrainz-status'], queryFn: ({ signal }) => libraryApi.musicBrainzStatus(signal), retry: false })
  const login = useMutation({ mutationFn: () => libraryApi.musicBrainzLogin() })
  const disconnect = useMutation({ mutationFn: () => libraryApi.musicBrainzDisconnect() })
  const results = search.data?.ok ? [search.data.data.deezer, search.data.data.musicbrainz, search.data.data.shazam].flatMap((source) => source.items ?? []) : []
  const detail = details.data?.ok ? details.data.data : null

  return <section className="tag-side-panel" aria-label="Сверка каталогов"><h3>Сверка с каталогом</h3><p>Предложение применяется только к черновику выбранной дорожки после вашего выбора.</p><div className="tag-catalog-detail"><h4>MusicBrainz</h4>{musicBrainz.data?.ok ? <><p>{musicBrainz.data.data.connected ? `Подключён: ${musicBrainz.data.data.username ?? 'аккаунт'}` : musicBrainz.data.data.configured ? 'Аккаунт не подключён' : 'OAuth не настроен на сервере'}</p>{musicBrainz.data.data.configured && (musicBrainz.data.data.connected ? <button type="button" disabled={disconnect.isPending} onClick={() => { void (async () => {
        if (!await confirm({ title: 'Отключить MusicBrainz?', message: 'Отключить подключённый аккаунт MusicBrainz?', confirmLabel: 'Отключить', destructive: true })) return
        const result = await disconnect.mutateAsync()
        if (result.ok) void queryClient.invalidateQueries({ queryKey: ['library', 'musicbrainz-status'] })
      })() }}>Отключить MusicBrainz</button> : <button type="button" disabled={login.isPending} onClick={() => void login.mutateAsync().then((result) => { if (result.ok && result.data.url.startsWith('https://musicbrainz.org/')) window.location.assign(result.data.url) })}>Подключить MusicBrainz</button>)}</> : <p>{musicBrainz.isPending ? 'Проверяем подключение…' : 'Статус MusicBrainz недоступен.'}</p>}{login.data && !login.data.ok && <p role="alert">{login.data.error.message}</p>}{disconnect.data && !disconnect.data.ok && <p role="alert">{disconnect.data.error.message}</p>}</div>
    {!track && <p>Выберите дорожку.</p>}
    {track && <><div className="tag-catalog-detail"><button type="button" disabled={!track.path || recognition.isPending} onClick={() => { if (track.path) recognition.mutate(track.path) }}>{recognition.isPending ? 'Распознаём…' : 'Распознать аудио'}</button>{recognition.data && !recognition.data.ok && <p role="alert">{recognition.data.error.message}</p>}{recognition.data?.ok && !recognition.data.data.recognized && <p>Аудио не распознано.</p>}{recognition.data?.ok && recognition.data.data.recognized && <div><p>Предложение: {recognition.data.data.title} — {recognition.data.data.artist}</p><button type="button" onClick={() => { const candidate = recognition.data; if (!candidate?.ok) return; onApply({ title: candidate.data.title || track.title, artist: candidate.data.artist || track.artist, album: candidate.data.album || track.album, year: candidate.data.year || track.year, genre: candidate.data.genre || track.genre }) }}>Применить предложенные теги</button></div>}</div><form onSubmit={(event) => { event.preventDefault(); setSubmitted(query.trim()); setRelease(null) }}><label>Артист и релиз <input value={query} onChange={(event) => setQuery(event.target.value)} placeholder={`${track.artist ?? ''} ${track.album ?? ''}`}/></label><button type="submit" disabled={!query.trim()}>Искать</button></form>
      {search.isPending && submitted && <p>Ищем в каталогах…</p>}
      {search.data && !search.data.ok && <p role="alert">{search.data.error.message}</p>}
      {search.data?.ok && !results.length && <p>Совпадения не найдены.</p>}
      {!!results.length && <ul className="tag-catalog-results">{results.map((item) => <li key={`${item.source}:${item.id}`}><button type="button" onClick={() => { setRelease(item); setMatchedIndex(0) }}><strong>{item.title}</strong><small>{item.artist} · {item.source} · {item.year ?? 'год неизвестен'} · {item.track_count} треков</small></button></li>)}</ul>}
      {release && <div className="tag-catalog-detail"><h4>{release.title}</h4>{release.source === 'shazam' ? <p>Для этого источника нет треклиста релиза. Выберите другой результат.</p> : <>{details.isPending && <p>Читаем треклист…</p>}{details.data && !details.data.ok && <p role="alert">{details.data.error.message}</p>}{detail && <><label>Сопоставить дорожку <select value={matchedIndex} onChange={(event) => setMatchedIndex(Number(event.target.value))}>{(detail.tracks ?? []).map((candidate, index) => <option key={`${candidate.disc_number}:${candidate.track_number}:${index}`} value={index}>{candidate.disc_number}.{candidate.track_number} {candidate.title} — {candidate.artist}</option>)}</select></label><button type="button" disabled={!detail.tracks?.[matchedIndex]} onClick={() => { const candidate = detail.tracks?.[matchedIndex]; if (!candidate) return; onApply({ title: candidate.title, artist: candidate.artist || track.artist, album: detail.title, album_artist: detail.artist, year: detail.year || track.year, genre: detail.genre || track.genre, track_number: candidate.track_number, disc_number: candidate.disc_number }) }}>Применить к черновику</button></>}</>}</div>}
    </>}
  </section>
}
