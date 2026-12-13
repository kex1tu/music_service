import { useCallback, useEffect, useMemo, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { libraryApi } from '../../shared/api'
import { TagEditor } from './TagEditor'

function ReleaseFolder({ path, onDirty, onMessage }: {
  path: string
  onDirty: (path: string, dirty: boolean) => void
  onMessage: (message: string) => void
}) {
  const listing = useQuery({ queryKey: ['library', 'listing', path], queryFn: ({ signal }) => libraryApi.list(path, signal), retry: false })
  const tracks = useMemo(() => listing.data?.ok ? (listing.data.data.items ?? []).filter((item) => item.type === 'file' && (item.extension ?? item.name.slice(-4)).toLocaleLowerCase() === '.mp3') : [], [listing.data])
  const visible = useMemo(() => new Set(tracks.map((track) => track.path)), [tracks])
  const reportDirty = useCallback((dirty: boolean) => onDirty(path, dirty), [onDirty, path])
  const reportMessage = useCallback((message: string) => onMessage(`${path}: ${message}`), [onMessage, path])
  return <section className="tag-side-panel" aria-label={`Релиз ${path}`}>
    <h2>{path}</h2>
    {listing.isPending && <p role="status">Загружаем папку…</p>}
    {listing.data && !listing.data.ok && <p role="alert">{listing.data.error.message}</p>}
    {listing.data?.ok && !tracks.length && <p>В папке нет MP3.</p>}
    {!!tracks.length && <TagEditor path={path} trackItems={tracks} visiblePaths={visible} onDirtyChange={reportDirty} onMessage={reportMessage}/>}
  </section>
}

export function MultiReleaseEditor({ paths, onDirtyChange, onMessage }: {
  paths: string[]
  onDirtyChange: (dirty: boolean) => void
  onMessage: (message: string) => void
}) {
  const [dirtyByFolder, setDirtyByFolder] = useState<Record<string, boolean>>({})
  const reportDirty = useCallback((path: string, dirty: boolean) => {
    setDirtyByFolder((current) => current[path] === dirty ? current : { ...current, [path]: dirty })
  }, [])
  const dirty = Object.values(dirtyByFolder).some(Boolean)
  useEffect(() => onDirtyChange(dirty), [dirty, onDirtyChange])
  return <div className="library-page">
    <p>Каждая физическая папка имеет собственные выбранные дорожки, черновики и обложки. Сохранение одной папки не изменяет другую.</p>
    {paths.map((path) => <ReleaseFolder key={path} path={path} onDirty={reportDirty} onMessage={onMessage}/>)}
  </div>
}
