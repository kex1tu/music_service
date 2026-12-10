import { useEffect, useMemo, useState } from 'react'
import { Link, useBlocker, useSearchParams } from 'react-router'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { auditApi, downloadsApi, libraryApi, type TrackTags } from '../../shared/api'
import { useDirectImportMutation } from '../downloader/hooks/useDownloaderQueries'
import { isTrackReadyForImport, trackChanged } from '../downloader/utils/stagingModel'
import { normalizeStagedTrackPath } from '../downloader/utils/formatters'
import { EDIT_FIELDS, FIELD_LABELS, editableStaged, fieldDisplay, parseField, type EditField } from './model'

type Track = TrackTags & { path: string }
type Draft = Partial<Pick<TrackTags, EditField>>
type Row = { track: Track; staged: boolean; identity: string }
type RecoveryState = { version: 1; identities: string[]; drafts: Record<string, Draft> }

const RECOVERY_PREFIX = 'music-service:backfill-recovery:v1:'
const AUDIO_IDENTITY = /^audio-sha256-v1:[0-9a-f]{64}$/

function isAudioIdentity(value: unknown): value is string {
  return typeof value === 'string' && AUDIO_IDENTITY.test(value)
}

function emptyRecoveryState(): RecoveryState {
  return { version: 1, identities: [], drafts: {} }
}

function readRecoveryState(jobId: string): RecoveryState {
  if (typeof window === 'undefined' || !jobId) return emptyRecoveryState()
  try {
    const raw = window.localStorage.getItem(RECOVERY_PREFIX + jobId)
    if (!raw) return emptyRecoveryState()
    const parsed = JSON.parse(raw) as Record<string, unknown>
    const identities = Array.isArray(parsed.identities) ? parsed.identities.filter(isAudioIdentity) : []
    const rawDrafts = parsed.drafts && typeof parsed.drafts === 'object' && !Array.isArray(parsed.drafts)
      ? parsed.drafts as Record<string, unknown>
      : {}
    const drafts: Record<string, Draft> = {}
    for (const [identity, value] of Object.entries(rawDrafts)) {
      if (!isAudioIdentity(identity) || !value || typeof value !== 'object' || Array.isArray(value)) continue
      const draft: Draft = {}
      for (const field of EDIT_FIELDS) {
        const fieldValue = (value as Record<string, unknown>)[field]
        if (typeof fieldValue === 'string' || typeof fieldValue === 'number') {
          ;(draft as Record<string, unknown>)[field] = fieldValue
        }
      }
      if (Object.keys(draft).length) drafts[identity] = draft
    }
    return { version: 1, identities: [...new Set(identities)], drafts }
  } catch {
    return emptyRecoveryState()
  }
}

function writeRecoveryState(jobId: string, state: RecoveryState): boolean {
  if (typeof window === 'undefined' || !jobId) return false
  try {
    if (!state.identities.length && !Object.keys(state.drafts).length) {
      window.localStorage.removeItem(RECOVERY_PREFIX + jobId)
    } else {
      window.localStorage.setItem(RECOVERY_PREFIX + jobId, JSON.stringify(state))
    }
    return true
  } catch {
    return false
  }
}

function safeRelative(value: string): boolean {
  return Boolean(value) && !value.startsWith('/') && !value.includes('\\') &&
    value.split('/').every((part) => part !== '' && part !== '.' && part !== '..')
}

function readTags(value: unknown): { track: Track; identity: string } | null {
  if (!value || typeof value !== 'object') return null
  const record = value as Record<string, unknown>
  if (typeof record.path !== 'string') return null
  const track = { path: record.path } as Track
  for (const field of EDIT_FIELDS) {
    const fieldValue = record[field]
    if (typeof fieldValue === 'string' || typeof fieldValue === 'number') {
      ;(track as Record<string, unknown>)[field] = fieldValue
    }
  }
  return { track, identity: isAudioIdentity(record.audio_identity) ? record.audio_identity : '' }
}

function withDraft(row: Row, drafts: Record<string, Draft>): Track {
  return { ...row.track, ...(row.identity ? drafts[row.identity] ?? {} : {}), path: row.track.path }
}

