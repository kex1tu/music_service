import { useEffect, useMemo, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { libraryApi, type CatalogReleaseSummary, type TrackTags } from '../../shared/api'
import { Modal } from '../../shared/ui/Dialog'

export function CatalogPanel({ tracks, onApply, onClose, applyBlocked }: {
  tracks: TrackTags[]
  onApply: (updates: Record<string, Partial<TrackTags>>) => void
  onClose: () => void
  applyBlocked: boolean
}) {
  const first = tracks[0]
  const [query, setQuery] = useState('')
  const [submitted, setSubmitted] = useState(() => `${first?.album_artist || first?.artist || ''} ${first?.album || ''}`.trim())
  const [source, setSource] = useState<'all' | 'deezer' | 'musicbrainz'>('all')
  const [release, setRelease] = useState<CatalogReleaseSummary | null>(null)
  const [choices, setChoices] = useState<Record<string, number>>({})
  const [artistSubmitted, setArtistSubmitted] = useState('')
  const [artistId, setArtistId] = useState('')
  const search = useQuery({ queryKey: ['library', 'catalog', submitted], queryFn: ({ signal }) => libraryApi.searchCatalog(submitted, signal), enabled: Boolean(submitted), retry: false })
  const artists = useQuery({ queryKey: ['library', 'musicbrainz-artists', artistSubmitted], queryFn: ({ signal }) => libraryApi.searchMusicBrainzArtists(artistSubmitted, signal), enabled: Boolean(artistSubmitted), retry: false })
  const discography = useQuery({ queryKey: ['library', 'musicbrainz-artist-releases', artistId], queryFn: ({ signal }) => libraryApi.musicBrainzArtistReleases(artistId, signal), enabled: Boolean(artistId), retry: false })
  const details = useQuery({ queryKey: ['library', 'catalog-detail', release?.source, release?.id], queryFn: ({ signal }) => libraryApi.catalogRelease(release?.source === 'musicbrainz' ? 'musicbrainz' : 'deezer', release?.id ?? '', signal), enabled: Boolean(release), retry: false })
  const results = useMemo(() => search.data?.ok ? [search.data.data.deezer, search.data.data.musicbrainz].flatMap((source) => source.items ?? []) : [], [search.data])
  const visibleResults = source === 'all' ? results : results.filter((item) => item.source === source)
  useEffect(() => { if (!release && results.length) setRelease(results[0]) }, [release, results])
  const detail = details.data?.ok ? details.data.data : null
  const catalogTracks = detail?.tracks ?? []
  const choiceFor = (track: TrackTags) => {
    if (track.path && Object.hasOwn(choices, track.path)) return choices[track.path]
    return catalogTracks.findIndex((candidate) => candidate.disc_number === (track.disc_number || 1) && candidate.track_number === track.track_number && candidate.title.trim().toLocaleLowerCase() === String(track.title ?? '').trim().toLocaleLowerCase())
  }
  const selectedCount = tracks.filter((track) => choiceFor(track) >= 0).length

  return <Modal open onOpenChange={(open) => { if (!open) onClose() }} title="Сверка релиза с каталогами" description="Поиск релиза в Deezer и MusicBrainz. Предложения попадут в черновик только после подтверждения." size="large"><section className="tag-catalog-modal" aria-label="Сверка релиза с каталогами">
    {!first && <p>В этом релизе нет дорожек.</p>}
    {first && <form onSubmit={(event) => { event.preventDefault(); const next = query.trim() || `${first.album_artist || first.artist || ''} ${first.album || ''}`.trim(); setSubmitted(next); setRelease(null); if (next === submitted) void search.refetch() }}>
      <label>Артист и релиз <input value={query} onChange={(event) => setQuery(event.target.value)} placeholder={`${first.album_artist || first.artist || ''} ${first.album || ''}`.trim()}/></label>
      <button type="submit">Найти релиз</button>
      <button type="button" onClick={() => { const next = query.trim() || first.album_artist || first.artist || ''; setArtistSubmitted(next); setArtistId(''); if (next === artistSubmitted) void artists.refetch() }}>Найти исполнителя</button>
    </form>}
    <div className="tag-catalog-columns"><div className="tag-catalog-list">
    <div className="tag-catalog-sources" aria-label="Источник каталога"><button type="button" aria-pressed={source === 'all'} onClick={() => setSource('all')}>Все ({results.length})</button><button type="button" aria-pressed={source === 'deezer'} onClick={() => setSource('deezer')}>Deezer ({results.filter((item) => item.source === 'deezer').length})</button><button type="button" aria-pressed={source === 'musicbrainz'} onClick={() => setSource('musicbrainz')}>MusicBrainz ({results.filter((item) => item.source === 'musicbrainz').length})</button></div>
    {artists.isPending && artistSubmitted && <p role="status">Ищем исполнителей MusicBrainz…</p>}
    {artists.data && !artists.data.ok && <p role="alert">MusicBrainz: {artists.data.error.message}. <button type="button" onClick={() => void artists.refetch()}>Повторить</button></p>}
    {artists.data?.ok && !!artists.data.data.length && <ul className="tag-catalog-results" aria-label="Исполнители MusicBrainz">{artists.data.data.map((artist) => <li key={artist.id}><button type="button" onClick={() => setArtistId(artist.id)}><strong>{artist.name}</strong><small>{artist.disambiguation ? `${artist.disambiguation} · ` : ''}MBID: {artist.id}</small></button></li>)}</ul>}
    {artistId && <div className="tag-catalog-detail"><h4>Дискография {artists.data?.ok ? artists.data.data.find((artist) => artist.id === artistId)?.name : ''}</h4>{discography.isPending && <p>Читаем дискографию…</p>}{discography.data && !discography.data.ok && <p role="alert">{discography.data.error.message}</p>}{discography.data?.ok && <ul className="tag-catalog-results">{discography.data.data.map((item) => <li key={item.id}><button type="button" onClick={() => { setSubmitted(`${item.artist} ${item.title}`); setRelease(null) }}><strong>{item.title}</strong><small>{item.artist} · {item.year || 'год неизвестен'} · Найти релиз и треклист</small></button></li>)}</ul>}</div>}
    {search.isPending && submitted && <p role="status">Ищем релизы…</p>}
    {search.data && !search.data.ok && <p role="alert">{search.data.error.message}</p>}
    {search.data?.ok && <>
      {search.data.data.deezer.error && <p role="alert">Deezer: {search.data.data.deezer.error}</p>}
      {search.data.data.musicbrainz.error && <p role="alert">MusicBrainz: {search.data.data.musicbrainz.error}</p>}
      {!results.length && <p>Релизы не найдены.</p>}
      {!!results.length && <ul className="tag-catalog-results" aria-label="Найденные релизы">{visibleResults.map((item) => <li key={`${item.source}:${item.id}`}><button type="button" aria-pressed={release?.id === item.id && release.source === item.source} onClick={() => { setRelease(item); setChoices({}) }}><strong>{item.title}</strong><small>{item.artist} · {item.source} · {item.year ?? 'год неизвестен'} · {item.track_count} треков</small></button></li>)}</ul>}
    </>}
    </div><div className="tag-catalog-preview">
    {release && <div className="tag-catalog-detail">
      <h4>{release.artist} — {release.title}</h4>
      {details.isPending && <p role="status">Читаем треклист…</p>}
      {details.data && !details.data.ok && <p role="alert">{details.data.error.message}</p>}
      {detail && <>
        <p>Релиз: {first?.album || '—'} → {detail.title}<br/>Исполнитель: {first?.album_artist || first?.artist || '—'} → {detail.artist}<br/>Год: {first?.year || '—'} → {detail.year || '—'} · Жанр: {first?.genre || '—'} → {detail.genre || '—'}</p>
        <p>Проверьте соответствие каждой дорожки. Несопоставленные останутся без изменений.</p>
        <div className="tag-catalog-comparison">{tracks.map((track) => <label key={track.path}>
          <span>{track.disc_number || 1}.{track.track_number || '—'} {track.title} — {track.artist}</span>
          <select aria-label={`Каталожная дорожка для ${track.title}`} value={choiceFor(track)} onChange={(event) => { if (track.path) setChoices((current) => ({ ...current, [track.path!]: Number(event.target.value) })) }}>
            <option value={-1}>Не применять</option>
            {catalogTracks.map((candidate, index) => <option key={`${candidate.disc_number}:${candidate.track_number}:${index}`} value={index}>{candidate.disc_number}.{candidate.track_number} {candidate.title} — {candidate.artist}</option>)}
          </select>
        </label>)}</div>
        {applyBlocked && <p role="alert">Снимите фильтр дорожек, чтобы применить и сохранить изменения всего релиза.</p>}
        <button type="button" disabled={!selectedCount || applyBlocked} onClick={() => {
          const updates: Record<string, Partial<TrackTags>> = {}
          for (const track of tracks) {
            const candidate = catalogTracks[choiceFor(track)]
            if (!track.path || !candidate) continue
            updates[track.path] = { title: candidate.title, artist: candidate.artist || track.artist, album: detail.title, album_artist: detail.artist, year: detail.year || track.year, genre: detail.genre || track.genre, track_number: candidate.track_number, disc_number: candidate.disc_number }
          }
          onApply(updates)
        }}>Применить к черновикам ({selectedCount})</button>
      </>}
    </div>}
    {!release && <p>Выберите найденный релиз для сравнения дорожек.</p>}
    </div></div>
  </section></Modal>
}
