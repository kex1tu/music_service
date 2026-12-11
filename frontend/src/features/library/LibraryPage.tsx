import { useEffect, useMemo, useRef, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { useBlocker, useNavigate, useSearchParams } from 'react-router'
import { ArrowLeft, ChevronRight, Folder, Search } from 'lucide-react'
import { libraryApi, type LibraryItem } from '../../shared/api'
import { TagEditor } from './TagEditor'
import { MultiReleaseEditor } from './MultiReleaseEditor'

type SortKey = 'name' | 'date' | 'size'

function itemName(item: LibraryItem): string {
  return item.title?.trim() || item.name
}

function sortItems(items: LibraryItem[], sort: SortKey): LibraryItem[] {
  return [...items].sort((a, b) => {
    if (a.type !== b.type) return a.type === 'directory' ? -1 : 1
    if (sort === 'size') return (b.size ?? 0) - (a.size ?? 0) || a.path.localeCompare(b.path, 'ru')
    if (sort === 'date') return (b.mod_time ?? '').localeCompare(a.mod_time ?? '') || a.path.localeCompare(b.path, 'ru')
    return itemName(a).localeCompare(itemName(b), 'ru', { sensitivity: 'base' }) || a.path.localeCompare(b.path, 'ru')
  })
}

function libraryUrl(path: string): string {
  const params = new URLSearchParams()
  if (path) params.set('path', path)
  return `/library${params.size ? `?${params}` : ''}`
}

export function LibraryPage() {
  const [params] = useSearchParams()
  const navigate = useNavigate()
  const path = params.get('path') ?? ''
  const releasePaths = useMemo(() => [...new Set(params.getAll('release').filter(Boolean))], [params])
  const [pickedReleases, setPickedReleases] = useState<string[]>([])
  const [folderSearch, setFolderSearch] = useState('')
  const [submittedSearch, setSubmittedSearch] = useState<string | null>(null)
  const [folderOffset, setFolderOffset] = useState(0)
  const [trackSearch, setTrackSearch] = useState('')
  const [sort, setSort] = useState<SortKey>('name')
  const [dirty, setDirty] = useState(false)
  const [message, setMessage] = useState('')
  const dirtyRef = useRef(dirty)
  dirtyRef.current = dirty
  const blocker = useBlocker(({ currentLocation, nextLocation }) => dirtyRef.current && `${currentLocation.pathname}${currentLocation.search}` !== `${nextLocation.pathname}${nextLocation.search}`)
  useEffect(() => {
    if (blocker.state !== 'blocked') return
    if (window.confirm('Есть несохранённые изменения. Покинуть страницу?')) {
      setDirty(false)
      blocker.proceed()
    } else blocker.reset()
  }, [blocker])
  useEffect(() => {
    const guard = (event: BeforeUnloadEvent) => {
      if (!dirtyRef.current) return
      event.preventDefault()
      event.returnValue = ''
    }
    window.addEventListener('beforeunload', guard)
    return () => window.removeEventListener('beforeunload', guard)
  }, [])
  useEffect(() => { setTrackSearch(''); setMessage('') }, [path])

  const listing = useQuery({
    queryKey: ['library', 'listing', path],
    queryFn: ({ signal }) => libraryApi.list(path, signal),
    enabled: releasePaths.length === 0,
    retry: false,
  })
  const directories = useQuery({
    queryKey: ['library', 'directories', submittedSearch, folderOffset],
    queryFn: ({ signal }) => libraryApi.directories(submittedSearch ?? '', 50, folderOffset, signal),
    enabled: submittedSearch !== null && releasePaths.length === 0,
    retry: false,
  })
  const content = listing.data?.ok ? listing.data.data : null
  const items = content?.items ?? []
  const folders = useMemo(() => sortItems((content?.items ?? []).filter((item) => item.type === 'directory'), sort), [content?.items, sort])
  const tracks = useMemo(() => sortItems((content?.items ?? []).filter((item) => item.type === 'file'), sort), [content?.items, sort])
  const visibleTracks = useMemo(() => tracks.filter((item) => `${item.name} ${item.title ?? ''} ${item.artist ?? ''}`.toLocaleLowerCase().includes(trackSearch.toLocaleLowerCase())), [tracks, trackSearch])
  const visiblePaths = useMemo(() => new Set(visibleTracks.map((track) => track.path)), [visibleTracks])
  const directoryPage = directories.data?.ok ? directories.data.data : null

  const folderChoices = [...new Set([...pickedReleases, ...(path ? [path] : []), ...folders.map((folder) => folder.path), ...(directoryPage?.items.map((folder) => folder.path) ?? [])])]

  function openReleases() {
    const next = new URLSearchParams()
    if (path) next.set('path', path)
    for (const release of pickedReleases) next.append('release', release)
    navigate(`/library?${next}`)
  }

  function open(pathToOpen: string) {
    if (pathToOpen === path) return
    navigate(libraryUrl(pathToOpen))
  }

  if (releasePaths.length) return <section className="library-page" aria-labelledby="library-title">
    <header className="library-heading">
      <div><p className="library-kicker">Файловая медиатека</p><h1 id="library-title">Многорелизный редактор</h1></div>
      <button type="button" className="library-icon-button" aria-label="Вернуться к папкам" onClick={() => navigate(libraryUrl(path))}><ArrowLeft size={18}/></button>
    </header>
    {releasePaths.length > 20 ? <p role="alert">Откройте не более 20 папок за один раз.</p> : <MultiReleaseEditor key={JSON.stringify(releasePaths)} paths={releasePaths} onDirtyChange={setDirty} onMessage={setMessage}/>}
    {message && <p role="status" className="library-message">{message}</p>}
  </section>

  return <section className="library-page" aria-labelledby="library-title">
    <header className="library-heading">
      <div><p className="library-kicker">Файловая медиатека</p><h1 id="library-title">Медиатека</h1></div>
      <button className="library-icon-button" type="button" onClick={() => open(content?.parent_path ?? '')} disabled={!path} aria-label="Вверх"><ArrowLeft size={18}/></button>
    </header>
    <nav className="library-crumbs" aria-label="Путь в медиатеке">
      {(content?.breadcrumbs?.length ? content.breadcrumbs : [{ name: 'Корень', path: '' }]).map((crumb, index) => <span key={`${crumb.path}:${index}`}><button type="button" onClick={() => open(crumb.path)}>{crumb.name}</button>{index < (content?.breadcrumbs?.length ?? 1) - 1 && <ChevronRight size={14} aria-hidden="true" />}</span>)}
    </nav>

    <form className="library-search" onSubmit={(event) => { event.preventDefault(); setFolderOffset(0); setSubmittedSearch(folderSearch.trim()) }}>
      <label htmlFor="library-directory-search">Папки по исполнителю или альбому</label>
      <div><input id="library-directory-search" value={folderSearch} onChange={(event) => setFolderSearch(event.target.value)} placeholder="Поиск по всей медиатеке" maxLength={256}/><button type="submit"><Search size={16}/> Найти папки</button></div>
    </form>
    {submittedSearch !== null && <div className="library-directory-results" aria-live="polite">
      <div className="library-subhead"><strong>Найденные папки</strong><button type="button" onClick={() => setSubmittedSearch(null)}>Скрыть</button></div>
      {directories.isPending && <p>Ищем папки…</p>}
      {directories.data && !directories.data.ok && <p role="alert">Не удалось найти папки: {directories.data.error.message}</p>}
      {directoryPage && <><p>{directoryPage.total ? `Найдено: ${directoryPage.total}` : 'Папки не найдены'}</p><ul>{directoryPage.items.map((folder) => <li key={folder.path}><button type="button" onClick={() => { open(folder.path); setSubmittedSearch(null) }}><Folder size={17}/><span>{folder.path}</span></button></li>)}</ul><div className="library-pages"><button type="button" disabled={!folderOffset} onClick={() => setFolderOffset(Math.max(0, folderOffset - 50))}>Назад</button><button type="button" disabled={folderOffset + 50 >= directoryPage.total} onClick={() => setFolderOffset(folderOffset + 50)}>Далее</button></div></>}
    </div>}

    {folderChoices.length > 0 && <details className="library-directory-results">
      <summary>Выбор релизов для совместного редактирования · {pickedReleases.length}</summary>
      <fieldset><legend>Физические папки релизов</legend>
        {folderChoices.map((folder) => <label key={folder} className="tag-checkbox"><input type="checkbox" checked={pickedReleases.includes(folder)} disabled={!pickedReleases.includes(folder) && pickedReleases.length >= 20} onChange={(event) => setPickedReleases((current) => event.target.checked ? [...current, folder] : current.filter((value) => value !== folder))}/><span>{folder}</span></label>)}
      </fieldset>
      <button type="button" disabled={pickedReleases.length < 2} onClick={openReleases}>Открыть редактор нескольких релизов</button>
    </details>}

    <div className="library-toolbar"><label>Сортировка <select value={sort} onChange={(event) => setSort(event.target.value as SortKey)}><option value="name">Имя</option><option value="date">Дата</option><option value="size">Размер</option></select></label><span>{content ? `${content.total_directories} папок · ${content.total_files} треков` : ''}</span></div>
    {listing.isPending && <p className="library-state">Загружаем папку…</p>}
    {listing.data && !listing.data.ok && <p className="library-state" role="alert">Не удалось открыть папку: {listing.data.error.message}</p>}
    {content && <>
      {!items.length && <p className="library-state">В этой папке пока нет файлов.</p>}
      {folders.length > 0 && <ul className="library-folders" aria-label="Вложенные папки">{folders.map((folder) => <li key={folder.path}><button type="button" onClick={() => open(folder.path)}><Folder size={18}/><span>{folder.name}</span><small>{folder.track_count ?? 0} треков</small><ChevronRight size={17}/></button></li>)}</ul>}
      {tracks.length > 0 && <div className="library-tracks"><div className="library-subhead"><strong>Треки в папке · {visibleTracks.length}</strong><label>Поиск в этой папке <input value={trackSearch} onChange={(event) => setTrackSearch(event.target.value)} placeholder="Название или артист"/></label></div>{!visibleTracks.length && <p className="library-state">В открытой папке нет совпадений.</p>}</div>}
      {tracks.length > 0 && <TagEditor key={path} path={path} trackItems={tracks} visiblePaths={visiblePaths} onDirtyChange={setDirty} onMessage={setMessage} />}
      {message && <p role="status" className="library-message">{message}</p>}
    </>}
  </section>
}
