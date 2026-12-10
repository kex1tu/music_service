import { useEffect, useMemo, useRef, useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Link, useBlocker, useSearchParams } from 'react-router'
import { auditApi, downloadsApi, libraryApi, type TrackTags } from '../../shared/api'
import { getRelocatedImportPaths, useDirectImportMutation } from '../downloader/hooks/useDownloaderQueries'
import { isTrackReadyForImport, normalizeStagedTrackPath } from '../downloader/utils/formatters'
import { EDIT_FIELDS, FIELD_LABELS, fieldDisplay, parseField, trackChanged, type EditField } from './model'

type Row = { track: TrackTags & { path: string }; staged: boolean }
const editableStaged = EDIT_FIELDS.filter((field) => field !== 'track_number' && field !== 'disc_number')
const safeRelative = (path: string) => !path.startsWith('/') && path.split('/').every((part) => part && part !== '.' && part !== '..') && !path.includes('\u0000')

function readTags(value: Record<string, unknown>): Row['track'] | null {
  if (typeof value.path !== 'string' || !safeRelative(value.path) || !value.path.toLowerCase().endsWith('.mp3')) return null
  const track: Row['track'] = { path: value.path }
  for (const key of EDIT_FIELDS) {
    const field = value[key]
    if (typeof field === 'string' || typeof field === 'number') Object.assign(track, { [key]: field })
  }
  return track
}

export function BackfillEditor() {
  const [params] = useSearchParams()
  const jobId = params.get('job') ?? ''
  return <Editor key={jobId} jobId={jobId}/>
}

