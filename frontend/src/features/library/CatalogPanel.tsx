import { useState } from 'react'
import { useMutation, useQuery } from '@tanstack/react-query'
import { libraryApi, type CatalogReleaseSummary, type TrackTags } from '../../shared/api'

export function CatalogPanel({ track, onApply }: { track: TrackTags | null; onApply: (updates: Partial<TrackTags>) => void }) {
  const [query, setQuery] = useState('')
  const [submitted, setSubmitted] = useState('')
  const [artistSubmitted, setArtistSubmitted] = useState('')
  const [artistId, setArtistId] = useState('')
  const [release, setRelease] = useState<CatalogReleaseSummary | null>(null)
  const [matchedIndex, setMatchedIndex] = useState(0)
  const search = useQuery({ queryKey: ['library', 'catalog', submitted], queryFn: ({ signal }) => libraryApi.searchCatalog(submitted, signal), enabled: Boolean(submitted), retry: false })
  const artists = useQuery({ queryKey: ['library', 'musicbrainz-artists', artistSubmitted], queryFn: ({ signal }) => libraryApi.searchMusicBrainzArtists(artistSubmitted, signal), enabled: Boolean(artistSubmitted), retry: false })
  const discography = useQuery({ queryKey: ['library', 'musicbrainz-artist-releases', artistId], queryFn: ({ signal }) => libraryApi.musicBrainzArtistReleases(artistId, signal), enabled: Boolean(artistId), retry: false })
  const details = useQuery({ queryKey: ['library', 'catalog-detail', release?.source, release?.id], queryFn: ({ signal }) => libraryApi.catalogRelease(release?.source === 'musicbrainz' ? 'musicbrainz' : 'deezer', release?.id ?? '', signal), enabled: Boolean(release && release.source !== 'shazam'), retry: false })
  const recognition = useMutation({ mutationFn: (path: string) => libraryApi.recognizeAudio(path) })
  const results = search.data?.ok ? [search.data.data.deezer, search.data.data.musicbrainz, search.data.data.shazam].flatMap((source) => source.items ?? []) : []
  const detail = details.data?.ok ? details.data.data : null

  return <section className="tag-side-panel" aria-label="Сверка каталогов"><h3>Сверка с каталогом</h3><p>Предложение применяется только к черновику выбранной дорожки после вашего выбора.</p>
    {!track && <p>Выберите дорожку.</p>}
    {track && <><div className="tag-catalog-detail"><button type="button" disabled={!track.path || recognition.isPending} onClick={() => { if (track.path) recognition.mutate(track.path) }}>{recognition.isPending ? 'Распознаём…' : 'Распознать аудио'}</button>{recognition.data && !recognition.data.ok && <p role="alert">{recognition.data.error.message}</p>}{recognition.data?.ok && !recognition.data.data.recognized && <div><p>Предложение: {recognition.data.data.title} — {recognition.data.data.artist}</p><button type="button" onClick={() => { const candidate = recognition.data; if (!candidate?.ok) return; onApply({ title: candidate.data.title || track.title, artist: candidate.data.artist || track.artist, album: candidate.data.album || track.album, year: candidate.data.year || track.year, genre: candidate.data.genre || track.genre }) }}>Применить предложенные теги</button></div>}</div><form onSubmit={(event) => { event.preventDefault(); setSubmitted(query.trim()); setRelease(null) }}><label>Артист и релиз <input value={query} onChange={(event) => setQuery(event.target.value)} placeholder={`${track.artist ?? ''} ${track.album ?? ''}`}/></label><button type="submit" disabled={!query.trim()}>Искать</button><button type="button" disabled={!query.trim()} onClick={() => { setArtistSubmitted(query.trim()); setArtistId('') }}>Найти исполнителя</button></form>
      {artists.isPending && artistSubmitted && <p>Ищем исполнителей MusicBrainz…</p>}
      {artists.data && !artists.data.ok && <p role="alert">{artists.data.error.message}</p>}
      {artists.data?.ok && !artists.data.data.length && <p>Исполнители не найдены.</p>}
      {artists.data?.ok && !!artists.data.data.length && <ul className="tag-catalog-results" aria-label="Исполнители MusicBrainz">{artists.data.data.map((artist) => <li key={artist.id}><button type="button" onClick={() => setArtistId(artist.id)}><strong>{artist.name}</strong><small>{artist.disambiguation ? `${artist.disambiguation} · ` : ''}MBID: {artist.id}</small></button></li>)}</ul>}
      {artistId && <div className="tag-catalog-detail"><h4>Дискография {artists.data?.ok ? artists.data.data.find((artist) => artist.id === artistId)?.name : ''}</h4>{discography.isPending && <p>Читаем дискографию…</p>}{discography.data && !discography.data.ok && <p role="alert">{discography.data.error.message}</p>}{discography.data?.ok && !discography.data.data.length && <p>Релизы не найдены.</p>}{discography.data?.ok && !!discography.data.data.length && <ul className="tag-catalog-results">{discography.data.data.map((item) => <li key={item.id}><button type="button" onClick={() => { setSubmitted(`${item.artist} ${item.title}`); setRelease(null) }}><strong>{item.title}</strong><small>{item.artist} · {item.year || 'год неизвестен'} · Найти релиз и треклист</small></button></li>)}</ul>}</div>}
      {search.isPending && submitted && <p>Ищем в каталогах…</p>}
      {search.data && !search.data.ok && <p role="alert">{search.data.error.message}</p>}
      {search.data?.ok && !results.length && <p>Совпадения не найдены.</p>}
      {!!results.length && <ul className="tag-catalog-results">{results.map((item) => <li key={`${item.source}:${item.id}`}><button type="button" onClick={() => { setRelease(item); setMatchedIndex(0) }}><strong>{item.title}</strong><small>{item.artist} · {item.source} · {item.year ?? 'год неизвестен'} · {item.track_count} треков</small></button></li>)}</ul>}
      {release && <div className="tag-catalog-detail"><h4>{release.title}</h4>{release.source === 'shazam' ? <p>Для этого источника нет треклиста релиза. Выберите другой результат.</p> : <>{details.isPending && <p>Читаем треклист…</p>}{details.data && !details.data.ok && <p role="alert">{details.data.error.message}</p>}{detail && <><label>Сопоставить дорожку <select value={matchedIndex} onChange={(event) => setMatchedIndex(Number(event.target.value))}>{(detail.tracks ?? []).map((candidate, index) => <option key={`${candidate.disc_number}:${candidate.track_number}:${index}`} value={index}>{candidate.disc_number}.{candidate.track_number} {candidate.title} — {candidate.artist}</option>)}</select></label><button type="button" disabled={!detail.tracks?.[matchedIndex]} onClick={() => { const candidate = detail.tracks?.[matchedIndex]; if (!candidate) return; onApply({ title: candidate.title, artist: candidate.artist || track.artist, album: detail.title, album_artist: detail.artist, year: detail.year || track.year, genre: detail.genre || track.genre, track_number: candidate.track_number, disc_number: candidate.disc_number }) }}>Применить к черновику</button></>}</>}</div>}
    </>}
  </section>
}
