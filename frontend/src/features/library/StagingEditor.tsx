import { useEffect, useRef, useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Link, useBlocker, useSearchParams } from 'react-router'
import { downloadsApi, type TrackTags } from '../../shared/api'
import { CoverPanel, type CoverChoice } from './CoverPanel'
import { cleanTrackMetadata, FIELD_LABELS, fieldDisplay, parseField, type EditField } from './model'
import { TagInspectorFields } from './TagInspectorFields'
import { CatalogPanel } from './CatalogPanel'
import { canEditStaging, readStagedJob, stagedPath, validJobId, type StagedJob, type StagedRow } from './stagingModel'
import { useConfirm } from '../../shared/ui/ConfirmProvider'

type Draft = { row: StagedRow; tags: TrackTags }
type GroupDefaults = { label: string; album: string | undefined; album_artist: string | undefined }
type StoredImportFailure = { message: string; paths: string[] }
const urlForJob = (id: string) => '/library/backfill?job=' + encodeURIComponent(id)
const failureKey = (jobId: string) => 'staging-import-failure:' + jobId

function readImportFailure(jobId: string): StoredImportFailure | null {
  if (!validJobId(jobId)) return null
  try {
    const raw = window.sessionStorage.getItem(failureKey(jobId))
    if (!raw) return null
    const parsed: unknown = JSON.parse(raw)
    if (parsed && typeof parsed === 'object' && 'message' in parsed && 'paths' in parsed &&
      typeof parsed.message === 'string' && Array.isArray(parsed.paths) &&
      parsed.paths.every((path: unknown) => typeof path === 'string')) return parsed as StoredImportFailure
  } catch { /* Session storage may be unavailable; the live error remains visible. */ }
  return null
}

export function StagingEditor() {
  const [params] = useSearchParams()
  const all = params.get('all') === '1'
  const job = params.get('job') ?? ''
  return <Editor key={all ? 'all' : 'job:' + job} all={all} jobId={job}/>
}

