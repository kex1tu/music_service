import { useEffect, useMemo, useRef, useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useBlocker, useNavigate, useSearchParams } from 'react-router'
import { ChevronRight, Folder, Search, Trash2 } from 'lucide-react'
import { libraryApi, type LibraryItem } from '../../shared/api'
import { TagEditor } from './TagEditor'
import { useSessionQuery } from '../auth'
import { MultiReleaseEditor } from './MultiReleaseEditor'
import { useConfirm } from '../../shared/ui/ConfirmProvider'

type SortKey = 'name' | 'date' | 'size'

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

export function LibraryPage() {
  const sessionQuery = useSessionQuery()
  const isAdmin = Boolean(sessionQuery.data?.ok && sessionQuery.data.data.role === 'admin')
  const [params] = useSearchParams()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const confirm = useConfirm()
  const path = params.get('path') ?? ''
  const releasePaths = useMemo(() => [...new Set(params.getAll('release').filter(Boolean))], [params])
  const [folderSearch, setFolderSearch] = useState('')
  const [submittedSearch, setSubmittedSearch] = useState<string | null>(null)
  const [folderOffset, setFolderOffset] = useState(0)
  const [trackSearch, setTrackSearch] = useState('')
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
  const tracks = useMemo(() => sortItems((content?.items ?? []).filter((item) => item.type === 'file' && (item.extension ?? item.name.slice(-4)).toLocaleLowerCase() === '.mp3'), sort), [content?.items, sort])
  const visibleTracks = useMemo(() => tracks.filter((item) => `${item.name} ${item.title ?? ''} ${item.artist ?? ''}`.toLocaleLowerCase().includes(trackSearch.toLocaleLowerCase())), [tracks, trackSearch])
  const visiblePaths = useMemo(() => new Set(visibleTracks.map((track) => track.path)), [visibleTracks])
  const directoryPage = directories.data?.ok ? directories.data.data : null

  function open(pathToOpen: string) {
    if (pathToOpen === path) return
    navigate(libraryUrl(pathToOpen))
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

    {!path && <form className="library-search" onSubmit={(event) => { event.preventDefault(); setFolderOffset(0); setSubmittedSearch(folderSearch.trim()) }}>
      <label htmlFor="library-directory-search">Папки по исполнителю или альбому</label>
      <div><input id="library-directory-search" value={folderSearch} onChange={(event) => setFolderSearch(event.target.value)} placeholder="Поиск по всей медиатеке" maxLength={256}/><button type="submit"><Search size={16}/> Найти папки</button></div>
    </form>}
    {!path && submittedSearch !== null && <div className="library-directory-results" aria-live="polite">
      <div className="library-subhead"><strong>Найденные папки</strong><button type="button" onClick={() => setSubmittedSearch(null)}>Скрыть</button></div>
      {directories.isPending && <p>Ищем папки…</p>}
      {directories.data && !directories.data.ok && <p role="alert">Не удалось найти папки: {directories.data.error.message}</p>}
      {directoryPage && <><p>{directoryPage.total ? `Найдено: ${directoryPage.total}` : 'Папки не найдены'}</p><ul>{directoryPage.items.map((folder) => <li key={folder.path}><button type="button" onClick={() => { open(folder.path); setSubmittedSearch(null) }}><Folder size={17}/><span>{folder.path}</span></button></li>)}</ul><div className="library-pages"><button type="button" disabled={!folderOffset} onClick={() => setFolderOffset(Math.max(0, folderOffset - 50))}>Назад</button><button type="button" disabled={folderOffset + 50 >= directoryPage.total} onClick={() => setFolderOffset(folderOffset + 50)}>Далее</button></div></>}
    </div>}

    <div className="library-toolbar"><label>Сортировка <select value={sort} onChange={(event) => setSort(event.target.value as SortKey)}><option value="name">Имя</option><option value="date">Дата</option><option value="size">Размер</option></select></label><span>{content ? `${content.total_directories} папок · ${trackCountLabel(tracks.length)}` : ''}</span>{isAdmin && path && <button type="button" disabled={deletingDirectory} onClick={() => void deleteDirectory(path, true)}><Trash2 size={16}/> Удалить текущую папку</button>}</div>
    {listing.isPending && <p className="library-state">Загружаем папку…</p>}
    {listing.data && !listing.data.ok && <p className="library-state" role="alert">Не удалось открыть папку: {listing.data.error.message}</p>}
    {content && <>
      {!items.length && <p className="library-state">В этой папке пока нет файлов.</p>}
      {folders.length > 0 && <ul className="library-folders" aria-label="Вложенные папки">{folders.map((folder) => <li key={folder.path}><button type="button" onClick={() => open(folder.path)}><Folder size={18}/><span>{folder.name}</span><small>{folder.track_count ?? 0} треков</small><ChevronRight size={17}/></button>{isAdmin && <button type="button" disabled={deletingDirectory} aria-label={`Удалить папку ${folder.path}`} onClick={() => void deleteDirectory(folder.path, false)}><Trash2 size={16}/></button>}</li>)}</ul>}
      {tracks.length > 0 && <div className="library-tracks"><div className="library-subhead"><div><span className="library-kicker">Релиз</span><h2>{tracks[0]?.album || path.split("/").pop() || "Треки"}</h2><p>{tracks[0]?.artist || "Исполнитель не указан"} · {tracks.length} треков</p></div><label>Поиск в этой папке <input value={trackSearch} onChange={(event) => setTrackSearch(event.target.value)} placeholder="Название или артист"/></label></div>{!visibleTracks.length && <p className="library-state">В открытой папке нет совпадений.</p>}</div>}
      {tracks.length > 0 && (isAdmin
        ? <TagEditor key={path} path={path} trackItems={tracks} visiblePaths={visiblePaths} onDirtyChange={setDirty} onMessage={setMessage}/>
        : <div className="library-tracks" aria-label="Список дорожек">
            <ul className="library-track-list">{visibleTracks.map((track) => <li key={track.path}>
              <strong>{track.title || track.name}</strong>
              <small>{[track.artist, track.album].filter(Boolean).join(' · ') || track.name}</small>
            </li>)}</ul>
          </div>)}
      {message && <p role="status" className="library-message">{message}</p>}
    </>}
  </section>
}
