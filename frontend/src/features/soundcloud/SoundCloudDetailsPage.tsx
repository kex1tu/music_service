import { useEffect, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Link, useNavigate, useSearchParams } from 'react-router'
import { downloadsApi, soundCloudPermalinkKey } from '../../shared/api'
import { Button } from '../../shared/ui/Button'
import { useSessionQuery } from '../auth'
import { useCreateJobMutation, useQueueJobsQuery } from '../downloader/hooks/useDownloaderQueries'
import { formatApiError, formatDuration } from '../downloader/utils/formatters'


function displayTrackTitle(title: string | null | undefined, index: number): string {
  const value = title?.trim() ?? ''
  return value && !/^[.\u00b7\u2026\s_-]+$/u.test(value) ? value : `Дорожка ${index + 1}`
}

function displayTrackDuration(duration: number | null | undefined): string {
  return typeof duration === 'number' && Number.isFinite(duration) && duration > 0
    ? formatDuration(duration)
    : '—'
}

function describePreflightError(raw: string): { title: string; message: string; details: string } {
  const drm = /this video is drm protected|drm protected/i.test(raw)
  const technical = /yt-dlp|exit status|ERROR:\s*\[soundcloud\]/i.test(raw)
  return {
    title: drm ? 'Запись защищена DRM' : technical ? 'Не удалось получить аудиоданные' : '',
    message: drm
      ? 'SoundCloud пометил эту запись как защищённую DRM. Текущий загрузчик не может получить её аудиопоток.'
      : technical
        ? 'SoundCloud не предоставил данные этой записи. Повторите попытку или вернитесь к результатам поиска.'
        : raw,
    details: technical ? raw : '',
  }
}

export function SoundCloudDetailsPage() {
  const [params] = useSearchParams()
  const url = params.get('url') ?? ''
  const key = soundCloudPermalinkKey(url)
  const backParams = new URLSearchParams()
  if (params.get('q')) backParams.set('q', params.get('q') ?? '')
  if (params.get('type')) backParams.set('type', params.get('type') ?? '')
  const navigate = useNavigate()
  const session = useSessionQuery()
  const authenticated = Boolean(session.data?.ok && session.data.data.authenticated)
  const details = useQuery({
    queryKey: ['soundcloud', 'details', url],
    queryFn: ({ signal }) => downloadsApi.preflight({ url, source: 'soundcloud' }, signal),
    enabled: authenticated && Boolean(key),
    retry: false,
  })
  const jobs = useQueueJobsQuery(authenticated, false)
  const existing = jobs.data?.ok ? jobs.data.data.find((job) => soundCloudPermalinkKey(job.url) === key) : undefined
  const create = useCreateJobMutation()
  const [selection, setSelection] = useState<number[]>([])
  const [submitError, setSubmitError] = useState('')
  const data = details.data?.ok ? details.data.data : null
  const tracks = data?.tracks ?? []
  const preflightError = details.data && !details.data.ok
    ? formatApiError(details.data.error, 'Подробности недоступны')
    : 'Подробности недоступны'
  const errorPresentation = describePreflightError(preflightError)

  useEffect(() => {
    const fetchedTracks = details.data?.ok ? details.data.data.tracks ?? [] : []
    setSelection(fetchedTracks.filter((track) => track.default_selected && track.index !== undefined).map((track) => track.index as number))
  }, [details.data])

  async function enqueue() {
    if (!data || create.isPending) return
    setSubmitError('')
    const result = await create.mutateAsync({ payload: {
      url, source: 'soundcloud',
      ...(tracks.length ? { selected_track_indices: selection, preflight_id: data.preflight_id } : {}),
    } })
    if (!result.ok) {
      setSubmitError(formatApiError(result.error, 'Не удалось создать задачу'))
      return
    }
    navigate(`/downloads?job=${encodeURIComponent(result.data.id)}`)
  }

  if (session.isPending) return <section className="section-page sc-page" role="status">Проверяем сессию…</section>
  if (!session.data?.ok) return <section className="section-page sc-page"><div className="sc-error" role="alert">Не удалось проверить сессию. <Button onClick={() => void session.refetch()}>Повторить</Button></div></section>
  if (!authenticated) return <section className="section-page sc-page"><h1>SoundCloud</h1><p>Для просмотра подробностей требуется вход.</p><Link className="legacy-link" to="/account">Перейти ко входу</Link></section>

  return <section className="section-page sc-page" aria-labelledby="page-title">
    <Link className="sc-back" to={`/soundcloud?${backParams}`}>← К результатам поиска</Link>
    {key && existing && <div className="sc-detail-action"><p>Этот результат уже есть в очереди.</p><Link className="legacy-link" to={`/downloads?job=${encodeURIComponent(existing.id)}`}>Открыть задачу · {existing.status}</Link></div>}
    {!key ? <div className="sc-error" role="alert">Недопустимая ссылка SoundCloud.</div> : details.isPending ? <p role="status" className="sc-state">Загрузка подробностей…</p> : !details.data?.ok ? <div className="sc-error" role="alert">
      <div className="sc-error-copy">
        {errorPresentation.title && <strong>{errorPresentation.title}</strong>}
        <p>{errorPresentation.message}</p>
        {errorPresentation.details && <details className="sc-error-details">
          <summary>Технические подробности</summary>
          <pre>{errorPresentation.details}</pre>
        </details>}
      </div>
      <div className="sc-error-actions">
        <Button onClick={() => void details.refetch()}>Повторить</Button>
      </div>
    </div> : <>
      <div className="sc-detail-head">
        {data?.release?.cover_url && <img src={data.release.cover_url} alt="" className="sc-detail-art" />}
        <div><h1 id="page-title">{data?.release?.title || 'SoundCloud'}</h1><p>{data?.release?.artist || url}</p><p className="sc-detail-meta">{data?.release?.total_tracks ?? tracks.length} треков{data?.release?.year ? ` · ${data.release.year}` : ''}</p></div>
      </div>
      {!existing && <>
        {tracks.length > 0 && <div className="sc-track-list"><h2>Дорожки</h2><ul>{tracks.map((track, index) => <li key={track.index ?? index}><label><input type="checkbox" checked={track.index !== undefined && selection.includes(track.index)} disabled={track.index === undefined} onChange={() => { if (track.index === undefined) return; setSelection((current) => current.includes(track.index as number) ? current.filter((index) => index !== track.index) : [...current, track.index as number]) }} /><span>{displayTrackTitle(track.title, index)}<small>{track.artist || ''}</small></span><time>{displayTrackDuration(track.duration)}</time></label></li>)}</ul></div>}
        {submitError && <div className="sc-error" role="alert">{submitError}<Button onClick={async () => { await details.refetch(); setSubmitError('') }}>Обновить предпросмотр и выбор</Button></div>}
        <div className="sc-detail-action"><Button variant="primary" onClick={() => void enqueue()} loading={create.isPending} disabled={tracks.length > 0 && selection.length === 0}>Добавить в очередь</Button></div>
      </>}
    </>}
  </section>
}
