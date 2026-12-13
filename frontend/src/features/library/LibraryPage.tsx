import { useEffect, useMemo, useRef, useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useBlocker, useNavigate, useSearchParams } from 'react-router'
import { ChevronRight, Folder, Search, Trash2, X } from 'lucide-react'
import { libraryApi, type LibraryItem } from '../../shared/api'
import { TagEditor } from './TagEditor'
import { useSessionQuery } from '../auth'
import { MultiReleaseEditor } from './MultiReleaseEditor'
import { useConfirm } from '../../shared/ui/ConfirmProvider'

type SortKey = 'name' | 'date' | 'size'
const PAGE_SIZE = 50
const MAX_PAGE = 20_001

function itemName(item: LibraryItem): string {
  return item.title?.trim() || item.name
}

function trackCountLabel(count: number): string {
  const form = new Intl.PluralRules('ru').select(count)
  return `${count} ${form === 'one' ? 'трек' : form === 'few' ? 'трека' : 'треков'}`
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

function searchUrl(query: string, page = 1, sort: SortKey = 'name'): string {
  if (!query) return libraryUrl('')
  const params = new URLSearchParams({ q: query })
  if (page > 1) params.set('page', String(page))
  if (sort !== 'name') params.set('sort', sort)
  return `/library?${params}`
}

export function LibraryPage() {
  const sessionQuery = useSessionQuery()
  const isAdmin = Boolean(sessionQuery.data?.ok && sessionQuery.data.data.role === 'admin')
  const [params] = useSearchParams()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const confirm = useConfirm()
  const path = params.get('path') ?? ''
  const releasePaths = useMemo(() => [...new Set(params.getAll('release').filter(Boolean))], [params])
  const submittedSearch = !path && !releasePaths.length ? (params.get('q') ?? '').trim() : ''
  const searchActive = Boolean(submittedSearch)
  const requestedPage = Number(params.get('page') ?? '1')
  const folderPage = Number.isSafeInteger(requestedPage) && requestedPage >= 1 && requestedPage <= MAX_PAGE ? requestedPage : 1
  const folderOffset = (folderPage - 1) * PAGE_SIZE
  const requestedSort = params.get('sort')
  const searchSort: SortKey = requestedSort === 'date' || requestedSort === 'size' ? requestedSort : 'name'
  const [folderSearch, setFolderSearch] = useState(submittedSearch)
  useEffect(() => { setFolderSearch(submittedSearch) }, [submittedSearch])
  const [sort, setSort] = useState<SortKey>('name')
  const [dirty, setDirty] = useState(false)
  const [message, setMessage] = useState('')
  const [deletingDirectory, setDeletingDirectory] = useState(false)
  const dirtyRef = useRef(dirty)
  dirtyRef.current = dirty
  const blocker = useBlocker(({ currentLocation, nextLocation }) => dirtyRef.current && `${currentLocation.pathname}${currentLocation.search}` !== `${nextLocation.pathname}${nextLocation.search}`)
  const blockerRef = useRef(blocker)
  blockerRef.current = blocker
  const blockerState = blocker.state
  useEffect(() => {
    if (blockerState !== 'blocked') return
    let cancelled = false
    void confirm({
      title: 'Несохранённые изменения',
      message: 'Есть несохранённые изменения. Покинуть страницу и отказаться от них?',
      confirmLabel: 'Покинуть', cancelLabel: 'Остаться', destructive: true,
    }).then((accepted) => {
      if (cancelled) return
      if (accepted) { setDirty(false); blockerRef.current.proceed?.() }
      else blockerRef.current.reset?.()
    })
    return () => { cancelled = true }
  }, [blockerState, confirm])
  useEffect(() => {
    const guard = (event: BeforeUnloadEvent) => {
      if (!dirtyRef.current) return
      event.preventDefault()
      event.returnValue = ''
    }
    window.addEventListener('beforeunload', guard)
    return () => window.removeEventListener('beforeunload', guard)
  }, [])
  useEffect(() => { setMessage('') }, [path])

  const listing = useQuery({
    queryKey: ['library', 'listing', path],
    queryFn: ({ signal }) => libraryApi.list(path, signal),
    enabled: releasePaths.length === 0 && !searchActive,
    retry: false,
  })
  const directories = useQuery({
    queryKey: ['library', 'directories', submittedSearch, folderOffset, searchSort],
    queryFn: ({ signal }) => libraryApi.directories(submittedSearch, PAGE_SIZE, folderOffset, signal, searchSort),
    enabled: searchActive,
    retry: false,
  })
  const content = !searchActive && listing.data?.ok ? listing.data.data : null
  const items = content?.items ?? []
  const folders = useMemo(() => sortItems((content?.items ?? []).filter((item) => item.type === 'directory'), sort), [content?.items, sort])
  const tracks = useMemo(() => sortItems((content?.items ?? []).filter((item) => item.type === 'file' && (item.extension ?? item.name.slice(-4)).toLocaleLowerCase() === '.mp3'), sort), [content?.items, sort])
  const visiblePaths = useMemo(() => new Set(tracks.map((track) => track.path)), [tracks])
  const directoryPage = searchActive && directories.data?.ok ? directories.data.data : null
  const displayedFolders = searchActive ? directoryPage?.items ?? [] : folders
  const totalMatches = directoryPage?.total

  useEffect(() => {
    if (searchActive && totalMatches !== undefined && folderPage > 1 && folderOffset >= totalMatches) {
      navigate(searchUrl(submittedSearch, Math.max(1, Math.ceil(totalMatches / PAGE_SIZE)), searchSort), { replace: true })
    }
  }, [searchActive, totalMatches, folderPage, folderOffset, navigate, submittedSearch, searchSort])

  function open(pathToOpen: string) {
    if (pathToOpen === path && !searchActive) return
    navigate(libraryUrl(pathToOpen))
  }

  function clearSearch() {
    setFolderSearch('')
    if (searchActive) navigate(libraryUrl(''))
  }

  async function deleteDirectory(target: string, current: boolean) {
    if (!target || deletingDirectory) return
    if (dirtyRef.current) {
      setMessage('Сначала сохраните или отмените несохранённые изменения редактора.')
      return
    }
    if (!await confirm({
      title: 'Физически удалить папку?',
      message: `Папка «${target}» и всё её содержимое будут удалены без возможности отмены.`,
      confirmLabel: 'Удалить папку', cancelLabel: 'Отмена', destructive: true,
    })) return
    setDeletingDirectory(true)
    try {
      const result = await libraryApi.deleteDirectory(target)
      if (!result.ok || !result.data.success) {
        setMessage(`Папка не удалена: ${result.ok ? 'сервер не подтвердил удаление' : result.error.message}`)
        return
      }
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ['library'] }),
        queryClient.invalidateQueries({ queryKey: ['audit'] }),
      ])
      if (current) navigate(libraryUrl(content?.parent_path ?? ''))
      setMessage(`Удалена папка: ${target}`)
    } catch {
      setMessage('Папка не удалена: сервер недоступен. Повторите попытку.')
    } finally {
      setDeletingDirectory(false)
    }
  }

  if (releasePaths.length && !isAdmin) return <section className="library-page" aria-labelledby="library-title">
    <h1 id="library-title">Редактор нескольких релизов</h1>
    <p role="alert">Совместное редактирование опубликованной медиатеки доступно только администратору.</p>
  </section>

  if (releasePaths.length) return <section className="library-page" aria-labelledby="library-title">
    <h1 id="library-title">Многорелизный редактор</h1>
    {releasePaths.length > 20 ? <p role="alert">Откройте не более 20 папок за один раз.</p> : <MultiReleaseEditor key={JSON.stringify(releasePaths)} paths={releasePaths} onDirtyChange={setDirty} onMessage={setMessage}/>}
    {message && <p role="status" className="library-message">{message}</p>}
  </section>

  return <section className="library-page" aria-labelledby="page-title">
    <nav className="library-crumbs" aria-label="Путь в медиатеке">
      {(content?.breadcrumbs?.length ? content.breadcrumbs : [{ name: 'Корень', path: '' }]).map((crumb, index) => <span key={`${crumb.path}:${index}`}><button type="button" onClick={() => open(crumb.path)}>{crumb.name}</button>{index < (content?.breadcrumbs?.length ?? 1) - 1 && <ChevronRight size={14} aria-hidden="true" />}</span>)}
    </nav>

    {!path && <form className="library-search" onSubmit={(event) => {
      event.preventDefault()
      const query = folderSearch.trim()
      if (query) navigate(searchUrl(query, 1, searchActive ? searchSort : sort))
      else clearSearch()
    }}>
      <label htmlFor="library-directory-search">Папки по исполнителю или альбому</label>
      <div>
        <div className="library-search-field">
          <input id="library-directory-search" value={folderSearch} onChange={(event) => setFolderSearch(event.target.value)} placeholder="Поиск по всей медиатеке" maxLength={256}/>
          {(folderSearch || searchActive) && <button type="button" className="library-search-clear" aria-label="Очистить поиск" onClick={clearSearch}><X size={16} aria-hidden="true"/></button>}
        </div>
        <button type="submit"><Search size={16} aria-hidden="true"/> Найти папки</button>
      </div>
    </form>}

    <div className={`library-toolbar${tracks.length ? ' has-release' : ''}`}>
      <label>Сортировка <select value={searchActive ? searchSort : sort} onChange={(event) => {
        const nextSort = event.target.value as SortKey
        if (searchActive) navigate(searchUrl(submittedSearch, 1, nextSort))
        else setSort(nextSort)
      }}><option value="name">Имя</option><option value="date">Дата</option><option value="size">Размер</option></select></label>
      {tracks.length ? <div className="library-toolbar-release"><span className="library-kicker">Релиз</span><strong>{tracks[0]?.album || path.split('/').pop() || 'Треки'}</strong><span>{tracks[0]?.artist || 'Исполнитель не указан'} · {trackCountLabel(tracks.length)}</span></div>
        : <span aria-live="polite">{searchActive ? directoryPage ? `Найдено: ${directoryPage.total}` : '' : content ? `${content.total_directories} папок · ${trackCountLabel(tracks.length)}` : ''}</span>}
      {isAdmin && path && <button type="button" disabled={deletingDirectory} onClick={() => void deleteDirectory(path, true)}><Trash2 size={16}/> Удалить текущую папку</button>}
    </div>
    {searchActive ? <>
      {directories.isPending && <p className="library-state">Ищем папки…</p>}
      {directories.data && !directories.data.ok && <p className="library-state" role="alert">Не удалось найти папки: {directories.data.error.message}</p>}
      {directoryPage && directoryPage.total === 0 && <p className="library-state">Папки не найдены</p>}
    </> : <>
      {listing.isPending && <p className="library-state">Загружаем папку…</p>}
      {listing.data && !listing.data.ok && <p className="library-state" role="alert">Не удалось открыть папку: {listing.data.error.message}</p>}
      {content && !items.length && <p className="library-state">В этой папке пока нет файлов.</p>}
    </>}
    {displayedFolders.length > 0 && <ul className="library-folders" aria-label="Вложенные папки">{displayedFolders.map((folder, index) => {
      const label = searchActive ? folder.path : folder.name
      const countId = `library-folder-count-${index}`
      return <li key={folder.path}><button type="button" aria-label={label} aria-describedby={countId} onClick={() => open(folder.path)}><Folder size={18} aria-hidden="true"/><span>{label}</span><small id={countId}>{folder.track_count == null ? '—' : trackCountLabel(folder.track_count)}</small><ChevronRight size={17} aria-hidden="true"/></button>{isAdmin && <button type="button" disabled={deletingDirectory} aria-label={`Удалить папку ${folder.path}`} onClick={() => void deleteDirectory(folder.path, false)}><Trash2 size={16} aria-hidden="true"/></button>}</li>
    })}</ul>}
    {directoryPage && directoryPage.total > PAGE_SIZE && <div className="library-pages" role="group" aria-label="Страницы поиска">
      <button type="button" disabled={folderPage === 1} onClick={() => navigate(searchUrl(submittedSearch, folderPage - 1, searchSort))}>Назад</button>
      <span>Страница {folderPage} из {Math.ceil(directoryPage.total / PAGE_SIZE)}</span>
      <button type="button" disabled={folderOffset + PAGE_SIZE >= directoryPage.total || folderPage >= MAX_PAGE} onClick={() => navigate(searchUrl(submittedSearch, folderPage + 1, searchSort))}>Далее</button>
    </div>}
    {content && <>
      {tracks.length > 0 && (isAdmin
        ? <TagEditor key={path} path={path} trackItems={tracks} visiblePaths={visiblePaths} onDirtyChange={setDirty} onMessage={setMessage}/>
        : <div className="library-tracks" aria-label="Список дорожек">
            <ul className="library-track-list">{tracks.map((track) => <li key={track.path}>
              <strong>{track.title || track.name}</strong>
              <small>{[track.artist, track.album].filter(Boolean).join(' · ') || track.name}</small>
            </li>)}</ul>
          </div>)}
    </>}
    {message && <p role="status" className="library-message">{message}</p>}
  </section>
}
