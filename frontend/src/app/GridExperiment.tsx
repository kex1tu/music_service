import { useMemo, useRef, useState } from 'react'
import {
  flexRender,
  getCoreRowModel,
  getSortedRowModel,
  useReactTable,
  type ColumnDef,
  type RowSelectionState,
  type SortingState,
} from '@tanstack/react-table'
import { useVirtualizer } from '@tanstack/react-virtual'

type Track = { id: string; title: string; artist: string; genre: string }
type EditableField = 'title' | 'artist' | 'genre'

function makeRows(count: number): Track[] {
  return Array.from({ length: count }, (_, index) => ({
    id: `track-${index + 1}`,
    title: `Трек ${String(index + 1).padStart(5, '0')}`,
    artist: `Исполнитель ${index % 37}`,
    genre: index % 2 ? 'Rock' : 'Electronic',
  }))
}

export function GridExperiment() {
  const [data, setData] = useState(() => makeRows(2000))
  const [sorting, setSorting] = useState<SortingState>([])
  const [selection, setSelection] = useState<RowSelectionState>({})
  const [activeId, setActiveId] = useState('track-1')
  const [activeCell, setActiveCell] = useState<{ id: string; field: EditableField }>({ id: 'track-1', field: 'title' })
  const [editing, setEditing] = useState<{ id: string; field: EditableField } | null>(null)
  const [batchGenre, setBatchGenre] = useState('Ambient')
  const [notice, setNotice] = useState('')
  const scrollRef = useRef<HTMLDivElement>(null)

  const updateField = (id: string, field: EditableField, value: string) => {
    setData((rows) => rows.map((row) => row.id === id ? { ...row, [field]: value } : row))
    setEditing(null)
  }

  const columns = useMemo<ColumnDef<Track>[]>(() => [
    {
      id: 'select',
      header: 'Выбор',
      cell: ({ row }) => <label className="grid-lab-select"><input aria-label={`Выбрать ${row.original.title}`} type="checkbox" checked={row.getIsSelected()} onChange={row.getToggleSelectedHandler()} /></label>,
    },
    ...(['title', 'artist', 'genre'] as EditableField[]).map((field) => ({
      accessorKey: field,
      header: field === 'title' ? 'Название' : field === 'artist' ? 'Исполнитель' : 'Жанр',
      cell: ({ row }: { row: { original: Track } }) => editing?.id === row.original.id && editing.field === field
        ? <input
            autoFocus
            aria-label={`Правка ${field} ${row.original.id}`}
            defaultValue={row.original[field]}
            onBlur={(event) => updateField(row.original.id, field, event.currentTarget.value)}
            onKeyDown={(event) => {
              if (event.key === 'Enter') { updateField(row.original.id, field, event.currentTarget.value) }
              if (event.key === 'Escape') { setEditing(null) }
            }}
          />
        : <button className="grid-lab-cell" onClick={() => { setActiveId(row.original.id); setActiveCell({ id: row.original.id, field }); setEditing({ id: row.original.id, field }) }} title={`Редактировать ${field}`}>
            {row.original[field]}
          </button>,
    })),
  ], [editing])

  const table = useReactTable({
    data,
    columns,
    getRowId: (row) => row.id,
    state: { sorting, rowSelection: selection },
    onSortingChange: setSorting,
    onRowSelectionChange: setSelection,
    getCoreRowModel: getCoreRowModel(),
    getSortedRowModel: getSortedRowModel(),
    enableRowSelection: true,
  })
  const rows = table.getRowModel().rows
  const virtualizer = useVirtualizer({
    count: rows.length,
    getScrollElement: () => scrollRef.current,
    getItemKey: (index) => rows[index]?.id ?? index,
    estimateSize: () => 96,
    overscan: 8,
    useFlushSync: false,
  })
  const selectedIds = Object.keys(selection).filter((id) => selection[id])
  const dataById = useMemo(() => new Map(data.map((row) => [row.id, row])), [data])
  const selectedRows = selectedIds.map((id) => dataById.get(id)).filter((row): row is Track => row !== undefined)
  const mixedGenre = new Set(selectedRows.map((row) => row.genre)).size > 1

  const copySelected = (event: React.ClipboardEvent<HTMLDivElement>) => {
    if (event.target instanceof HTMLInputElement) return
    const source = selectedRows.length ? selectedRows : []
    const copied = source.length
      ? source.map((row) => `${row.title}\t${row.artist}\t${row.genre}`).join('\n')
      : dataById.get(activeCell.id)?.[activeCell.field] ?? ''
    event.clipboardData.setData('text/plain', copied)
    event.preventDefault()
    setNotice(source.length ? `Скопировано строк: ${source.length}` : `Скопирована ячейка: ${activeCell.field}`)
  }
  const pasteSelected = (event: React.ClipboardEvent<HTMLDivElement>) => {
    if (event.target instanceof HTMLInputElement) return
    const cells = event.clipboardData.getData('text/plain').split(/\t|\r?\n/)
    const ids = new Set(selectedIds)
    setData((current) => current.map((row) => ids.has(row.id)
      ? { ...row, title: cells[0] ?? row.title, artist: cells[1] ?? row.artist, genre: cells[2] ?? row.genre }
      : row.id === activeCell.id && !ids.size ? { ...row, [activeCell.field]: cells[0] ?? row[activeCell.field] } : row))
    event.preventDefault()
    setNotice(ids.size ? `Вставлено в строк: ${ids.size}` : `Вставлено в ячейку: ${activeCell.field}`)
  }

  return <section className="grid-lab" aria-label="Эксперимент грида" onCopy={copySelected} onPaste={pasteSelected}>
    <h1>Эксперимент грида</h1>
    <p>Синтетические данные. Таблица и виртуализация проверяются отдельно от медиатеки.</p>
    <div className="grid-lab-tools">
      <label>Строки <select value={data.length} onChange={(event) => { setData(makeRows(Number(event.target.value))); setSelection({}); setActiveId('track-1'); setActiveCell({ id: 'track-1', field: 'title' }); scrollRef.current?.scrollTo(0, 0) }}>
        <option value="2000">2 000</option><option value="10000">10 000</option>
      </select></label>
      <label>Жанр для выбранных <input value={batchGenre} onChange={(event) => setBatchGenre(event.target.value)} /></label>
      <button onClick={() => { const ids = new Set(selectedIds); setData((current) => current.map((row) => ids.has(row.id) ? { ...row, genre: batchGenre } : row)); setNotice(`Изменено строк: ${ids.size}`) }} disabled={!selectedIds.length}>Применить к выбранным</button>
      <span data-testid="grid-selection">Выбрано: {selectedIds.length}{selectedRows.length ? ` · Жанр: ${mixedGenre ? 'смешанный' : selectedRows[0].genre}` : ''}</span>
    </div>
    <p className="grid-lab-hint">Выберите строки и измените жанр. Enter открывает правку названия; стрелки перемещают фокус. Ctrl+C/Ctrl+V работают на фокусированной строке.</p>
    <div className="grid-lab-header" role="row">
      {table.getHeaderGroups()[0].headers.map((header) => <button key={header.id} onClick={header.column.getToggleSortingHandler()} disabled={header.id === 'select'}>{flexRender(header.column.columnDef.header, header.getContext())}</button>)}
    </div>
    <div className="grid-lab-scroll" ref={scrollRef} role="grid" aria-label="Тестовые треки" aria-rowcount={rows.length}>
      <div style={{ height: virtualizer.getTotalSize(), position: 'relative' }}>
        {virtualizer.getVirtualItems().map((virtualRow) => {
          const row = rows[virtualRow.index]
          return <div
            key={row.id}
            role="row"
            aria-rowindex={virtualRow.index + 1}
            data-index={virtualRow.index}
            ref={virtualizer.measureElement}
            data-testid="grid-row"
            data-id={row.id}
            className={`grid-lab-row${selection[row.id] ? ' is-selected' : ''}`}
            style={{ position: 'absolute', top: 0, left: 0, width: '100%', transform: `translateY(${virtualRow.start}px)` }}
            tabIndex={activeId === row.id ? 0 : -1}
            onFocus={() => { setActiveId(row.id); setActiveCell((cell) => ({ ...cell, id: row.id })) }}
            onKeyDown={(event) => {
              if (event.target !== event.currentTarget) return
              if (event.key === 'Enter') setEditing({ id: row.id, field: 'title' })
              if (event.key === ' ') { event.preventDefault(); row.toggleSelected() }
              if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
                event.preventDefault()
                const next = Math.max(0, Math.min(rows.length - 1, virtualRow.index + (event.key === 'ArrowDown' ? 1 : -1)))
                setActiveId(rows[next].id)
                setActiveCell((cell) => ({ ...cell, id: rows[next].id }))
                virtualizer.scrollToIndex(next)
                requestAnimationFrame(() => scrollRef.current?.querySelector<HTMLElement>(`[data-id="${rows[next].id}"]`)?.focus())
              }
            }}>
            {row.getVisibleCells().map((cell) => <div key={cell.id} role="gridcell" aria-selected={cell.column.id !== 'select' && activeCell.id === row.id && activeCell.field === cell.column.id} className={cell.column.id !== 'select' && activeCell.id === row.id && activeCell.field === cell.column.id ? 'is-active' : ''}>{flexRender(cell.column.columnDef.cell, cell.getContext())}</div>)}
          </div>
        })}
      </div>
    </div>
    <output aria-live="polite">{notice}</output>
  </section>
}
