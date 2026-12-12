import { useCallback, useEffect, useId, useMemo, useRef, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { flexRender, getCoreRowModel, getSortedRowModel, useReactTable, type ColumnDef, type RowSelectionState, type SortingState } from '@tanstack/react-table'
import { useVirtualizer } from '@tanstack/react-virtual'
import { libraryApi, type LibraryItem, type TrackTags } from '../../shared/api'
import { changeCase, cleanTrackMetadata, EDIT_FIELDS, FIELD_LABELS, fieldDisplay, fileNameFromTags, hasMixedValues, parseField, replaceInSelection, selectedValue, TEXT_FIELDS, trackChanged, type EditField } from './model'
import { CoverPanel } from './CoverPanel'
import { LyricsPanel } from './LyricsPanel'
import { CatalogPanel } from './CatalogPanel'
import { useConfirm } from '../../shared/ui/ConfirmProvider'

type CoverChoice = { scope: 'tracks' | 'release'; base64?: string; url?: string; remove?: boolean; label: string }
type EditingCell = { path: string; field: EditField }
const editorTabs = ['tags', 'cover', 'lyrics', 'catalog'] as const

function safeTracks(tracks: TrackTags[] | null | undefined): TrackTags[] {
  return (tracks ?? []).filter((track) => Boolean(track.path))
}

function nameFromPath(path: string): string {
  return path.split('/').pop() ?? path
}

export function TagEditor({ path, trackItems, visiblePaths, onDirtyChange, onMessage }: {
  path: string
  trackItems: LibraryItem[]
  visiblePaths: Set<string>
  onDirtyChange: (dirty: boolean) => void
  onMessage: (message: string) => void
}) {
  const queryClient = useQueryClient()
  const confirm = useConfirm()
  const tabId = useId()
  const [selection, setSelection] = useState<RowSelectionState>({})
  const [sorting, setSorting] = useState<SortingState>([])
  const [drafts, setDrafts] = useState<Record<string, TrackTags>>({})
  const [editing, setEditing] = useState<EditingCell | null>(null)
  const [editValue, setEditValue] = useState('')
  const [activeCell, setActiveCell] = useState<EditingCell | null>(null)
  const [field, setField] = useState<EditField>('title')
  const [bulkValue, setBulkValue] = useState('')
  const [numberField, setNumberField] = useState<'track_number' | 'disc_number'>('track_number')
  const [find, setFind] = useState('')
  const [replace, setReplace] = useState('')
  const [regex, setRegex] = useState(false)
  const [transformError, setTransformError] = useState('')
  const [showDiff, setShowDiff] = useState(false)
  const [cover, setCover] = useState<CoverChoice | null>(null)
  const [lyricsDirty, setLyricsDirty] = useState(false)
  const [activeTab, setActiveTab] = useState<'tags' | 'cover' | 'lyrics' | 'catalog'>('tags')
  const [activeTrackPath, setActiveTrackPath] = useState<string | null>(null)
  const [mobileOpen, setMobileOpen] = useState(false)
  const returnFocusRef = useRef<HTMLElement | null>(null)
  const inspectorRef = useRef<HTMLElement>(null)
  const [saving, setSaving] = useState(false)
  const [renamePattern, setRenamePattern] = useState('{track}. {title}')
  const [renamePreview, setRenamePreview] = useState<{ current_path: string; new_path: string; status: 'ok' | 'conflict' | 'error'; error?: string }[] | null>(null)
  const [renameItems, setRenameItems] = useState<{ current_path: string; new_name: string }[]>([])
  const [renaming, setRenaming] = useState(false)
  const [deleting, setDeleting] = useState(false)
  const deletingRef = useRef(false)
  const scrollRef = useRef<HTMLDivElement>(null)
  const cancelBlurRef = useRef(false)

  const tagsQuery = useQuery({
    queryKey: ['library', 'tags', path],
    queryFn: async ({ signal }) => {
      if (path) return libraryApi.tags(path, signal)
      const results: Awaited<ReturnType<typeof libraryApi.tags>>[] = new Array(trackItems.length)
      let next = 0
      await Promise.all(Array.from({ length: Math.min(8, trackItems.length) }, async () => {
        while (next < trackItems.length) {
          const index = next++
          results[index] = await libraryApi.tags(trackItems[index].path, signal)
        }
      }))
      const failed = results.find((result) => !result.ok)
      if (failed && !failed.ok) return failed
      return { ok: true as const, data: { tracks: results.flatMap((result) => result.ok ? result.data.tracks ?? [] : []) } }
    },
    retry: false,
  })
  const originals = useMemo(() => {
    if (!tagsQuery.data?.ok) return []
    const listed = new Set(trackItems.map((track) => track.path))
    return safeTracks(tagsQuery.data.data.tracks).filter((track) => track.path && listed.has(track.path))
  }, [tagsQuery.data, trackItems])
  const byPath = useMemo(() => new Map(originals.map((track) => [track.path!, track])), [originals])
  const data = useMemo(() => originals.map((track) => drafts[track.path!] ?? track), [originals, drafts])
  const filteredData = useMemo(() => data.filter((track) => track.path && visiblePaths.has(track.path)), [data, visiblePaths])
  const selectedPaths = Object.keys(selection).filter((key) => selection[key] && visiblePaths.has(key))
  const draftByPath = useMemo(() => new Map(data.map((track) => [track.path, track])), [data])
  const changedPaths = Object.keys(drafts).filter((key) => byPath.has(key) && trackChanged(byPath.get(key)!, drafts[key]))
  const pendingTags = changedPaths.length > 0 || cover !== null
  const pendingCell = Boolean(editing && editValue !== fieldDisplay(draftByPath.get(editing.path)?.[editing.field]))
  const pending = pendingTags || pendingCell || lyricsDirty

  const closeMobileInspector = useCallback(() => {
    setMobileOpen(false)
    requestAnimationFrame(() => {
      const target = activeTrackPath ? scrollRef.current?.querySelector<HTMLElement>(`[data-path="${CSS.escape(activeTrackPath)}"] input[type="checkbox"]`) : null
      ;(target ?? returnFocusRef.current)?.focus()
    })
  }, [activeTrackPath])

  useEffect(() => onDirtyChange(pending || deleting || saving || renaming), [onDirtyChange, pending, deleting, saving, renaming])
  useEffect(() => {
    if (!mobileOpen) return
    inspectorRef.current?.focus()
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') closeMobileInspector()
    }
    document.addEventListener('keydown', onKeyDown)
    return () => document.removeEventListener('keydown', onKeyDown)
  }, [mobileOpen, closeMobileInspector])

  function updateTrack(pathToEdit: string, key: EditField, input: string) {
    const original = byPath.get(pathToEdit)
    if (!original) return
    setDrafts((current) => ({ ...current, [pathToEdit]: { ...(current[pathToEdit] ?? original), [key]: parseField(key, input) } }))
  }

  function applySelected(transform: (tracks: TrackTags[]) => TrackTags[]) {
    if (!selectedTracks.length) return
    const changed = transform(selectedTracks)
    setDrafts((current) => {
      const next = { ...current }
      for (const track of changed) if (track.path) next[track.path] = track
      return next
    })
    setShowDiff(true)
  }

  async function startEditing(pathToEdit: string, key: EditField, value: string) {
    if (!selection[pathToEdit] || !await activateTrack(pathToEdit)) return
    if (window.matchMedia('(max-width: 767px)').matches) {
      returnFocusRef.current = document.activeElement instanceof HTMLElement ? document.activeElement : null
      setActiveTab('tags')
      setMobileOpen(true)
      return
    }
    setActiveCell({ path: pathToEdit, field: key })
    setEditing({ path: pathToEdit, field: key })
    setEditValue(value)
  }

  async function activateTrack(nextPath: string): Promise<boolean> {
    if (nextPath === activeTrackPath) return true
    if (lyricsDirty && !await confirm({
      title: 'Несохранённый текст песни',
      message: 'У текущей дорожки есть несохранённый текст. Перейти к другой дорожке и отказаться от этих изменений?',
      confirmLabel: 'Перейти', cancelLabel: 'Остаться', destructive: true,
    })) return false
    setLyricsDirty(false)
    setActiveTrackPath(nextPath)
    return true
  }

  function finishEditing(save: boolean) {
    if (save && editing) updateTrack(editing.path, editing.field, editValue)
    setEditing(null)
  }

  const columns: ColumnDef<TrackTags>[] = [
    { id: 'select', header: 'Выбор', cell: ({ row }) => <input type="checkbox" aria-label={`Выбрать ${nameFromPath(row.id)}`} checked={Boolean(selection[row.id])} onChange={(event) => { const checked = event.target.checked; const target = event.currentTarget; void (async () => { if (checked && !await activateTrack(row.id)) return; setSelection((current) => ({ ...current, [row.id]: checked })); if (checked) { returnFocusRef.current = target; if (window.matchMedia('(max-width: 767px)').matches) setMobileOpen(true) } else if (activeTrackPath === row.id) setActiveTrackPath(null) })() }}/> },
    { accessorKey: 'track_number', header: '№', cell: ({ row }) => <span className="tag-metric">{row.original.track_number ?? '—'}</span> },
    ...(['title', 'artist', 'genre'] as EditField[]).map((key) => ({
      accessorKey: key,
      header: FIELD_LABELS[key],
      cell: ({ row }: { row: { original: TrackTags } }) => {
        const trackPath = row.original.path ?? ''
        const displayed = fieldDisplay(row.original[key])
        return editing?.path === trackPath && editing.field === key
          ? <input autoFocus aria-label={`Правка ${FIELD_LABELS[key]} ${nameFromPath(trackPath)}`} value={editValue} onChange={(event) => setEditValue(event.target.value)} onBlur={() => { if (!cancelBlurRef.current) finishEditing(true); cancelBlurRef.current = false }} onKeyDown={(event) => {
              if (event.key === 'Enter') { event.preventDefault(); finishEditing(true) }
              if (event.key === 'Escape') { event.preventDefault(); cancelBlurRef.current = true; finishEditing(false) }
            }}/>
          : <button type="button" className="library-cell-button" aria-label={`Редактировать ${FIELD_LABELS[key]} ${nameFromPath(trackPath)}: ${displayed || '—'}`} disabled={!selection[trackPath]} onClick={() => { void startEditing(trackPath, key, displayed) }}>{displayed || '—'}</button>
      },
    })),
    { accessorKey: 'bitrate', header: 'Кбит/с', cell: ({ row }) => <span className="tag-metric">{row.original.bitrate ?? '—'}</span> },
    { accessorKey: 'duration', header: 'Время', cell: ({ row }) => <span className="tag-metric">{row.original.duration ? `${Math.floor(row.original.duration / 60)}:${String(Math.floor(row.original.duration % 60)).padStart(2, '0')}` : '—'}</span> },
    { accessorKey: 'lyrics_status', header: 'Текст', cell: ({ row }) => <span>{row.original.lyrics_status === 'none' ? '—' : row.original.lyrics_status?.toUpperCase() ?? '—'}</span> },
  ]
  const table = useReactTable({ data: filteredData, columns, getRowId: (row) => row.path ?? '', state: { rowSelection: selection, sorting }, onRowSelectionChange: setSelection, onSortingChange: setSorting, getCoreRowModel: getCoreRowModel(), getSortedRowModel: getSortedRowModel(), enableRowSelection: true })
  const rows = table.getRowModel().rows
  const selectedTracks = rows.filter((row) => selection[row.id]).map((row) => row.original)
  const virtualizer = useVirtualizer({ count: rows.length, getScrollElement: () => scrollRef.current, getItemKey: (index) => rows[index]?.id ?? index, estimateSize: () => 55, overscan: 8, useFlushSync: false })

  const saveMutation = useMutation({ mutationFn: (body: { tracks: TrackTags[]; cover?: { scope: 'tracks' | 'release'; base64?: string; url?: string; remove?: boolean } }) => libraryApi.save(body) })

  async function saveSelected() {
    if (saving || deletingRef.current || renaming || !selectedTracks.length) return
    const changed = selectedTracks.filter((track) => track.path && (changedPaths.includes(track.path) || cover !== null))
    if (!changed.length) { onMessage('У выбранных дорожек нет изменений.'); return }
    if (cover?.scope === 'release' && (selectedPaths.length !== trackItems.length || changed.length !== trackItems.length || changed.length > 100)) {
      onMessage('Для обложки релиза выберите все MP3 этой папки (не более 100 дорожек).'); return
    }
    if (cover?.remove) {
      if (changedPaths.length || pendingCell || lyricsDirty) {
        onMessage('Сначала сохраните или отмените правки тегов и текста отдельно от удаления обложки.')
        return
      }
      if (!await confirm({
        title: 'Удалить обложку?',
        message: `Удалить обложки выбранных дорожек${cover.scope === 'release' ? ' и общую обложку релиза' : ''}?\n${selectedPaths.join('\n')}`,
        confirmLabel: 'Удалить', cancelLabel: 'Отмена', destructive: true,
      })) return
    }
    setSaving(true)
    const savedPaths = new Set<string>()
    const submittedByPath = new Map(changed.map((track) => [track.path, track]))
    const failures: string[] = []
    const coverPayload = cover ? { scope: cover.scope, base64: cover.base64, url: cover.url, remove: cover.remove } : undefined
    for (let index = 0; index < changed.length; index += 100) {
      const group = changed.slice(index, index + 100)
      const result = await saveMutation.mutateAsync({ tracks: group, cover: coverPayload })
      if (!result.ok) { failures.push(result.error.message); continue }
      for (const item of result.data.track_results) {
        if (item.status === 'saved') savedPaths.add(item.path)
        else failures.push(`${nameFromPath(item.path)}: ${item.error ?? 'ошибка записи'}`)
      }
      if (result.data.cover_error) failures.push(result.data.cover_error)
    }
    if (savedPaths.size) {
      // A late save acknowledgement must not discard edits made after submission.
      setDrafts((current) => Object.fromEntries(Object.entries(current).filter(([key, draft]) => !savedPaths.has(key) || draft !== submittedByPath.get(key))))
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ['library', 'tags', path] }),
        queryClient.invalidateQueries({ queryKey: ['library', 'listing', path] }),
        ...(cover ? [queryClient.invalidateQueries({ queryKey: ['library', 'cover'] })] : []),
      ])
    }
    if (!failures.length) setCover((current) => current === cover ? null : current)
    setSaving(false)
    setShowDiff(Boolean(failures.length))
    onMessage(failures.length ? `Сохранено: ${savedPaths.size}. Ошибки: ${failures.join('; ')}` : `Сохранено дорожек: ${savedPaths.size}`)
  }

  function copySelection(event: React.ClipboardEvent<HTMLDivElement>) {
    if (event.target instanceof HTMLInputElement) return
    const value = selectedTracks.length ? selectedTracks.map((track) => `${fieldDisplay(track.title)}\t${fieldDisplay(track.artist)}\t${fieldDisplay(track.genre)}`).join('\n') : activeCell ? fieldDisplay(data.find((track) => track.path === activeCell.path)?.[activeCell.field]) : ''
    if (!value) return
    event.clipboardData.setData('text/plain', value)
    event.preventDefault()
  }

  function pasteSelection(event: React.ClipboardEvent<HTMLDivElement>) {
    if (event.target instanceof HTMLInputElement) return
    const value = event.clipboardData.getData('text/plain')
    if (!value) return
    event.preventDefault()
    if (selectedTracks.length) {
      const [title, artist, genre] = value.split(/\t|\r?\n/)
      applySelected((tracks) => tracks.map((track) => ({ ...track, title: title ?? track.title, artist: artist ?? track.artist, genre: genre ?? track.genre })))
    } else if (activeCell) updateTrack(activeCell.path, activeCell.field, value.split(/\t|\r?\n/)[0])
  }

  async function previewRename() {
    if (!selectedTracks.length || pending || deletingRef.current || saving || renaming) return
    const items = selectedTracks.map((track) => ({ current_path: track.path!, new_name: fileNameFromTags(track, renamePattern) }))
    if (items.some((item) => !item.new_name)) { onMessage('Шаблон дал пустое имя для одной из дорожек.'); return }
    const result = await libraryApi.renamePreview(items)
    if (!result.ok) { onMessage(`Предпросмотр переименования: ${result.error.message}`); return }
    setRenameItems(items)
    setRenamePreview(result.data)
  }

  async function confirmRename() {
    const currentItems = selectedTracks.map((track) => ({ current_path: track.path!, new_name: fileNameFromTags(track, renamePattern) }))
    if (pending || deletingRef.current || saving || renaming || !renamePreview?.length || renamePreview.some((item) => item.status !== 'ok') || JSON.stringify(currentItems) !== JSON.stringify(renameItems)) return
    if (!await confirm({ title: 'Переименование файлов', message: 'Переименовать выбранные MP3 и связанные файлы?', confirmLabel: 'Переименовать' })) return
    setRenaming(true)
    const result = await libraryApi.rename(renameItems)
    setRenaming(false)
    if (!result.ok) { onMessage(`Переименование не завершено: ${result.error.message}`); return }
    const failed = result.data.filter((item) => item.status !== 'ok')
    onMessage(failed.length ? `Переименование: ${failed.length} ошибок. Проверьте список файлов.` : `Переименовано: ${result.data.length}`)
    setRenamePreview(null)
    setRenameItems([])
    setSelection({})
    await Promise.all([queryClient.invalidateQueries({ queryKey: ['library', 'listing', path] }), queryClient.invalidateQueries({ queryKey: ['library', 'tags', path] })])
  }

  async function deleteSelected() {
    if (pending || saving || renaming || deletingRef.current || !selectedPaths.length) return
    const paths = [...selectedPaths]
    if (!await confirm({
      title: 'Удалить выбранные файлы?',
      message: `Удалить выбранные MP3 и принадлежащие им сопутствующие файлы?\n${paths.join('\n')}`,
      confirmLabel: 'Удалить', cancelLabel: 'Отмена', destructive: true,
    })) return
    deletingRef.current = true
    setDeleting(true)
    setSelection({})
    setRenamePreview(null)
    setRenameItems([])
    onMessage('Удаляем выбранные файлы…')
    try {
      const result = await libraryApi.deleteFiles(paths)
      if (!result.ok) {
        onMessage(`Удаление не подтверждено: ${result.error.message}. Проверьте обновлённый список перед повтором.`)
      } else {
        const deleted = new Set(result.data.deleted_paths ?? [])
        const failed = paths.filter((p) => !deleted.has(p))
        if (!result.data.success || failed.length || deleted.size !== paths.length) {
          onMessage(`Удалено подтверждённых файлов: ${paths.length - failed.length}. Не подтверждено: ${failed.join(', ') || 'неожиданный ответ сервера'}. Проверьте обновлённый список.`)
        } else {
          onMessage(`Удалено файлов: ${paths.length}`)
        }
      }
    } finally {
      // A lost response may have changed the filesystem. Never retry
      // automatically or keep the destructive selection after the request.
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ['library'] }),
        queryClient.invalidateQueries({ queryKey: ['audit'] }),
      ])
      setActiveTrackPath(null)
      deletingRef.current = false
      setDeleting(false)
    }
  }

  const activeTrack = draftByPath.get(activeTrackPath ?? undefined) ?? null
  const activeHidden = Boolean(activeTrackPath && !visiblePaths.has(activeTrackPath))

  return <section className="tag-editor" aria-labelledby={`${tabId}-editor-title`} aria-busy={deleting} inert={deleting}>
    <div className="library-subhead"><div><h2 id={`${tabId}-editor-title`}>Редактор тегов</h2><p>{rows.length} дорожек · выбрано {selectedPaths.length} · изменений {changedPaths.length}</p></div><div className="tag-editor-actions"><button type="button" className="tag-open-mobile" disabled={!selectedPaths.length} onClick={() => { returnFocusRef.current = document.activeElement instanceof HTMLElement ? document.activeElement : null; setMobileOpen(true) }}>Открыть редактор</button><button type="button" onClick={() => setSelection(Object.fromEntries(filteredData.map((track) => [track.path!, true])))}>Выбрать все</button><button type="button" onClick={() => setSelection({})}>Снять выбор</button><button type="button" disabled={!selectedPaths.length || pending || saving || renaming || deleting} onClick={() => void deleteSelected()}>Удалить выбранные файлы</button></div></div>
    {tagsQuery.isPending && <p className="library-state">Читаем ID3…</p>}
    {activeHidden && <p className="library-state" role="status">Активная дорожка скрыта фильтром. Инспектор и вкладки всё ещё относятся к {nameFromPath(activeTrackPath ?? '')}.</p>}
    {tagsQuery.data && !tagsQuery.data.ok && <p role="alert" className="library-state">Не удалось прочитать теги: {tagsQuery.data.error.message}</p>}
    {!!rows.length && <>
      <div className="tag-editor-layout"><div className="tag-table-pane"><div className="tag-grid-header">{table.getHeaderGroups()[0].headers.map((header) => <button key={header.id} type="button" disabled={header.id === 'select'} onClick={header.column.getToggleSortingHandler()}>{flexRender(header.column.columnDef.header, header.getContext())}</button>)}</div>
      <div className="tag-grid-scroll" ref={scrollRef} role="grid" aria-label="Теги дорожек" aria-rowcount={rows.length} onCopy={copySelection} onPaste={pasteSelection}>
        <div style={{ height: virtualizer.getTotalSize(), position: 'relative' }}>{virtualizer.getVirtualItems().map((virtualRow) => {
          const row = rows[virtualRow.index]
          return <div key={row.id} role="row" aria-rowindex={virtualRow.index + 1} data-index={virtualRow.index} ref={virtualizer.measureElement} data-testid="tag-row" data-path={row.id} className={`tag-grid-row${selection[row.id] ? ' is-selected' : ''}`} tabIndex={activeTrackPath === row.id ? 0 : -1} style={{ position: 'absolute', top: 0, left: 0, width: '100%', transform: `translateY(${virtualRow.start}px)` }} onKeyDown={(event) => {
            if (event.target !== event.currentTarget) return
            if (event.key === ' ') { event.preventDefault(); row.toggleSelected() }
            if (event.key === 'Enter') { if (selection[row.id]) void startEditing(row.id, 'title', fieldDisplay(row.original.title)); else { row.toggleSelected(); void activateTrack(row.id) } }
            if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
              event.preventDefault()
              const nextIndex = Math.max(0, Math.min(rows.length - 1, virtualRow.index + (event.key === 'ArrowDown' ? 1 : -1)))
              const next = rows[nextIndex]
              void (async () => {
                if (!await activateTrack(next.id)) return
                virtualizer.scrollToIndex(nextIndex)
                requestAnimationFrame(() => scrollRef.current?.querySelector<HTMLElement>(`[data-path="${CSS.escape(next.id)}"]`)?.focus())
              })()
            }
          }}>
            {row.getVisibleCells().map((cell) => <div key={cell.id} role="gridcell" aria-selected={activeCell?.path === row.id && activeCell.field === cell.column.id}>{flexRender(cell.column.columnDef.cell, cell.getContext())}</div>)}
          </div>
        })}</div>
      </div>
      </div><aside className={`tag-editor-inspector${mobileOpen ? ' is-open' : ''}`} ref={inspectorRef} tabIndex={-1} aria-label="Инспектор тегов"><div className="tag-mobile-heading"><strong>Инспектор тегов</strong><button type="button" onClick={closeMobileInspector} aria-label="Закрыть редактор тегов">Закрыть</button></div><div className="tag-inspector-content"><div className="tag-editor-tabs" role="tablist" aria-label="Разделы редактора">{editorTabs.map((tab, index) => <button key={tab} id={`${tabId}-tab-${tab}`} type="button" role="tab" aria-selected={activeTab === tab} aria-controls={`${tabId}-panel-${tab}`} tabIndex={activeTab === tab ? 0 : -1} onClick={() => setActiveTab(tab)} onKeyDown={(event) => {
        let next: number
        switch (event.key) {
          case 'ArrowRight': next = (index + 1) % editorTabs.length; break
          case 'ArrowLeft': next = (index + editorTabs.length - 1) % editorTabs.length; break
          case 'Home': next = 0; break
          case 'End': next = editorTabs.length - 1; break
          default: return
        }
        event.preventDefault()
        setActiveTab(editorTabs[next]!)
        event.currentTarget.parentElement?.querySelectorAll<HTMLButtonElement>('[role="tab"]')[next]?.focus()
      }}>{({ tags: 'Правка', cover: 'Обложка', lyrics: 'Текст', catalog: 'Каталог' })[tab]}</button>)}</div>
      <div role="tabpanel" className="tag-tab-panel" id={`${tabId}-panel-tags`} aria-labelledby={`${tabId}-tab-tags`} hidden={activeTab !== 'tags'}>
      {activeTab === 'tags' && <div className="tag-editor-panel">
        <div className="tag-inspector"><h3>Инспектор</h3><p>{selectedPaths.length ? `Выбрано ${selectedPaths.length}` : activeTrack ? nameFromPath(activeTrack.path ?? '') : 'Выберите дорожку'}</p><div className="tag-inspector-fields">{EDIT_FIELDS.map((key) => <label key={key}>{FIELD_LABELS[key]}<input value={selectedTracks.length ? selectedValue(selectedTracks, key) : fieldDisplay(activeTrack?.[key])} placeholder={hasMixedValues(selectedTracks, key) ? 'Смешанные значения' : undefined} onChange={(event) => {
          if (selectedTracks.length) applySelected((tracks) => tracks.map((track) => ({ ...track, [key]: parseField(key, event.target.value) })))
          else if (activeTrack?.path) updateTrack(activeTrack.path, key, event.target.value)
        }} disabled={!selectedTracks.length} type={['year', 'track_number', 'track_total', 'disc_number', 'disc_total'].includes(key) ? 'number' : 'text'}/></label>)}</div></div>
        <div className="tag-bulk" hidden={!selectedPaths.length}><h3>Массовые действия</h3><p>Действуют только на выбранные строки.</p><label>Поле <select aria-label="Поле" value={field} onChange={(event) => setField(event.target.value as EditField)}>{EDIT_FIELDS.map((key) => <option key={key} value={key}>{FIELD_LABELS[key]}</option>)}</select></label><label>Новое значение <input value={bulkValue} onChange={(event) => setBulkValue(event.target.value)}/></label><button type="button" disabled={!selectedTracks.length} onClick={() => applySelected((tracks) => tracks.map((track) => ({ ...track, [field]: parseField(field, bulkValue) })))}>Применить значение</button><div className="tag-bulk-buttons"><button type="button" disabled={!selectedTracks.length || !TEXT_FIELDS.includes(field)} onClick={() => applySelected((tracks) => changeCase(tracks, field, 'upper'))}>ВЕРХНИЙ</button><button type="button" disabled={!selectedTracks.length || !TEXT_FIELDS.includes(field)} onClick={() => applySelected((tracks) => changeCase(tracks, field, 'lower'))}>нижний</button><button type="button" disabled={!selectedTracks.length || !TEXT_FIELDS.includes(field)} onClick={() => applySelected((tracks) => changeCase(tracks, field, 'title'))}>Каждое Слово</button><button type="button" disabled={!selectedTracks.length} onClick={() => applySelected((tracks) => tracks.map(cleanTrackMetadata))}>Очистить названия и feat.</button><label>Нумеровать <select value={numberField} onChange={(event) => setNumberField(event.target.value as 'track_number' | 'disc_number')}><option value="track_number">Дорожки</option><option value="disc_number">Диски</option></select></label><button type="button" disabled={!selectedTracks.length} onClick={() => applySelected((tracks) => tracks.map((track, index) => ({ ...track, [numberField]: index + 1 })))}>Нумеровать</button></div><label>Найти <input value={find} onChange={(event) => setFind(event.target.value)}/></label><label>Заменить <input value={replace} onChange={(event) => setReplace(event.target.value)}/></label><label className="tag-checkbox"><input type="checkbox" checked={regex} onChange={(event) => setRegex(event.target.checked)}/> Regex</label><button type="button" disabled={!selectedTracks.length || !find || !TEXT_FIELDS.includes(field)} onClick={() => { try { applySelected((tracks) => replaceInSelection(tracks, field, find, replace, regex)); setTransformError('') } catch { setTransformError('Некорректное регулярное выражение') } }}>Предпросмотр замены</button>{transformError && <p role="alert">{transformError}</p>}</div>
      </div>}
      {activeTab === 'tags' && <div className="tag-side-panel"><h3>Теги → имя файла</h3><p>Переименование выполняется отдельно после сохранения тегов. Папка не меняется.</p><label>Шаблон имени <input value={renamePattern} onChange={(event) => { setRenamePattern(event.target.value); setRenamePreview(null) }} placeholder="{track}. {title}"/></label><p>Поля: {'{track}'}, {'{disc}'}, {'{title}'}, {'{artist}'}, {'{album}'}</p><button type="button" disabled={!selectedTracks.length || pending || !renamePattern.trim() || renaming} onClick={() => void previewRename()}>Проверить переименование</button>{renamePreview && <><ul className="tag-rename-preview">{renamePreview.map((item) => <li key={item.current_path}>{nameFromPath(item.current_path)} → {nameFromPath(item.new_path)} · {item.status}{item.error ? `: ${item.error}` : ''}</li>)}</ul><button type="button" disabled={renamePreview.some((item) => item.status !== 'ok') || renaming} onClick={() => void confirmRename()}>{renaming ? 'Переименовываем…' : 'Подтвердить переименование'}</button></>}</div>}
      </div>
      <div role="tabpanel" className="tag-tab-panel" id={`${tabId}-panel-cover`} aria-labelledby={`${tabId}-tab-cover`} hidden={activeTab !== 'cover'}>{activeTab === 'cover' && <CoverPanel track={activeTrack} selectedCount={selectedPaths.length} cover={cover} onChoose={setCover} />}</div>
      <div role="tabpanel" className="tag-tab-panel" id={`${tabId}-panel-lyrics`} aria-labelledby={`${tabId}-tab-lyrics`} hidden={activeTab !== 'lyrics'}><LyricsPanel key={activeTrack?.path ?? 'none'} track={activeTrack} onMessage={onMessage} onDirtyChange={setLyricsDirty} /></div>
      <div role="tabpanel" className="tag-tab-panel" id={`${tabId}-panel-catalog`} aria-labelledby={`${tabId}-tab-catalog`} hidden={activeTab !== 'catalog'}>{activeTab === 'catalog' && <CatalogPanel key={activeTrack?.path ?? 'none'} track={activeTrack} onApply={(updates) => { if (activeTrack?.path) setDrafts((current) => ({ ...current, [activeTrack.path!]: { ...(current[activeTrack.path!] ?? activeTrack), ...updates } })); setShowDiff(true) }} />}</div>
      <div className="tag-save-bar"><button type="button" onClick={() => setShowDiff((value) => !value)} disabled={!pendingTags}>Предпросмотр изменений</button><button type="button" onClick={() => { setDrafts({}); setCover(null); setShowDiff(false) }} disabled={!pendingTags}>Отменить черновик</button><button type="button" className="tag-save-primary" onClick={() => void saveSelected()} disabled={!pendingTags || !selectedPaths.length || saving}>{saving ? 'Сохраняем…' : 'Сохранить выбранные'}</button></div>
      {showDiff && <div className="tag-diff" aria-label="Предпросмотр изменений"><h3>Изменения до сохранения</h3>{changedPaths.length ? <ul>{changedPaths.map((changedPath) => <li key={changedPath}><strong>{nameFromPath(changedPath)}</strong>{EDIT_FIELDS.filter((key) => (byPath.get(changedPath)?.[key] ?? '') !== (drafts[changedPath]?.[key] ?? '')).map((key) => <span key={key}>{FIELD_LABELS[key]}: {fieldDisplay(byPath.get(changedPath)?.[key]) || '—'} → {fieldDisplay(drafts[changedPath]?.[key]) || '—'}</span>)}</li>)}</ul> : <p>Теги не менялись.</p>}{cover && <p>Обложка: {cover.label} · {cover.scope === 'release' ? 'весь релиз' : 'выбранные дорожки'}</p>}</div>}
    </div></aside></div></>}
  </section>
}