export function BackfillEditor() {
  const [searchParams] = useSearchParams()
  const jobId = searchParams.get('job') ?? ''
  const queryClient = useQueryClient()
  const [selected, setSelected] = useState<Record<string, boolean>>({})
  const [recovery, setRecovery] = useState<RecoveryState>(() => readRecoveryState(jobId))
  const [message, setMessage] = useState('')
  const [storageError, setStorageError] = useState('')
  const [busy, setBusy] = useState<'local' | 'import' | 'finish' | null>(null)

  const validJob = Boolean(jobId) && safeRelative(jobId) && !jobId.includes('/')
  const jobQuery = useQuery({
    queryKey: ['download-job', jobId],
    queryFn: () => downloadsApi.getJob(jobId),
    enabled: validJob,
    retry: false,
  })
  const job = jobQuery.data?.ok ? jobQuery.data.data : null
  const ready = Boolean(job && ['READY', 'PARTIAL_READY'].includes(job.status))
  const target = searchParams.get('path') ?? job?.target_album_path ?? ''
  const validTarget = safeRelative(target)
  const stagedQuery = useQuery({
    queryKey: ['download-job-tracks', jobId],
    queryFn: () => downloadsApi.getJobTracks(jobId),
    enabled: validJob,
    retry: false,
  })
  const editorQuery = useQuery({
    queryKey: ['backfill-editor', jobId, target],
    queryFn: () => auditApi.backfillEditor(target, jobId),
    enabled: validJob && ready && validTarget,
    retry: false,
  })
  const importer = useDirectImportMutation()
  const available = Boolean(ready && validTarget && editorQuery.data?.ok && stagedQuery.data?.ok)
  const fetching = jobQuery.isLoading || stagedQuery.isLoading || editorQuery.isLoading
  const stagedTracks = stagedQuery.data?.ok ? stagedQuery.data.data.tracks ?? [] : []

  const rows = useMemo(() => {
    if (!editorQuery.data?.ok) return []
    const stagedPaths = new Map(
      stagedTracks.filter(isTrackReadyForImport).map((track) => [
        normalizeStagedTrackPath(track.converted_path, jobId, track.track_number),
        track,
      ]),
    )
    const seen = new Set<string>()
    const result: Row[] = []
    for (const raw of editorQuery.data.data.tracks ?? []) {
      const parsed = readTags(raw)
      if (!parsed || seen.has(parsed.track.path)) continue
      const staged = parsed.track.path.startsWith(`tmp_downloads/${jobId}/`)
      if (staged && !stagedPaths.has(parsed.track.path)) continue
      seen.add(parsed.track.path)
      result.push({ ...parsed, staged })
    }
    return result
  }, [editorQuery.data, stagedTracks, jobId])

  const identityCounts = useMemo(() => {
    const counts = new Map<string, number>()
    for (const row of rows) {
      if (row.identity) counts.set(row.identity, (counts.get(row.identity) ?? 0) + 1)
    }
    return counts
  }, [rows])
  const rowsByIdentity = useMemo(() => {
    const grouped = new Map<string, Row[]>()
    for (const row of rows) {
      if (!row.identity) continue
      grouped.set(row.identity, [...(grouped.get(row.identity) ?? []), row])
    }
    return grouped
  }, [rows])
  const hasSafeIdentity = (row: Row) => Boolean(row.identity) && identityCounts.get(row.identity) === 1

  const selectedRows = rows.filter((row) => selected[row.track.path])
  const localChanges = selectedRows.filter((row) =>
    !row.staged && hasSafeIdentity(row) && Boolean(recovery.drafts[row.identity]) &&
    trackChanged(row.track, withDraft(row, recovery.drafts)),
  )
  const pendingLocalChanges = rows.filter((row) =>
    !row.staged && hasSafeIdentity(row) && Boolean(recovery.drafts[row.identity]) &&
    trackChanged(row.track, withDraft(row, recovery.drafts)),
  )
  const selectedStagedRows = selectedRows.filter((row) => row.staged && hasSafeIdentity(row))
  const stagedSelection = selectedStagedRows.map((row) => withDraft(row, recovery.drafts))
  const identityBlockedStagedCount = rows.filter((row) => row.staged && !hasSafeIdentity(row)).length
  const recoveryIssues = recovery.identities.filter((identity) => (rowsByIdentity.get(identity)?.length ?? 0) !== 1)
  const expectedTrackCount = job?.tracks?.length ?? 0
  const untrackedCount = expectedTrackCount > 0 ? Math.max(0, expectedTrackCount - recovery.identities.length) : 0
  const allManifestRelocated = recovery.identities.length > 0 && recovery.identities.every((identity) => {
    const matches = rowsByIdentity.get(identity) ?? []
    return matches.length === 1 && !matches[0].staged
  })
  const stagedReadyCount = stagedTracks.filter(isTrackReadyForImport).length
  const canFinish = available && ready && allManifestRelocated && recoveryIssues.length === 0 &&
    untrackedCount === 0 && stagedReadyCount === 0 && !rows.some((row) => row.staged) &&
    identityBlockedStagedCount === 0 && pendingLocalChanges.length === 0
  const dirty = Object.keys(recovery.drafts).length > 0
  const blocker = useBlocker(dirty)

  useEffect(() => {
    if (!available) return
    const additions = rows.filter((row) => row.staged && hasSafeIdentity(row)).map((row) => row.identity)
    if (!additions.length) return
    setRecovery((current) => {
      const identities = [...new Set([...current.identities, ...additions])]
      return identities.length === current.identities.length ? current : { ...current, identities }
    })
  }, [available, rows, identityCounts])

  useEffect(() => {
    if (!available) return
    setRecovery((current) => {
      const drafts = { ...current.drafts }
      let changed = false
      for (const [identity, draft] of Object.entries(drafts)) {
        const matches = rowsByIdentity.get(identity) ?? []
        if (matches.length !== 1) continue
        const currentTrack = matches[0].track
        if (!trackChanged(currentTrack, { ...currentTrack, ...draft, path: currentTrack.path })) {
          delete drafts[identity]
          changed = true
        }
      }
      return changed ? { ...current, drafts } : current
    })
  }, [available, rowsByIdentity])

  useEffect(() => {
    if (!jobId) return
    if (!writeRecoveryState(jobId, recovery)) {
      setStorageError('Не удалось сохранить состояние восстановления в браузере. Импорт заблокирован.')
    } else {
      setStorageError('')
    }
  }, [jobId, recovery])

  useEffect(() => {
    if (!dirty) return
    const handler = (event: BeforeUnloadEvent) => {
      event.preventDefault()
      event.returnValue = ''
    }
    window.addEventListener('beforeunload', handler)
    return () => window.removeEventListener('beforeunload', handler)
  }, [dirty])

  const refresh = async () => {
    await Promise.all([
      queryClient.invalidateQueries({ queryKey: ['download-job', jobId] }),
      queryClient.invalidateQueries({ queryKey: ['download-job-tracks', jobId] }),
      queryClient.invalidateQueries({ queryKey: ['backfill-editor', jobId, target] }),
    ])
  }

  const edit = (row: Row, field: EditField, value: string) => {
    if (!hasSafeIdentity(row)) {
      setMessage('Редактирование заблокировано: сервер не подтвердил уникальную идентичность аудиофайла.')
      return
    }
    setRecovery((current) => ({
      ...current,
      drafts: {
        ...current.drafts,
        [row.identity]: {
          ...(current.drafts[row.identity] ?? {}),
          [field]: parseField(field, value),
        },
      },
    }))
  }

  const saveLocal = async () => {
    if (!available || busy || !localChanges.length) return
    if (!window.confirm(`Сохранить изменения тегов для ${localChanges.length} локальных дорожек?`)) return
    setBusy('local')
    try {
      const savedIdentities = new Set<string>()
      for (let offset = 0; offset < localChanges.length; offset += 100) {
        const batch = localChanges.slice(offset, offset + 100)
        const result = await libraryApi.save({ tracks: batch.map((row) => withDraft(row, recovery.drafts)) })
        if (!result.ok) {
          setMessage(`Не удалось сохранить локальные дорожки: ${result.error.message}`)
          return
        }
        const savedPaths = new Set((result.data.track_results ?? [])
          .filter((item) => item.status === 'saved')
          .map((item) => item.path))
        for (const row of batch) {
          if (savedPaths.has(row.track.path)) savedIdentities.add(row.identity)
        }
      }
      if (savedIdentities.size) {
        setRecovery((current) => ({
          ...current,
          drafts: Object.fromEntries(Object.entries(current.drafts).filter(([identity]) => !savedIdentities.has(identity))),
        }))
      }
      setMessage(`Сохранено локальных дорожек: ${savedIdentities.size}`)
      await refresh()
    } catch (error) {
      setMessage(`Не удалось сохранить локальные дорожки: ${String(error)}`)
    } finally {
      setBusy(null)
    }
  }

  const importSelected = async () => {
    if (!available || busy || !selectedStagedRows.length) return
    if (pendingLocalChanges.length) {
      setMessage('Сначала сохраните изменения уже перемещённых локальных дорожек. Повторное перемещение не выполняется.')
      return
    }
    const currentStagedIdentities = rows.filter((row) => row.staged && hasSafeIdentity(row)).map((row) => row.identity)
    const nextRecovery = { ...recovery, identities: [...new Set([...recovery.identities, ...currentStagedIdentities])] }
    const unresolved = nextRecovery.identities.some((identity) => (rowsByIdentity.get(identity)?.length ?? 0) !== 1)
    const missing = expectedTrackCount > 0 ? Math.max(0, expectedTrackCount - nextRecovery.identities.length) : 0
    if (identityBlockedStagedCount || unresolved || missing) {
      setMessage('Импорт заблокирован: часть дорожек нельзя однозначно сопоставить с подтверждённым аудио. Требуется ручная проверка.')
      return
    }
    if (!window.confirm(`Импортировать ${selectedStagedRows.length} выбранных скачанных дорожек?`)) return
    if (!writeRecoveryState(jobId, nextRecovery)) {
      setStorageError('Не удалось сохранить состояние восстановления. Импорт не запущен.')
      return
    }
    setRecovery(nextRecovery)
    setBusy('import')
    try {
      const result = await importer.mutateAsync({ jobId, targetAlbumPath: target, selected: stagedSelection })
      setMessage(result.message)
      if (result.ok) setSelected({})
      await refresh()
    } catch (error) {
      setMessage(`Импорт не завершён: ${String(error)}`)
      await refresh()
    } finally {
      setBusy(null)
    }
  }

  const finishJob = async () => {
    if (!canFinish || busy) return
    if (!window.confirm('Все дорожки этой дозагрузки сопоставлены с локальными файлами. Завершить задачу?')) return
    setBusy('finish')
    try {
      const result = await downloadsApi.finishImport(jobId)
      if (!result.ok) {
        setMessage(`Не удалось завершить дозагрузку: ${result.error.message}`)
      } else if (result.data.status === 'deleted') {
        const empty = emptyRecoveryState()
        writeRecoveryState(jobId, empty)
        setRecovery(empty)
        setSelected({})
        setMessage('Дозагрузка завершена. Все файлы подтверждены по аудиоидентичности.')
      } else {
        setMessage('На сервере остались файлы дозагрузки. Задача сохранена для проверки.')
      }
      await refresh()
    } catch (error) {
      setMessage(`Не удалось завершить дозагрузку: ${String(error)}`)
    } finally {
      setBusy(null)
    }
  }

  return <section className="library-page" aria-labelledby="backfill-editor-title">
    <header className="library-heading">
      <div><p className="library-kicker">Дозагрузка</p><h1 id="backfill-editor-title">Редактор полного релиза</h1></div>
      <Link to={`/downloads?job=${encodeURIComponent(jobId)}`}>К задаче</Link>
    </header>
    {target && <p>{target}</p>}
    {!validJob && <p role="alert">Некорректная задача дозагрузки.</p>}
    {jobQuery.data && !jobQuery.data.ok && <p role="alert">Задача недоступна: {jobQuery.data.error.message}</p>}
    {job && !ready && <p role="status">Редактирование доступно после завершения дозагрузки (READY или PARTIAL_READY).</p>}
    {fetching && <p role="status">Загружаем актуальные дорожки…</p>}
    {editorQuery.data && !editorQuery.data.ok && <p role="alert">{editorQuery.data.error.message}</p>}
    {stagedQuery.data && !stagedQuery.data.ok && <p role="alert">{stagedQuery.data.error.message}</p>}
    {available && <>
      <p>Локальные файлы сохраняются отдельно. Импорт переносит только явно выбранные скачанные дорожки. Восстановление после перезагрузки использует серверную аудиоидентичность, а не сохранённые пути назначения.</p>
      {untrackedCount > 0 && <p role="alert">Не удалось сопоставить {untrackedCount} дорожек из истории этой задачи. Автоматическое продолжение заблокировано; требуется ручная проверка.</p>}
      {recoveryIssues.length > 0 && <p role="alert">Не удалось однозначно сопоставить {recoveryIssues.length} аудиофайлов после предыдущей операции. Повторное перемещение заблокировано.</p>}
      {identityBlockedStagedCount > 0 && <p role="alert">{identityBlockedStagedCount} скачанных дорожек не имеют уникальной подтверждённой аудиоидентичности; импорт заблокирован.</p>}
      <fieldset disabled={busy !== null || !available}>
        <legend>Дорожки релиза</legend>
        {rows.map((row) => {
          const track = withDraft(row, recovery.drafts)
          const identitySafe = hasSafeIdentity(row)
          const relocated = !row.staged && recovery.identities.includes(row.identity)
          const status = relocated ? 'Перемещён из дозагрузки' : row.staged ? 'Скачан' : 'В медиатеке'
          const label = `${status} · ${row.track.disc_number ?? 1}.${row.track.track_number ?? 0} · ${row.track.path}`
          return <details key={row.track.path} className="tag-side-panel">
            <summary>{label}</summary>
            <label className="tag-checkbox">
              <input type="checkbox" checked={Boolean(selected[row.track.path])} disabled={!identitySafe}
                onChange={(event) => setSelected((current) => ({ ...current, [row.track.path]: event.target.checked }))}/>
              Выбрать {row.track.path}
            </label>
            {!identitySafe && <p role="alert">Операции заблокированы: аудиоидентичность отсутствует или неоднозначна.</p>}
            <div className="tag-inspector-fields">
              {(row.staged ? editableStaged : EDIT_FIELDS).map((field) => <label key={field}>
                {FIELD_LABELS[field]}
                <input value={fieldDisplay(track[field])} disabled={!identitySafe}
                  onChange={(event) => edit(row, field, event.target.value)}/>
              </label>)}
            </div>
            <button type="button" disabled={!recovery.drafts[row.identity]}
              onClick={() => setRecovery((current) => ({
                ...current,
                drafts: Object.fromEntries(Object.entries(current.drafts).filter(([identity]) => identity !== row.identity)),
              }))}>Отменить правки дорожки</button>
          </details>
        })}
      </fieldset>
      {!rows.length && <p>Нет подтверждённых дорожек для редактирования.</p>}
      <div className="tag-save-bar">
        <button type="button" disabled={busy !== null || !localChanges.length} onClick={() => void saveLocal()}>
          Сохранить выбранные локальные ({localChanges.length})
        </button>
        <button type="button" disabled={busy !== null || !stagedSelection.length || identityBlockedStagedCount > 0}
          onClick={() => void importSelected()}>
          Импортировать выбранные скачанные ({stagedSelection.length})
        </button>
        {canFinish && <button type="button" disabled={busy !== null} onClick={() => void finishJob()}>
          Завершить дозагрузку
        </button>}
        {dirty && <button type="button" disabled={busy !== null}
          onClick={() => setRecovery((current) => ({ ...current, drafts: {} }))}>Отменить все черновики</button>}
        <button type="button" disabled={busy !== null || fetching} onClick={() => void refresh()}>Обновить</button>
      </div>
    </>}
    {storageError && <p role="alert">{storageError}</p>}
    {message && <p role="status" className="library-message">{message}</p>}
    {blocker.state === 'blocked' && <p role="alert">Есть несохранённые изменения тегов.
      <button type="button" onClick={() => blocker.proceed()}>Уйти без сохранения</button>
      <button type="button" onClick={() => blocker.reset()}>Остаться</button>
    </p>}
  </section>
}
