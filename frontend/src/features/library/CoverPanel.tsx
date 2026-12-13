import { useEffect, useId, useMemo, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { libraryApi, type TrackTags } from '../../shared/api'
import { Modal } from '../../shared/ui/Dialog'

export type CoverChoice = { scope: 'tracks' | 'release'; base64?: string; url?: string; remove?: boolean; label: string }

export function CoverPanel({ track, selectedCount, cover, onChoose, staged = false }: {
  staged?: boolean
  track: TrackTags | null
  selectedCount: number
  cover: CoverChoice | null
  onChoose: (choice: CoverChoice | null) => void
}) {
  const scopeName = useId()
  const [preview, setPreview] = useState<string | null>(null)
  const [submitted, setSubmitted] = useState('')
  const [scope, setScope] = useState<'tracks' | 'release'>(staged ? 'release' : 'tracks')
  const [sourceFilter, setSourceFilter] = useState('all')
  const [searchOpen, setSearchOpen] = useState(false)
  const [error, setError] = useState('')
  const currentCover = useQuery({ queryKey: ['library', 'cover', track?.path], queryFn: ({ signal }) => libraryApi.cover(track?.path ?? '', signal), enabled: Boolean(track?.path), retry: false })
  const candidates = useQuery({ queryKey: ['library', 'cover-search', submitted], queryFn: ({ signal }) => libraryApi.searchCovers(submitted, signal), enabled: Boolean(submitted), retry: false })
  const uniqueCovers = useMemo(() => {
    if (!candidates.data?.ok) return []
    const seen = new Set<string>()
    return candidates.data.data.filter((item) => {
      const key = item.cover_url.replace(/\/\d+x\d+[^/]*\.(jpg|jpeg|png)$/iu, '')
      if (seen.has(key)) return false
      seen.add(key)
      return true
    })
  }, [candidates.data])
  const sources = [...new Set(uniqueCovers.map((item) => item.source))]
  const filteredCovers = sourceFilter === 'all' ? uniqueCovers : uniqueCovers.filter((item) => item.source === sourceFilter)

  useEffect(() => setSourceFilter('all'), [submitted])

  useEffect(() => {
    if (!currentCover.data?.ok) { setPreview(null); return }
    const objectURL = URL.createObjectURL(currentCover.data.data.blob)
    setPreview(objectURL)
    return () => URL.revokeObjectURL(objectURL)
  }, [currentCover.data])

  async function fileChosen(file: File | undefined) {
    if (!file) return
    if (file.size > 5 * 1024 * 1024) { setError('Обложка должна быть не больше 5 МиБ.'); return }
    if (!['image/jpeg', 'image/png'].includes(file.type)) { setError('Выберите JPEG или PNG.'); return }
    const reader = new FileReader()
    reader.onload = () => {
      const data = String(reader.result ?? '')
      const base64 = data.split(',', 2)[1]
      if (!base64) { setError('Не удалось прочитать изображение.'); return }
      setError('')
      onChoose({ scope, base64, label: file.name })
    }
    reader.onerror = () => setError('Не удалось прочитать изображение.')
    reader.readAsDataURL(file)
  }

  return <section className="tag-side-panel" aria-label="Обложка">
    <h3>Обложка</h3>
    <p>{staged ? 'Обложка применяется к выбранным дорожкам этого релиза при импорте.' : 'Обложка меняется только после сохранения выбранных дорожек. При удалении отдельных обложек общая обложка релиза сохраняется.'}</p>
    {preview && <img className="tag-cover-preview" src={preview} alt={`Текущая обложка: ${track?.title ?? 'трек'}`}/>}
    {!preview && <p>У выбранной дорожки нет обложки.</p>}
    {!staged && <fieldset className="tag-cover-scope"><legend>Область применения</legend><label className={scope === 'tracks' ? 'is-selected' : ''}><input type="radio" name={scopeName} checked={scope === 'tracks'} onChange={() => { setScope('tracks'); if (cover) onChoose({ ...cover, scope: 'tracks' }) }}/> Выбранные дорожки</label><label className={scope === 'release' ? 'is-selected' : ''}><input type="radio" name={scopeName} checked={scope === 'release'} onChange={() => { setScope('release'); if (cover) onChoose({ ...cover, scope: 'release' }) }}/> Весь релиз</label></fieldset>}
    {!staged && <button type="button" disabled={!selectedCount} onClick={() => onChoose({ scope, remove: true, label: 'Удалить обложку' })}>Удалить обложку</button>}
    <label>Файл JPEG/PNG <input type="file" accept="image/jpeg,image/png" onChange={(event) => void fileChosen(event.target.files?.[0])}/></label>
    <button type="button" disabled={!track || !`${track.album_artist || track.artist || ''} ${track.album || track.title || ''}`.trim()} onClick={() => { const next = `${track?.album_artist || track?.artist || ''} ${track?.album || track?.title || ''}`.trim(); setSearchOpen(true); setSubmitted(next); if (next === submitted) void candidates.refetch() }}>Найти обложки</button>
    <Modal open={searchOpen} onOpenChange={setSearchOpen} title="Выбор обложки" description={`${track?.album_artist || track?.artist || ''} — ${track?.album || track?.title || ''}`} size="large"><div className="tag-cover-dialog">
      {candidates.isPending && submitted && <p role="status">Ищем обложки…</p>}
      {candidates.data && !candidates.data.ok && <p role="alert">{candidates.data.error.message}</p>}
      {sources.length > 1 && <div className="tag-cover-sources" aria-label="Источник обложек"><button type="button" aria-pressed={sourceFilter === 'all'} onClick={() => setSourceFilter('all')}>Все ({uniqueCovers.length})</button>{sources.map((source) => <button key={source} type="button" aria-pressed={sourceFilter === source} onClick={() => setSourceFilter(source)}>{source} ({uniqueCovers.filter((item) => item.source === source).length})</button>)}</div>}
      {candidates.data?.ok && !filteredCovers.length && <p>Обложки не найдены.</p>}
      {candidates.data?.ok && <ul className="tag-cover-options">{filteredCovers.map((item) => <li key={`${item.source}:${item.cover_url}`}><img src={item.cover_url} alt="" loading="lazy"/><div><strong>{item.title}</strong><small>{item.source} · {item.width}×{item.height}</small><button type="button" onClick={() => { onChoose({ scope, url: item.cover_url, label: `${item.source}: ${item.title}` }); setSearchOpen(false) }}>Выбрать</button></div></li>)}</ul>}
    </div></Modal>
    {cover && <p role="status">Выбрана: {cover.label} · {cover.scope === 'release' ? 'весь релиз' : `${selectedCount} дорожек`}. <button type="button" onClick={() => onChoose(null)}>Сбросить</button></p>}
    {error && <p role="alert">{error}</p>}
  </section>
}