function Editor({ jobId }: { jobId: string }) {
  const qc = useQueryClient()
  const importer = useDirectImportMutation()
  const [drafts, setDrafts] = useState<Record<string, Row['track']>>({})
  const [selected, setSelected] = useState<Record<string, boolean>>({})
  const [message, setMessage] = useState('')
  const [busy, setBusy] = useState(false)
  const busyRef = useRef(false)
  const validJob = Boolean(jobId && !jobId.includes('/') && !jobId.includes('\\') && safeRelative(jobId))
  const jobQuery = useQuery({ queryKey: ['downloads', jobId], queryFn: ({ signal }) => downloadsApi.getJob(jobId, signal), enabled: validJob, retry: false, refetchOnMount: 'always' })
  const job = jobQuery.data?.ok ? jobQuery.data.data : null
  const target = job?.target_album_path ?? ''
  const ready = Boolean(job?.is_backfill && !job.is_redownload && !job.cleanup_pending && target && safeRelative(target) && (job.status === 'READY' || job.status === 'PARTIAL_READY'))
  const stagedQuery = useQuery({ queryKey: ['downloads', jobId, 'tracks'], queryFn: ({ signal }) => downloadsApi.getJobTracks(jobId, signal), enabled: ready, retry: false, refetchOnMount: 'always' })
  const editorQuery = useQuery({ queryKey: ['backfill-editor', jobId, target], queryFn: ({ signal }) => auditApi.backfillEditor(target, jobId, signal), enabled: ready, retry: false, refetchOnMount: 'always' })
  const rows = useMemo((): Row[] => {
    if (!editorQuery.data?.ok || !stagedQuery.data?.ok || !ready || stagedQuery.data.data.target_album_path !== target || !stagedQuery.data.data.is_backfill ||
        editorQuery.data.data.source_dir !== target || !editorQuery.data.data.job_ids?.includes(jobId)) return []
    const staged = new Map((stagedQuery.data.data.tracks ?? []).filter((track) => isTrackReadyForImport(track) && track.converted_path).map((track) => [normalizeStagedTrackPath(track.converted_path, jobId, track.track_number), track]))
    const unique = new Set<string>()
    const result: Row[] = []
    for (const raw of editorQuery.data.data.tracks ?? []) {
      const track = readTags(raw)
      if (!track || unique.has(track.path)) continue
      const isStaged = track.path.startsWith(`tmp_downloads/${jobId}/converted/`) && track.path.split('/').length === 4
      if (isStaged) {
        const source = staged.get(track.path)
        if (!source || track.track_number !== source.track_number || track.disc_number !== source.disc_number) continue
      } else if (track.path.startsWith('tmp_downloads/') || track.path.startsWith('tmp/') || !track.path.startsWith(target + '/')) continue
      unique.add(track.path)
      result.push({ track, staged: isStaged })
    }
    return result
  }, [editorQuery.data, stagedQuery.data, ready, target, jobId])
  const selectedRows = rows.filter((row) => selected[row.track.path])
  const localChanges = selectedRows.filter((row) => !row.staged && drafts[row.track.path] && trackChanged(row.track, drafts[row.track.path]))
  const stagedSelection = selectedRows.filter((row) => row.staged).map((row) => drafts[row.track.path] ?? row.track)
  const dirty = Object.keys(drafts).length > 0
  const blocker = useBlocker(({ currentLocation, nextLocation }) =>
    (dirty || busyRef.current) && (currentLocation.pathname !== nextLocation.pathname || currentLocation.search !== nextLocation.search))
  useEffect(() => {
    if (blocker.state !== 'blocked') return
    if (!busyRef.current && window.confirm('Есть несохранённые изменения. Покинуть редактор?')) blocker.proceed()
    else blocker.reset()
  }, [blocker])
  useEffect(() => {
    const guard = (event: BeforeUnloadEvent) => {
      if (!dirty && !busyRef.current) return
      event.preventDefault()
      event.returnValue = ''
    }
    window.addEventListener('beforeunload', guard)
    return () => window.removeEventListener('beforeunload', guard)
  }, [dirty])

  const fetching = jobQuery.isFetching || stagedQuery.isFetching || editorQuery.isFetching
  // Keep the existing editor mounted during a refetch so open details, focus and drafts survive.
  // The refreshed identity must still match the active job and target before actions are enabled.
  const hasEditorData = ready && editorQuery.data?.ok === true && stagedQuery.data?.ok === true &&
    stagedQuery.data.data.is_backfill && stagedQuery.data.data.target_album_path === target &&
    editorQuery.data.data.source_dir === target && Boolean(editorQuery.data.data.job_ids?.includes(jobId))
  const available = Boolean(hasEditorData && !fetching)
  const relocated = getRelocatedImportPaths(qc, jobId)
  function edit(row: Row, field: EditField, value: string) {
    if (busyRef.current) return
    setDrafts((current) => ({ ...current, [row.track.path]: { ...(current[row.track.path] ?? row.track), [field]: parseField(field, value) } }))
  }
  async function refresh() {
    await Promise.all([
      qc.invalidateQueries({ queryKey: ['backfill-editor', jobId] }),
      qc.invalidateQueries({ queryKey: ['downloads', jobId] }),
      qc.invalidateQueries({ queryKey: ['queue'] }),
      qc.invalidateQueries({ queryKey: ['library'] }),
      qc.invalidateQueries({ queryKey: ['audit'] }),
    ])
  }
  async function saveLocal() {
    if (!available || busyRef.current || !localChanges.length) return
    const paths = localChanges.map((row) => row.track.path)
    if (!window.confirm(`Сохранить теги локальных файлов?\n${paths.join('\n')}`)) return
    busyRef.current = true
    setBusy(true)
    const saved = new Set<string>()
    const failures: string[] = []
    try {
      for (let i = 0; i < paths.length; i += 100) {
        const result = await libraryApi.save({ tracks: paths.slice(i, i + 100).map((path) => drafts[path]) })
        if (!result.ok) { failures.push(result.error.message); break }
        for (const item of result.data.track_results) {
          if (item.status === 'saved') saved.add(item.path)
          else failures.push(item.error ?? item.path)
        }
        if (!result.data.success && !failures.length) failures.push('Сохранение не подтверждено')
      }
      setDrafts((current) => Object.fromEntries(Object.entries(current).filter(([path]) => !saved.has(path))))
      setMessage(failures.length ? `Сохранено локальных: ${saved.size}; ошибки: ${failures.join('; ')}` : `Сохранено локальных: ${saved.size}`)
    } finally {
      await refresh()
      busyRef.current = false
      setBusy(false)
    }
  }
  async function importSelected(retryRelocated = false) {
    if (!available || busyRef.current || (!stagedSelection.length && !retryRelocated)) return
    const submitted = retryRelocated ? [] : stagedSelection
    const paths = retryRelocated ? relocated : submitted.map((track) => track.path)
    if (!paths.length || !window.confirm(`Подтвердить импорт в ${target}?\n${paths.join('\n')}`)) return
    busyRef.current = true
    setBusy(true)
    try {
      const result = await importer.mutateAsync({ jobId, targetAlbumPath: target, selected: submitted, retryRelocated })
      setMessage(result.ok ? (result.status === 'deleted' ? 'Импорт завершён. Задача очищена.' : `Импортировано: ${result.movedCount}. Задача сохранена для остальных дорожек.`) : `Импорт не завершён: ${result.message}. Проверьте обновлённый список.`)
      if (result.ok) {
        const paths = new Set(submitted.map((track) => track.path))
        setDrafts((current) => Object.fromEntries(Object.entries(current).filter(([path]) => !paths.has(path))))
        setSelected({})
      }
    } finally {
      await refresh()
      busyRef.current = false
      setBusy(false)
    }
  }
  return <section className="library-page" aria-labelledby="backfill-editor-title">
    <header className="library-heading"><div><p className="library-kicker">Дозагрузка</p><h1 id="backfill-editor-title">Редактор полного релиза</h1></div><Link to={`/downloads?job=${encodeURIComponent(jobId)}`}>К задаче</Link></header>
    {target && <p>{target}</p>}
    {!validJob && <p role="alert">Некорректная задача дозагрузки.</p>}
    {jobQuery.data && !jobQuery.data.ok && <p role="alert">Задача недоступна: {jobQuery.data.error.message}</p>}
    {job && !ready && <p role="status">Редактирование доступно после завершения дозагрузки (READY или PARTIAL_READY).</p>}
    {fetching && <p role="status">Загружаем актуальные дорожки…</p>}
    {editorQuery.data && !editorQuery.data.ok && <p role="alert">{editorQuery.data.error.message}</p>}
    {stagedQuery.data && !stagedQuery.data.ok && <p role="alert">{stagedQuery.data.error.message}</p>}
    {hasEditorData && <>
      <p>Локальные файлы сохраняются отдельно. Импорт переносит только явно выбранные скачанные дорожки, их позиции не редактируются.</p>
      <fieldset disabled={busy || !available}><legend>Дорожки релиза</legend>
        {rows.map((row) => {
          const track = drafts[row.track.path] ?? row.track
          const label = `${row.staged ? 'Скачан' : 'В медиатеке'} · ${row.track.disc_number ?? 1}.${row.track.track_number ?? 0} · ${row.track.path}`
          return <details key={row.track.path} className="tag-side-panel">
            <summary>{label}</summary>
            <label className="tag-checkbox"><input type="checkbox" checked={Boolean(selected[row.track.path])} onChange={(event) => setSelected((current) => ({ ...current, [row.track.path]: event.target.checked }))}/> Выбрать {row.track.path}</label>
            <div className="tag-inspector-fields">{(row.staged ? editableStaged : EDIT_FIELDS).map((field) => <label key={field}>{FIELD_LABELS[field]}<input value={fieldDisplay(track[field])} onChange={(event) => edit(row, field, event.target.value)}/></label>)}</div>
            <button type="button" disabled={!drafts[row.track.path]} onClick={() => setDrafts((current) => Object.fromEntries(Object.entries(current).filter(([path]) => path !== row.track.path)))}>Отменить правки дорожки</button>
          </details>
        })}
      </fieldset>
      {!rows.length && <p>Нет подтверждённых дорожек для редактирования.</p>}
      <div className="tag-save-bar">
        <button type="button" disabled={busy || !available || !localChanges.length} onClick={() => void saveLocal()}>Сохранить выбранные локальные ({localChanges.length})</button>
        <button type="button" disabled={busy || !available || !stagedSelection.length} onClick={() => void importSelected()}>Импортировать выбранные скачанные ({stagedSelection.length})</button>
        {!!relocated.length && <button type="button" disabled={busy || !available} onClick={() => void importSelected(true)}>Повторить ранее перенесённые с ошибкой ({relocated.length})</button>}
        <button type="button" disabled={busy || !available || !dirty} onClick={() => setDrafts({})}>Отменить все черновики</button>
        <button type="button" disabled={busy || fetching} onClick={() => void refresh()}>Обновить</button>
      </div>
    </>}
    {message && <p role="status" className="library-message">{message}</p>}
  </section>
}
