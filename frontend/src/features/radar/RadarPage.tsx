import { useEffect, useRef, useState, type FormEvent, type ReactNode } from 'react'
import { useInfiniteQuery, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link, useLocation, useParams } from 'react-router'
import { Download, EyeOff, LayoutGrid, List } from 'lucide-react'
import { radarApi, type RadarArtist, type RadarFilters, type RadarLinks, type RadarRelease } from '../../shared/api'
import { Button } from '../../shared/ui/Button'
import { Input } from '../../shared/ui/Input'
import { Modal } from '../../shared/ui/Dialog'
import { useSessionQuery } from '../auth'
import { feedVersionChanged, mergePages, nextPage, unwrap, validReleaseId } from './model'
import { RadarDownloadConflict, useRadarProgress, useRadarWrites } from './hooks'
import './radar.css'

type Writes = ReturnType<typeof useRadarWrites>
const errorText = (error: unknown) => error instanceof Error ? error.message : 'Не удалось выполнить операцию'
const statuses: Record<RadarRelease['status'], string> = {
  new: 'Новинка', missing: 'Нет в медиатеке', in_library: 'В медиатеке',
  version_exists: 'Есть другая версия', downloaded: 'В очереди / скачан', ignored: 'Скрыт',
}
function useSignedIn() {
  const session = useSessionQuery()
  return { signedIn: Boolean(session.data?.ok && session.data.data.authenticated), isAdmin: Boolean(session.data?.ok && session.data.data.role === 'admin'), pending: session.isPending }
}
export function RadarMonitor() {
  const { pathname } = useLocation()
  const [visited, setVisited] = useState(false)
  const isRadar = pathname === '/radar' || pathname.startsWith('/radar/')
  // The observer survives route changes; no polling when logged out.
  useEffect(() => { if (isRadar) setVisited(true) }, [isRadar])
  const { signedIn } = useSignedIn()
  const client = useQueryClient()
  useRadarProgress(signedIn && (visited || isRadar), true)
  // Discover scans started elsewhere on re-entry. Detail navigation does not
  // create a second polling observer.
  useEffect(() => {
    if (signedIn && isRadar && visited) void client.invalidateQueries({ queryKey: ['radar', 'progress'] })
  }, [client, isRadar, signedIn, visited])
  return null
}
function RequireSession({ children, title }: { children: ReactNode; title: string }) {
  const { signedIn, pending } = useSignedIn()
  if (signedIn) return <>{children}</>
  return <section className="section-page radar-page"><h1>{title}</h1>
    {pending ? <p role="status">Проверка сессии…</p> : <p>Для работы с радаром требуется вход. <Link to="/account">Перейти ко входу</Link></p>}
  </section>
}
function QueryNotice({ pending, error, retry }: { pending: boolean; error: unknown; retry: () => void }) {
  if (pending) return <p role="status">Загрузка…</p>
  if (error) return <div role="alert" className="radar-notice">{errorText(error)} <Button onClick={retry}>Повторить</Button></div>
  return null
}
function useActionFeedback() {
  const [notice, setNotice] = useState<{ error: boolean; text: string } | null>(null)
  const [pending, setPending] = useState(false)
  const run = async (operation: () => Promise<void>, success: string) => {
    setNotice(null)
    setPending(true)
    try { await operation(); setNotice({ error: false, text: success }) }
    catch (error) { setNotice({ error: true, text: errorText(error) }) }
    finally { setPending(false) }
  }
  return { run, pending, message: pending ? <p role="status">Выполняется операция…</p> : notice && <p className="radar-notice" role={notice.error ? 'alert' : 'status'}>{notice.text}</p> }
}
function Cover({ release }: { release: RadarRelease }) {
  const [failedUrl, setFailedUrl] = useState('')
  return release.cover_url && failedUrl !== release.cover_url
    ? <img className="radar-cover" src={release.cover_url} alt="" loading="lazy" onError={() => setFailedUrl(release.cover_url)} />
    : <span className="radar-cover radar-cover-empty" aria-hidden="true">♫</span>
}
function ReleaseActions({ release, writes, isAdmin, allowRestore = false, compact = false }: { release: RadarRelease; writes: Writes; isAdmin: boolean; allowRestore?: boolean; compact?: boolean }) {
  const feedback = useActionFeedback()
  const [retry, setRetry] = useState<{ jobID: string; url: string } | null>(null)
  const retryTrigger = useRef<HTMLButtonElement>(null)
  const [conflict, setConflict] = useState(false)
  const available = ['new', 'missing', 'version_exists'].includes(release.status)
  if (!isAdmin) return null
  const prepareRetry = () => feedback.run(async () => {
    const current = await unwrap(radarApi.detail(release.id))
    if (current.source_url !== release.source_url || !current.download_receipt_job_id) {
      throw new Error('Источник или квитанция изменились. Обновите релиз.')
    }
    setRetry({ jobID: current.download_receipt_job_id, url: current.source_url })
  }, 'Проверьте подтверждение повторной загрузки')
  const download = () => feedback.run(async () => {
    setConflict(false)
    try { await writes.download(release) }
    catch (error) {
      if (error instanceof RadarDownloadConflict) setConflict(true)
      throw error
    }
  }, 'Загрузка подтверждена сервером')
  return <div className={compact ? 'radar-actions radar-card-actions' : 'radar-actions'}>
    {available && <>
      <Button size={compact ? 'compact' : 'default'} variant="primary" aria-label={compact ? (conflict ? 'Скачать повторно' : 'Скачать') : undefined} title={compact ? (conflict ? 'Скачать повторно' : 'Скачать') : undefined} disabled={writes.busy || feedback.pending || !release.source_url}
        onClick={(event) => { if (conflict) { retryTrigger.current = event.currentTarget; void prepareRetry() } else void download() }}>
        {compact ? <Download size={18} aria-hidden="true" /> : conflict ? 'Скачать повторно' : 'Скачать'}
      </Button>
      {release.status === 'new' && <Button size={compact ? 'compact' : 'default'} aria-label={compact ? 'Скрыть' : undefined} title={compact ? 'Скрыть' : undefined} disabled={writes.busy} onClick={() => void feedback.run(() => writes.setStatus(release, 'ignored'), 'Релиз скрыт')}>{compact ? <EyeOff size={18} aria-hidden="true" /> : 'Скрыть'}</Button>}
    </>}
    {allowRestore && ['ignored', 'downloaded'].includes(release.status) && <Button disabled={writes.busy}
      onClick={() => void feedback.run(() => writes.setStatus(release, 'new'), 'Релиз восстановлен')}>Восстановить</Button>}
    {allowRestore && release.status === 'downloaded' && <Button disabled={writes.busy || feedback.pending || !release.source_url}
      onClick={(event) => { retryTrigger.current = event.currentTarget; void prepareRetry() }}>Скачать повторно</Button>}
    <Modal open={retry !== null} onOpenChange={(open) => { if (!open) setRetry(null) }}
      title="Подтвердить повторную загрузку" description={release.title}
      preventClose={writes.busy || feedback.pending}
      onCloseAutoFocus={(event) => { const trigger = retryTrigger.current; if (trigger?.isConnected && !trigger.disabled) { event.preventDefault(); trigger.focus() } }}>
      <p>Повторить загрузку этого релиза? Если предыдущая задача ещё активна, сначала завершите или отмените её.</p>
      <Button disabled={writes.busy || feedback.pending || retry?.url !== release.source_url} onClick={() => {
        if (!retry || retry.url !== release.source_url) return
        const jobID = retry.jobID
        void feedback.run(async () => {
          await writes.download(release, jobID)
          setRetry(null)
          setConflict(false)
        }, 'Повторная загрузка подтверждена сервером')
      }}>Подтвердить</Button>
      <Button disabled={writes.busy || feedback.pending} onClick={() => setRetry(null)}>Отмена</Button>
      {retry && feedback.message}
    </Modal>
    {!retry && feedback.message}
  </div>
}
function ReleaseCard({ release, writes, isAdmin, list = false }: { release: RadarRelease; writes: Writes; isAdmin: boolean; list?: boolean }) {
  return <article className={'radar-card' + (list ? ' radar-card-list' : '')} data-testid="radar-release">
    <Link className="radar-card-link" to={'/radar/releases/' + release.id}>
      <Cover release={release} />
      <div className="radar-card-copy"><h3>{release.title}</h3><p>{release.artist_name}</p>
        <p>{release.release_date || release.year || 'Дата неизвестна'} · {release.release_type}</p>
        <span className="radar-status">{statuses[release.status]}</span></div>
    </Link>
    <ReleaseActions release={release} writes={writes} isAdmin={isAdmin} compact={!list} />
  </article>
}
function Feed({ writes, isAdmin }: { writes: Writes; isAdmin: boolean }) {
  const [filters, setFilters] = useState<RadarFilters>({ search: '', type: 'all', limit: 24 })
  const [list, setList] = useState(false)
  const client = useQueryClient()
  const key = ['radar', 'data', 'feed', filters] as const
  const changeFilters = (next: RadarFilters) => {
    if (next.search === filters.search && next.type === filters.type && next.limit === filters.limit) return
    client.removeQueries({ queryKey: ['radar', 'data', 'feed', next], exact: true })
    setFilters(next)
  }
  const query = useInfiniteQuery({
    queryKey: key,
    initialPageParam: 1,
    queryFn: ({ pageParam, signal }) => unwrap(radarApi.feed(filters, pageParam, signal)),
    getNextPageParam: nextPage,
    retry: false,
  })
  const changed = feedVersionChanged(query.data?.pages ?? [])
  useEffect(() => {
    if (changed) void client.resetQueries({ queryKey: ['radar', 'data', 'feed', filters], exact: true })
  }, [changed, client, filters])
  const releases = changed ? [] : mergePages(query.data?.pages ?? [])
  return <>
    <div className="radar-tools">
      <Input id="radar-search" label="Поиск релизов" value={filters.search} onChange={(e) => changeFilters({ ...filters, search: e.target.value })} />
      <label className="radar-field">Тип релиза<select className="ui-select" value={filters.type} onChange={(e) => changeFilters({ ...filters, type: e.target.value })}>
        <option value="all">Все</option><option value="album">Альбомы</option><option value="single">Синглы</option><option value="ep">EP</option><option value="compilation">Сборники</option>
      </select></label>
      <label className="radar-field">На странице<select className="ui-select" value={filters.limit} onChange={(e) => changeFilters({ ...filters, limit: Number(e.target.value) })}>
        {[12,24,48].map((limit) => <option key={limit}>{limit}</option>)}
      </select></label>
      <div className="radar-actions radar-view-toggle"><Button size="compact" aria-label="Сетка" title="Сетка" aria-pressed={!list} onClick={() => setList(false)}><LayoutGrid size={18} aria-hidden="true" /></Button><Button size="compact" aria-label="Список" title="Список" aria-pressed={list} onClick={() => setList(true)}><List size={18} aria-hidden="true" /></Button></div>
    </div>
    <QueryNotice pending={query.isPending} error={query.error} retry={() => void query.refetch()} />
    {changed && <p role="status">Лента изменилась, загружаем первую страницу…</p>}
    {!changed && query.isSuccess && releases.length === 0 && <p>Релизы не найдены.</p>}
    {query.data && <p>Показано {releases.length} из {query.data.pages.at(-1)?.total ?? 0}</p>}
    <div className={list ? 'radar-list' : 'radar-grid'}>
      {releases.map((release) => <ReleaseCard key={release.id} release={release} writes={writes} isAdmin={isAdmin} list={list} />)}
    </div>
    {!changed && query.hasNextPage && <Button loading={query.isFetchingNextPage} disabled={query.isFetching} onClick={() => void query.fetchNextPage()}>Показать ещё</Button>}
  </>
}
function ArtistLinksForm({ artist, writes, isAdmin }: { artist: RadarArtist; writes: Writes; isAdmin: boolean }) {
  const [links, setLinks] = useState<RadarLinks>({
    alias: artist.custom_search_alias ?? '', deezer_id: artist.custom_deezer_id ?? '',
    musicbrainz_id: artist.musicbrainz_id ?? '', yandex_id: artist.yandex_id ?? '',
  })
  const feedback = useActionFeedback()
  const submit = (event: FormEvent) => {
    event.preventDefault()
    void feedback.run(() => writes.saveLinks(artist, {
      alias: links.alias?.trim(), deezer_id: links.deezer_id?.trim(),
      musicbrainz_id: links.musicbrainz_id?.trim(), yandex_id: links.yandex_id?.trim(),
    }), 'Ссылки сохранены')
  }
  if (!isAdmin) return null
  return <form className="radar-links-form" onSubmit={submit}>
    <h3>Пользовательские ссылки</h3>
    {artist.inherited_deezer_id && <p>Deezer ID медиатеки: {artist.inherited_deezer_id}. Пустое пользовательское поле использует этот ID.</p>}
    {(['alias', 'deezer_id', 'musicbrainz_id', 'yandex_id'] as const).map((field) =>
      <Input key={field} id={'radar-' + field} label={{alias: 'Псевдоним', deezer_id: 'Deezer ID', musicbrainz_id: 'MusicBrainz ID', yandex_id: 'Yandex ID'}[field]}
        value={links[field] ?? ''} disabled={writes.busy} onChange={(e) => setLinks({ ...links, [field]: e.target.value })} />)}
    <Button variant="primary" type="submit" loading={feedback.pending} disabled={writes.busy}>Сохранить ссылки</Button>{feedback.message}
  </form>
}
function Discography({ artist, writes, isAdmin, onClose, onCloseAutoFocus }: { artist: RadarArtist; writes: Writes; isAdmin: boolean; onClose: () => void; onCloseAutoFocus: (event: Event) => void }) {
  const query = useQuery({
    queryKey: ['radar', 'data', 'discography', artist.name, artist.artist_id ?? 0],
    queryFn: ({ signal }) => unwrap(radarApi.discography(artist, signal)),
    retry: false,
  })
  const feedback = useActionFeedback()
  const progress = useRadarProgress(true)
  const [statusFilter, setStatusFilter] = useState('all')
  const releases = (query.data?.releases ?? []).filter((release) => statusFilter === 'all' || release.status === statusFilter)
  return <Modal open onOpenChange={(open) => { if (!open) onClose() }} title={'Дискография: ' + artist.name} size="large" onCloseAutoFocus={onCloseAutoFocus}>
    <div className="radar-modal">
      <QueryNotice pending={query.isPending} error={query.error} retry={() => void query.refetch()} />
      {isAdmin && <Button loading={feedback.pending} disabled={writes.busy || progress.isPending || progress.isError || progress.data?.is_running} onClick={() => void feedback.run(() => writes.scan(artist), 'Сканирование артиста завершено')}>Сканировать артиста</Button>}
      {feedback.message}
      {query.data && <>
        {isAdmin && <ArtistLinksForm artist={query.data.tracked ?? artist} writes={writes} isAdmin={isAdmin} />}
        <label className="radar-field">Статус релиза<select className="ui-select" value={statusFilter} onChange={(e) => setStatusFilter(e.target.value)}>
          <option value="all">Все статусы</option>
          {Object.entries(statuses).map(([value, label]) => <option key={value} value={value}>{label}</option>)}
        </select></label>
        {releases.length === 0 && <p>В дискографии нет релизов по выбранному фильтру.</p>}
        <div className="radar-list">{releases.map((release) => <div key={release.id} className="radar-discography-row">
          <ReleaseCard release={release} writes={writes} isAdmin={isAdmin} list />
          {['ignored', 'downloaded'].includes(release.status) && <ReleaseActions release={release} writes={writes} isAdmin={isAdmin} allowRestore />}
        </div>)}</div>
      </>}
    </div>
  </Modal>
}
function Artists({ writes, isAdmin }: { writes: Writes; isAdmin: boolean }) {
  const [search, setSearch] = useState('')
  const [selected, setSelected] = useState<RadarArtist | null>(null)
  const discographyTrigger = useRef<HTMLButtonElement>(null)
  const query = useQuery({
    queryKey: ['radar', 'data', 'artists', search],
    queryFn: ({ signal }) => unwrap(radarApi.artists(search, signal)),
    retry: false,
  })
  const feedback = useActionFeedback()
  const progress = useRadarProgress(true)
  return <>
    <Input id="radar-artist-search" label="Поиск артистов" value={search} onChange={(e) => setSearch(e.target.value)} />
    <QueryNotice pending={query.isPending} error={query.error} retry={() => void query.refetch()} />
    {feedback.message}
    {query.isSuccess && !query.data.items?.length && <p>Артисты не найдены.</p>}
    <div className="radar-list">{(query.data?.items ?? []).map((artist) => <article key={artist.id} className="radar-artist">
      <div><h3>{artist.name}</h3><p>Альбомов: {artist.album_count} · Треков: {artist.track_count} · Пропущено: {artist.gap_count}</p>
      {artist.custom_search_alias && <p>Псевдоним: {artist.custom_search_alias}</p>}
      <p>{[artist.deezer_id && 'Deezer: ' + artist.deezer_id, artist.musicbrainz_id && 'MusicBrainz: ' + artist.musicbrainz_id, artist.yandex_id && 'Yandex: ' + artist.yandex_id].filter(Boolean).join(' · ')}</p></div>
      <div className="radar-actions"><Button onClick={(event) => { discographyTrigger.current = event.currentTarget; setSelected(artist) }}>Дискография</Button>
      {isAdmin && <Button loading={feedback.pending} disabled={writes.busy || progress.isPending || progress.isError || progress.data?.is_running} onClick={() => void feedback.run(() => writes.scan(artist), 'Сканирование артиста завершено')}>Сканировать</Button>}</div>
    </article>)}</div>
    {selected && <Discography key={selected.id} artist={selected} writes={writes} isAdmin={isAdmin} onClose={() => setSelected(null)} onCloseAutoFocus={(event) => { const trigger = discographyTrigger.current; if (trigger?.isConnected && !trigger.disabled) { event.preventDefault(); trigger.focus() } }} />}
  </>
}
function RadarContent() {
  const { isAdmin } = useSignedIn()
  const [tab, setTab] = useState<'feed' | 'artists'>('feed')
  const writes = useRadarWrites()
  const progress = useRadarProgress(true)
  const unread = useQuery({ queryKey: ['radar', 'data', 'unread'], queryFn: ({ signal }) => unwrap(radarApi.unread(signal)), retry: false })
  const feedback = useActionFeedback()
  return <section className="section-page radar-page">
    <div className="section-heading"><p>Новые релизы артистов медиатеки</p></div>
    <div className="radar-toolbar">
      <p>Непрочитанные: <strong>{unread.data?.unread ?? '—'}</strong></p>
      {isAdmin && <Button variant="primary" disabled={writes.busy || progress.isPending || progress.isError || progress.data?.is_running}
        onClick={() => void feedback.run(() => writes.scan(), 'Сканирование запущено')}>Сканировать всех</Button>}
      {isAdmin && progress.data?.is_running && <Button disabled={writes.busy} onClick={() => void feedback.run(writes.cancel, 'Запрошена отмена сканирования')}>Отменить сканирование</Button>}
      </div>
    <QueryNotice pending={false} error={unread.error} retry={() => void unread.refetch()} />
    <QueryNotice pending={progress.isPending} error={progress.error} retry={() => void progress.refetch()} />
    {progress.data && (progress.data.is_running || progress.data.total_artists > 0 || progress.data.last_error) && <div className="radar-progress" role="status">
      <p>{progress.data.is_running ? 'Сканирование: ' + progress.data.current_artist : 'Сканирование не выполняется'} · {progress.data.current_index}/{progress.data.total_artists} · Найдено: {progress.data.new_releases_found}</p>
      {progress.data.is_running && <progress aria-label="Прогресс сканирования" max={Math.max(1, progress.data.total_artists)} value={progress.data.total_artists > 0 ? Math.min(progress.data.current_index, progress.data.total_artists) : undefined} />}
      {progress.data.last_error && <p>Ошибка сканирования: {progress.data.last_error}</p>}
    </div>}
    {feedback.message}
    <div className="radar-actions"><Button aria-pressed={tab === 'feed'} onClick={() => setTab('feed')}>Новые релизы</Button><Button aria-pressed={tab === 'artists'} onClick={() => setTab('artists')}>Артисты</Button></div>
    {tab === 'feed' ? <Feed writes={writes} isAdmin={isAdmin} /> : <Artists writes={writes} isAdmin={isAdmin} />}
  </section>
}
export function RadarPage() {
  return <RequireSession title="Радар"><RadarContent /></RequireSession>
}
function ReleaseContent() {
  const { isAdmin } = useSignedIn()
  const id = validReleaseId(useParams().id)
  const writes = useRadarWrites()
  const query = useQuery({
    queryKey: ['radar', 'data', 'detail', id],
    enabled: id !== null,
    queryFn: ({ signal }) => unwrap(radarApi.detail(id!, signal)),
    retry: false,
  })
  const release = query.data
  return <section className="section-page radar-page">
    <Link to="/radar">← Назад к радару</Link><h1>{release?.title ?? 'Подробности релиза'}</h1>
    {id === null ? <p role="alert">Некорректный ID релиза</p> : <QueryNotice pending={query.isPending} error={query.error} retry={() => void query.refetch()} />}
    {release && <>
      <div className="radar-detail"><Cover release={release}/><div><h2>{release.artist_name}</h2><p>{release.release_date || release.year || 'Дата неизвестна'}</p><p>{statuses[release.status]} · {release.track_count} треков по данным каталога</p></div></div>
      <ReleaseActions release={release} writes={writes} isAdmin={isAdmin} allowRestore />
      <h2>Треклист</h2>
      {release.tracklist_status === 'available' && release.tracks?.length > 0
        ? <ol className="radar-tracklist">{release.tracks.map((track) => <li key={track.disc_number + ':' + track.track_number}>
          <span>{track.disc_number}.{track.track_number}</span><div><strong>{track.title}</strong>{track.artist && <p>{track.artist}</p>}</div>
          <span>{track.duration > 0 ? Math.floor(track.duration / 60) + ':' + String(track.duration % 60).padStart(2, '0') : '—'}</span>
        </li>)}</ol> : <div className="radar-tracklist-empty">
          <p>Сервер пока не располагает подтверждённым треклистом. Для показа дорожек он должен получить полный список из каталога, проверить соответствие релиза и сохранить подтверждённые позиции.</p>
          {release.deezer_id
            ? <><p>Связь с Deezer найдена, но подтвердить полный треклист не удалось. Проверьте доступность каталога или повторите запрос.</p>
              <Button size="compact" loading={query.isFetching} disabled={query.isFetching} onClick={() => void query.refetch()}>Повторить получение</Button></>
            : <p>У релиза нет подтверждённого Deezer ID. Запустите повторное сканирование артиста или проверьте привязку каталога.</p>}
        </div>}
    </>}
  </section>
}
export function RadarReleasePage() {
  return <RequireSession title="Подробности релиза"><ReleaseContent /></RequireSession>
}