function Editor({ all, jobId }: { all: boolean; jobId: string }) {
  const qc = useQueryClient()
  const confirm = useConfirm()
  const [drafts, setDrafts] = useState<Record<string, Draft>>({})
  const [defaults, setDefaults] = useState<Record<string, GroupDefaults>>({})
  const [chosen, setChosen] = useState<Record<string, string>>({})
  const [covers, setCovers] = useState<Record<string, CoverChoice | null>>({})
  const [blocked, setBlocked] = useState<Record<string, string>>({})
  const [message, setMessage] = useState('')
  const [storedFailure, setStoredFailure] = useState<StoredImportFailure | null>(() => all ? null : readImportFailure(jobId))
  const [busy, setBusy] = useState(false)
  const [activeTabs, setActiveTabs] = useState<Record<string, 'tags' | 'cover'>>({})
  const [catalogGroup, setCatalogGroup] = useState<string | null>(null)
  const [cellEdit, setCellEdit] = useState<{ path: string; field: EditField; value: string } | null>(null)
  const cancelCellBlurRef = useRef(false)
  const busyRef = useRef(false)
  const valid = all || validJobId(jobId)
  const query = useQuery({
    queryKey: ['staging-editor', all ? 'all' : 'job', jobId], enabled: valid, retry: false, refetchOnMount: 'always',
    queryFn: async ({ signal }) => {
      let ids = [jobId]
      if (all) {
        const jobs = await downloadsApi.listJobs(signal)
        if (!jobs.ok) throw new Error(jobs.error.message)
        ids = [...new Set(jobs.data.filter(canEditStaging).map((job) => job.id))]
      }
      const results: StagedJob[] = []
      const errors: string[] = []
      for (const id of ids) {
        try {
          if (!validJobId(id)) throw new Error('Некорректный идентификатор')
          results.push(await readStagedJob(id, signal))
        } catch (error) {
          if (signal.aborted) throw error
          errors.push(id + ': ' + (error instanceof Error ? error.message : String(error)))
        }
      }
      return { results, errors }
    },
  })
  const jobs = query.data?.results ?? []
  const rows = jobs.flatMap((job) => job.rows)
  useEffect(() => {
    if (all || !query.data || !storedFailure) return
    const currentPaths = new Set(query.data.results.flatMap((job) => job.rows.map((row) => row.path)))
    if (storedFailure.paths.some((path) => currentPaths.has(path))) return
    setStoredFailure(null)
    try { window.sessionStorage.removeItem(failureKey(jobId)) } catch { /* Storage is optional. */ }
  }, [all, jobId, query.data, storedFailure])
  const groups = new Map<string, StagedRow[]>()
  for (const row of rows) groups.set(row.group, [...(groups.get(row.group) ?? []), row])
  // Match legacy release grouping: one spelling of album/album artist per
  // group, while single tracks retain individual album titles. Remember the
  // initial spelling when the first row is removed by a partial import.
  useEffect(() => {
    const data = query.data
    if (!data) return
    setDefaults((current) => {
      const next = { ...current }
      for (const { rows } of data.results) for (const row of rows) {
        next[row.group] ??= { label: row.label, album: row.tags.album, album_artist: row.tags.album_artist }
      }
      return next
    })
  }, [query.data])
  const isStale = (row: StagedRow) => Boolean(drafts[row.path] && drafts[row.path].row.identity !== row.identity)
  const selected = rows.filter((row) => chosen[row.path] === row.identity && !blocked[row.jobId] && !isStale(row))
  const dirty = Object.keys(drafts).length > 0 || Object.values(covers).some(Boolean)
  const blocker = useBlocker(({ currentLocation, nextLocation }) =>
    (dirty || busyRef.current) && (currentLocation.pathname !== nextLocation.pathname || currentLocation.search !== nextLocation.search))
  const blockerRef = useRef(blocker)
  blockerRef.current = blocker
  const blockerState = blocker.state
  useEffect(() => {
    if (blockerState !== 'blocked') return
    if (busyRef.current) { blockerRef.current.reset?.(); return }
    let cancelled = false
    void confirm({
      title: 'Несохранённые изменения',
      message: 'Есть несохранённые изменения. Покинуть редактор и отказаться от них?',
      confirmLabel: 'Покинуть', cancelLabel: 'Остаться', destructive: true,
    }).then((accepted) => {
      if (cancelled) return
      if (accepted) blockerRef.current.proceed?.()
      else blockerRef.current.reset?.()
    })
    return () => { cancelled = true }
  }, [blockerState, confirm])
  useEffect(() => {
    const guard = (event: BeforeUnloadEvent) => {
      if (!dirty && !busyRef.current) return
      event.preventDefault()
      event.returnValue = ''
    }
    window.addEventListener('beforeunload', guard)
    return () => window.removeEventListener('beforeunload', guard)
  }, [dirty])
  const available = valid && Boolean(query.data) && !query.isFetching && !query.isError && !busy
  function defaultTags(row: StagedRow): TrackTags {
    const first = defaults[row.group] ?? groups.get(row.group)?.[0]?.tags ?? row.tags
    return { ...row.tags, album: row.single ? row.tags.album : first.album, album_artist: first.album_artist }
  }
  const tagsFor = (row: StagedRow) => drafts[row.path]?.tags ?? defaultTags(row)
  function edit(items: StagedRow[], field: EditField, input: string) {
    if (!available || busyRef.current) return
    setDrafts((current) => {
      const next = { ...current }
      for (const row of items) {
        if (blocked[row.jobId] || (current[row.path] && current[row.path].row.identity !== row.identity)) continue
        next[row.path] = { row, tags: { ...(current[row.path]?.tags ?? defaultTags(row)), [field]: parseField(field, input) } }
      }
      return next
    })
  }
  function finishCellEdit(save: boolean) {
    if (save && cellEdit) {
      const row = rows.find((item) => item.path === cellEdit.path)
      if (row) edit([row], cellEdit.field, cellEdit.value)
    }
    setCellEdit(null)
  }
  function select(items: StagedRow[], checked: boolean) {
    setChosen((current) => {
      const next = { ...current }
      for (const row of items) {
        if (checked && !blocked[row.jobId] && !isStale(row)) next[row.path] = row.identity
        else delete next[row.path]
      }
      return next
    })
  }
  async function refresh() {
    await Promise.all(['staging-editor', 'queue', 'downloads', 'library', 'audit'].map((key) => qc.invalidateQueries({ queryKey: [key] })))
  }
  async function importRows(items: StagedRow[]) {
    if (!available || busyRef.current || !items.length) return
    if (!await confirm({
      title: 'Перенести дорожки в медиатеку?',
      message: items.map((row) => row.path).join('\n'),
      confirmLabel: 'Перенести', cancelLabel: 'Отмена',
    })) return
    busyRef.current = true
    setBusy(true)
    const saved = new Set<string>()
    const failed: string[] = []
    const uncertain: Record<string, string> = {}
    const submitted = items.map((row) => ({ row, tags: { ...tagsFor(row), path: row.path } }))
    setDrafts((current) => ({ ...current, ...Object.fromEntries(submitted.map((draft) => [draft.row.path, draft])) }))
    try {
      for (const id of new Set(items.map((row) => row.jobId))) {
        const batch = submitted.filter(({ row }) => row.jobId === id)
        try {
          const fresh = await readStagedJob(id)
          if (fresh.job.is_backfill || batch.some(({ row }) => !fresh.rows.some((actual) => actual.path === row.path && actual.identity === row.identity))) {
            failed.push(id + ': состав задачи изменился; обновите редактор')
            continue
          }
          let complete = true
          for (const group of new Set(batch.map(({ row }) => row.group))) {
            const members = batch.filter(({ row }) => row.group === group)
            const cover = covers[group]
            const result = await downloadsApi.batchSaveTags({
              source_dir: 'tmp_downloads/' + id + '/converted', reorganize: true,
              tracks: members.map(({ tags }) => tags),
              ...(cover?.base64 ? { cover_base64: cover.base64 } : {}),
              ...(cover?.url ? { cover_url: cover.url } : {}),
            })
            if (!result.ok) {
              uncertain[id] = 'Ответ импорта не подтверждён: ' + result.error.message
              failed.push(id + ': ' + uncertain[id])
              complete = false
              break
            }
            const outcomes = result.data.track_results ?? []
            for (const { row } of members) {
              const matches = outcomes.filter((outcome) => stagedPath(id, outcome.source_path) === row.path)
              if (matches.length === 1 && matches[0].status === 'moved') saved.add(row.path)
              else {
                complete = false
                failed.push(row.path + ': ' + (matches[0]?.error || matches[0]?.status || 'нет подтверждения'))
                if (matches.length !== 1 || matches[0].destination_path || matches[0].status === 'tag_error' || matches[0].status === 'index_error') {
                  uncertain[id] = 'Часть файлов могла быть перемещена. Проверьте медиатеку; автоматический повтор заблокирован.'
                }
              }
            }
            if (!result.data.success || outcomes.length !== members.length) {
              complete = false
              if (outcomes.length !== members.length) uncertain[id] = 'Неполный или неоднозначный ответ импорта.'
              if (result.data.error) failed.push(result.data.error)
              else if (members.every(({ row }) => saved.has(row.path))) {
                uncertain[id] = 'Сервер не подтвердил завершение.'
                failed.push(id + ': ' + uncertain[id])
              }
            }
            if (uncertain[id]) break
          }
          // Cleanup is never requested for a partial or uncertain batch. The server
          // independently checks remaining staging files even for a complete selection.
          if (complete && !uncertain[id] && fresh.rows.every((row) => saved.has(row.path))) {
            const result = await downloadsApi.finishImport(id)
            if (!result.ok) failed.push(id + ': ' + result.error.message)
            else if (result.data.status !== 'deleted') failed.push(id + ': остались файлы в staging, задача сохранена')
          }
        } catch (error) {
          failed.push(id + ': ' + (error instanceof Error ? error.message : String(error)))
        }
      }
    } finally {
      setBlocked((current) => ({ ...current, ...uncertain }))
      setDrafts((current) => Object.fromEntries(Object.entries(current).filter(([path]) => !saved.has(path))))
      setChosen((current) => Object.fromEntries(Object.entries(current).filter(([path]) => !saved.has(path))))
      setCovers((current) => Object.fromEntries(Object.entries(current).filter(([group]) => rows.some((row) => row.group === group && !saved.has(row.path)))))
      const nextMessage = 'Импортировано: ' + saved.size + (failed.length ? '. Не завершено: ' + failed.join('; ') : '')
      setMessage(nextMessage)
      if (!all) {
        const pendingPaths = failed.length
          ? submitted.filter(({ row }) => !saved.has(row.path)).map(({ row }) => row.path)
          : (storedFailure?.paths ?? []).filter((path) => !saved.has(path))
        const failure = pendingPaths.length
          ? failed.length ? { message: nextMessage, paths: pendingPaths } : storedFailure
          : null
        setStoredFailure(failure)
        try {
          if (failure) window.sessionStorage.setItem(failureKey(jobId), JSON.stringify(failure))
          else window.sessionStorage.removeItem(failureKey(jobId))
        } catch { /* Storage is optional. */ }
      }
      try { await refresh() } finally { busyRef.current = false; setBusy(false) }
    }
  }
  return <section className="library-page staging-editor" aria-labelledby="staging-title">
    <header className="library-heading"><div><p className="library-kicker">Загрузки</p><h1 id="staging-title">Редактор скачанных релизов</h1></div><Link to={all ? '/downloads' : '/downloads?job=' + encodeURIComponent(jobId)}>К очереди</Link></header>
    {!valid && <p role="alert">Некорректная задача.</p>}
    {query.isFetching && <p role="status">Загружаем актуальные дорожки…</p>}
    {query.isError && <p role="alert">{query.error.message}</p>}
    {query.data?.errors.map((error) => <p role="alert" key={error}>{error}</p>)}
    {jobs.filter(({ job }) => job.is_backfill).map(({ job }) => <p key={job.id}>Дозагрузка: <Link to={urlForJob(job.id)}>{job.album_title || job.id} — открыть редактор полного релиза</Link></p>)}
    {query.data && !rows.length && <p>Нет готовых обычных дорожек.</p>}
    <div className="staging-toolbar"><div><strong>{rows.length} дорожек</strong><span> · выбрано {selected.length}</span></div><div className="staging-toolbar-actions"><button type="button" disabled={!available || !rows.length} onClick={() => select(rows, true)}>Выбрать всё</button><button type="button" disabled={busy || query.isFetching} onClick={() => void refresh()}>Обновить</button><button type="button" className="tag-save-primary" disabled={!available || !selected.length} onClick={() => void importRows(selected)}>Импортировать выбранные ({selected.length})</button></div></div>
    {[...groups.entries()].map(([key, group]) => {
      const eligible = group.filter((row) => !blocked[row.jobId] && !isStale(row))
      const picked = selected.filter((row) => row.group === key)
      const inspected = picked.length ? picked : eligible
      const inspectedTags = inspected.map(tagsFor)
      const tab = activeTabs[key] ?? 'tags'
      return <section key={key} className="staging-release" aria-label={defaults[key]?.label ?? group[0].label}>
        <div className="staging-release-head"><div><p className="library-kicker">Релиз · {group.length} дорожек</p><h2>{defaults[key]?.label ?? group[0].label}</h2></div><div className="staging-release-actions"><button type="button" disabled={!available || !eligible.length} onClick={() => setCatalogGroup(key)}>Базы · сверить релиз</button><button type="button" disabled={!available || !eligible.length} onClick={() => { setDrafts((current) => { const next = { ...current }; for (const row of inspected) next[row.path] = { row, tags: cleanTrackMetadata(current[row.path]?.tags ?? defaultTags(row)) }; return next }); if (!picked.length) select(eligible, true) }}>Очистка</button><label className="staging-select"><input type="checkbox" disabled={!available || !eligible.length} checked={eligible.length > 0 && eligible.every((row) => chosen[row.path] === row.identity)} onChange={(event) => select(eligible, event.target.checked)}/> Выбрать релиз</label></div></div>
        <div className="staging-workspace">
          <div className="staging-inspector"><div className="staging-inspector-head"><strong>Инспектор тегов</strong><span>{picked.length ? `Выбрано ${picked.length}` : `Весь релиз · ${group.length} дорожек`}</span></div>
            <div className="staging-tabs" aria-label="Разделы редактора"><button type="button" aria-pressed={tab === 'tags'} onClick={() => setActiveTabs((current) => ({ ...current, [key]: 'tags' }))}>Правка</button><button type="button" aria-pressed={tab === 'cover'} onClick={() => setActiveTabs((current) => ({ ...current, [key]: 'cover' }))}>Обложка</button></div>
            {tab === 'tags' && <div className="staging-inspector-body"><TagInspectorFields tracks={inspectedTags} disabled={!available} onChange={(field, value) => { edit(inspected, field, value); if (!picked.length) select(eligible, true) }}/><button type="button" disabled={busy || !inspected.some((row) => drafts[row.path])} onClick={() => setDrafts((current) => Object.fromEntries(Object.entries(current).filter(([path]) => !inspected.some((row) => row.path === path))))}>Отменить правки {inspected.length === 1 ? 'дорожки' : 'выбранных'}</button></div>}
            {tab === 'cover' && <div className="staging-inspector-body"><CoverPanel staged track={tagsFor(group[0])} selectedCount={picked.length || group.length} cover={covers[key] ?? null} onChoose={(cover) => { if (!busyRef.current) { setCovers((current) => ({ ...current, [key]: cover })); if (cover && !picked.length) select(eligible, true) } }}/></div>}
          </div>
          <div className="staging-table" role="grid" aria-label={`Теги дорожек: ${defaults[key]?.label ?? group[0].label}`} aria-rowcount={group.length}>
            <div className="staging-table-head" role="row"><span>Выбор</span><span>№</span><span>Название</span><span>Исполнитель</span><span>Альбом</span><span>Год</span><span>Жанр</span><span>Время</span></div>
            {group.map((row, index) => { const tags = tagsFor(row); const selectedRow = chosen[row.path] === row.identity; const stale = isStale(row); return <div key={row.path} className={`staging-table-row${selectedRow ? ' is-selected' : ''}`} role="row">
              <span role="gridcell"><input type="checkbox" disabled={!available || Boolean(blocked[row.jobId]) || stale} checked={selectedRow} onChange={(event) => select([row], event.target.checked)} aria-label={'Выбрать ' + row.tags.title}/></span>
              <span role="gridcell" className="tag-metric">{tags.track_number ?? index + 1}</span>
              <span role="gridcell">{cellEdit?.path === row.path && cellEdit.field === 'title' ? <input autoFocus aria-label={`Правка Название ${row.tags.title}`} value={cellEdit.value} onChange={(event) => setCellEdit({ ...cellEdit, value: event.target.value })} onBlur={() => { if (!cancelCellBlurRef.current) finishCellEdit(true); cancelCellBlurRef.current = false }} onKeyDown={(event) => { if (event.key === 'Enter') finishCellEdit(true); if (event.key === 'Escape') { cancelCellBlurRef.current = true; finishCellEdit(false) } }}/> : <button type="button" className={`staging-table-title${tags.title !== defaultTags(row).title ? ' is-draft-change' : ''}`} disabled={!available || Boolean(blocked[row.jobId]) || stale} onClick={() => { if (selectedRow) setCellEdit({ path: row.path, field: 'title', value: fieldDisplay(tags.title) }); else { setChosen((current) => { const next = { ...current }; for (const member of group) delete next[member.path]; next[row.path] = row.identity; return next }); setActiveTabs((current) => ({ ...current, [key]: 'tags' })) } }}>{tags.title || row.tags.title}</button>}{stale && <><small role="alert">Дорожка изменилась. Отмените старый черновик перед повторным выбором.</small><button type="button" className="staging-stale-reset" onClick={() => setDrafts((current) => Object.fromEntries(Object.entries(current).filter(([path]) => path !== row.path)))}>Отменить старый черновик</button></>}</span>
              <span role="gridcell">{cellEdit?.path === row.path && cellEdit.field === 'artist' ? <input autoFocus aria-label={`Правка Исполнитель ${row.tags.title}`} value={cellEdit.value} onChange={(event) => setCellEdit({ ...cellEdit, value: event.target.value })} onBlur={() => { if (!cancelCellBlurRef.current) finishCellEdit(true); cancelCellBlurRef.current = false }} onKeyDown={(event) => { if (event.key === 'Enter') finishCellEdit(true); if (event.key === 'Escape') { cancelCellBlurRef.current = true; finishCellEdit(false) } }}/> : <button type="button" className={`staging-table-title${fieldDisplay(tags.artist) !== fieldDisplay(defaultTags(row).artist) ? ' is-draft-change' : ''}`} disabled={!selectedRow || !available} onClick={() => setCellEdit({ path: row.path, field: 'artist', value: fieldDisplay(tags.artist) })}>{fieldDisplay(tags.artist) || '—'}</button>}</span>
              <span role="gridcell" className={fieldDisplay(tags.album) !== fieldDisplay(defaultTags(row).album) ? 'is-draft-change' : ''}>{tags.album || '—'}</span>
              <span role="gridcell" className={tags.year !== defaultTags(row).year ? 'is-draft-change' : ''}>{tags.year || '—'}</span><span role="gridcell">{cellEdit?.path === row.path && cellEdit.field === 'genre' ? <input autoFocus aria-label={`Правка ${FIELD_LABELS.genre} ${row.tags.title}`} value={cellEdit.value} onChange={(event) => setCellEdit({ ...cellEdit, value: event.target.value })} onBlur={() => { if (!cancelCellBlurRef.current) finishCellEdit(true); cancelCellBlurRef.current = false }} onKeyDown={(event) => { if (event.key === 'Enter') finishCellEdit(true); if (event.key === 'Escape') { cancelCellBlurRef.current = true; finishCellEdit(false) } }}/> : <button type="button" className={`staging-table-title${fieldDisplay(tags.genre) !== fieldDisplay(defaultTags(row).genre) ? ' is-draft-change' : ''}`} disabled={!selectedRow || !available} onClick={() => setCellEdit({ path: row.path, field: 'genre', value: fieldDisplay(tags.genre) })}>{fieldDisplay(tags.genre) || '—'}</button>}</span>
              <span role="gridcell" className="tag-metric">{tags.duration ? `${Math.floor(tags.duration / 60)}:${String(Math.floor(tags.duration % 60)).padStart(2, '0')}` : '—'}</span>
            </div> })}
          </div>
        </div>
        <div className="staging-release-foot"><span>Выбрано для импорта: {picked.length} из {group.length}</span><button type="button" disabled={!available || !picked.length} onClick={() => void importRows(picked)}>Импортировать выбранные в релизе ({picked.length})</button></div>
        {catalogGroup === key && <CatalogPanel tracks={eligible.map(tagsFor)} applyBlocked={false} onClose={() => setCatalogGroup(null)} onApply={(updates) => { setDrafts((current) => { const next = { ...current }; for (const row of eligible) { const patch = updates[row.path]; if (patch) next[row.path] = { row, tags: { ...(current[row.path]?.tags ?? defaultTags(row)), ...patch } } } return next }); select(eligible.filter((row) => Boolean(updates[row.path])), true); setCatalogGroup(null) }}/>}
      </section>
    })}
    {Object.entries(blocked).map(([id, reason]) => <p role="alert" key={id}>{id}: {reason}</p>)}
    {Object.values(drafts).filter(({ row }) => !rows.some((actual) => actual.path === row.path)).map(({ row, tags }) => <details key={row.path} className="tag-side-panel"><summary>Неподтверждённый черновик: {row.path}</summary><pre style={{ whiteSpace: 'pre-wrap', overflowWrap: 'anywhere' }}>{JSON.stringify(tags, null, 2)}</pre></details>)}
    {(message || storedFailure?.message) && <p role="status" className="library-message">{message || storedFailure?.message}</p>}
  </section>
}
