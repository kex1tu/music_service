import { useEffect, useRef, useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { Link, useSearchParams } from 'react-router'
import { type DownloadJob, type SoundCloudItem, type SoundCloudType, soundCloudPermalinkKey } from '../../shared/api'
import { Button } from '../../shared/ui/Button'
import { useSessionQuery } from '../auth'
import { useQueueJobsQuery } from '../downloader/hooks/useDownloaderQueries'
import { formatApiError, formatDuration } from '../downloader/utils/formatters'
import { flattenSoundCloudResults, SEARCH_TYPES, useSoundCloudSearch } from './useSoundCloudSearch'

const LABELS: Record<SoundCloudType, string> = { track: 'Треки', album: 'Альбомы', playlist: 'Плейлисты' }
const scrollPositions = new Map<string, number>()

function existingJob(item: SoundCloudItem, jobs: DownloadJob[]): DownloadJob | undefined {
  const key = soundCloudPermalinkKey(item.url)
  return key ? jobs.find((job) => soundCloudPermalinkKey(job.url) === key) : undefined
}

function queueLabel(job: DownloadJob): string {
  switch (job.status) {
    case 'QUEUED': return 'В очереди'
    case 'WAITING_SOURCE': return 'Ожидает источник'
    case 'READY': case 'PARTIAL_READY': return 'Готово'
    case 'ERROR': return 'Ошибка · Повторить в очереди'
    case 'CANCELLED': return 'Отменено · Повторить в очереди'
    default: return 'Загружается'
  }
}

export function SoundCloudPage() {
  const [params, setParams] = useSearchParams()
  const query = params.get('q')?.trim() ?? ''
  const rawType = params.get('type')
  const type: SoundCloudType = SEARCH_TYPES.find((entry) => entry === rawType) ?? 'track'
  const [draft, setDraft] = useState(query)
  const queryClient = useQueryClient()
  const session = useSessionQuery()
  const authenticated = Boolean(session.data?.ok && session.data.data.authenticated)
  const tracks = useSoundCloudSearch(query, 'track', authenticated)
  const albums = useSoundCloudSearch(query, 'album', authenticated)
  const playlists = useSoundCloudSearch(query, 'playlist', authenticated)
  const current = type === 'album' ? albums : type === 'playlist' ? playlists : tracks
  const jobs = useQueueJobsQuery(authenticated, false)
  const jobList = jobs.data?.ok ? jobs.data.data : []
  const results = flattenSoundCloudResults(current.data?.pages, type)
  const scrollKey = `${query}|${type}`
  const scrollRef = useRef(scrollKey)

  useEffect(() => setDraft(query), [query])
  useEffect(() => {
    const container = document.querySelector<HTMLElement>('.main-content')
    if (!container) return
    container.scrollTop = scrollPositions.get(scrollKey) ?? 0
    scrollRef.current = scrollKey
    return () => { scrollPositions.set(scrollRef.current, container.scrollTop) }
  }, [scrollKey, current.data?.pages.length])

  function submitSearch(event: React.FormEvent) {
    event.preventDefault()
    const next = draft.trim()
    if (!next || next.length > 200) return
    if (next !== query) queryClient.removeQueries({ queryKey: ['soundcloud', 'search'] })
    setParams({ q: next, type: 'track' })
  }

  const firstError = current.data?.pages.find((page) => !page.ok)
  const errorMessage = firstError && !firstError.ok
    ? formatApiError(firstError.error, 'Поиск SoundCloud недоступен')
    : ''

  if (session.isPending) return <section className="section-page sc-page" role="status">Проверяем сессию…</section>
  if (!session.data?.ok) return <section className="section-page sc-page"><div className="sc-error" role="alert">Не удалось проверить сессию. <Button onClick={() => void session.refetch()}>Повторить</Button></div></section>
  if (!authenticated) return <section className="section-page sc-page"><h1>SoundCloud</h1><p>Для поиска требуется вход.</p><Link className="legacy-link" to="/account">Перейти ко входу</Link></section>

  return <section className="section-page sc-page" aria-labelledby="page-title">
    <div className="section-heading"><h1 id="page-title">SoundCloud</h1><p>Найдите трек, альбом или плейлист и добавьте его в очередь загрузок.</p></div>
    <form className="sc-search" onSubmit={submitSearch} role="search">
      <label htmlFor="sc-query">Поиск музыки</label>
      <div className="sc-search-row">
        <input id="sc-query" value={draft} onChange={(event) => setDraft(event.target.value)} maxLength={200} placeholder="Исполнитель или название" />
        <Button type="submit" variant="primary" disabled={!draft.trim()}>Найти</Button>
      </div>
    </form>
    {query && <>
      <div className="sc-tabs" role="tablist" aria-label="Тип результатов">
        {SEARCH_TYPES.map((entry) => <button key={entry} type="button" role="tab" aria-selected={type === entry} className={type === entry ? 'is-active' : ''} onClick={() => setParams({ q: query, type: entry })}>{LABELS[entry]}</button>)}
      </div>
      {current.isPending ? <p role="status" className="sc-state">Поиск SoundCloud…</p> : <>
        {errorMessage && <div className="sc-error" role="alert">{errorMessage}<Button onClick={() => void current.refetch()}>Повторить поиск</Button></div>}
        {results.groupError && <p className="sc-error" role="alert">{results.groupError}</p>}
        {results.items.length === 0 && !errorMessage && !results.groupError ? <p className="sc-state">Результаты не найдены.</p> : <ul className="sc-results">
          {results.items.map((item) => {
            const job = existingJob(item, jobList)
            const detailParams = new URLSearchParams({ url: item.url, q: query, type })
            return <li key={item.url} className="sc-result">
              <Link to={`/soundcloud/details?${detailParams}`} className="sc-result-main">
                <span className="sc-art">{item.artwork_url ? <img src={item.artwork_url} alt="" loading="lazy" /> : <span aria-hidden="true">♪</span>}</span>
                <span className="sc-result-copy"><strong>{item.title}</strong><span>{item.artist || item.uploader || 'Неизвестный артист'}</span><small>{type === 'track' ? formatDuration(item.duration) : `${item.track_count} треков`}{item.verified ? ' · Подтверждённый автор' : ''}</small></span>
              </Link>
              {job && <Link className="sc-queue-status" to={`/downloads?job=${encodeURIComponent(job.id)}`}>{queueLabel(job)}</Link>}
            </li>
          })}
        </ul>}
        {current.hasNextPage && <Button className="sc-more" onClick={() => void current.fetchNextPage()} loading={current.isFetchingNextPage}>Показать ещё {LABELS[type].toLowerCase()}</Button>}
      </>}
    </>}
  </section>
}
