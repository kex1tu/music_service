import { useEffect, useRef, useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Link } from 'react-router'
import { useAuditWrite } from './useAuditWrite'
import { useConfirm } from '../../shared/ui/ConfirmProvider'
import {
  auditApi,
  auditError,
  type ApiResult,
  type BatchProgress,
  type CatalogTrackMatch,
  type IncompleteAlbum,
  type TagIssue,
} from '../../shared/api'

type Category =
  | 'duplicates'
  | 'paths'
  | 'lyrics'
  | 'covers'
  | 'albums'
  | 'genres'
  | 'tags'
  | 'artists'
  | 'maintenance'

function Progress({
  label,
  current,
  total,
  found,
  failed,
}: {
  label: string
  current?: number
  total?: number
  found?: number
  failed?: number
}) {
  return (
    <div className="audit-progress" role="status">
      <span>
        {label}:{' '}
        <b className="audit-number">
          {current ?? 0} / {total ?? 0}
        </b>
      </span>
      <progress aria-label={label} value={current ?? 0} max={Math.max(total ?? 1, 1)} />
      <small>
        Найдено: {found ?? 0} · Ошибок: {failed ?? 0}
      </small>
    </div>
  )
}

type MissingPosition = {
  track_number: number
  disc_number: number
  deezer_id?: string
}

function AlbumRow({
  album,
  onDownload,
  busy,
}: {
  busy: boolean
  album: IncompleteAlbum
  onDownload: (path: string, positions: MissingPosition[], albumID: string) => void
}) {
  const [expanded, setExpanded] = useState(false)
  const qc = useQueryClient()
  const match = useQuery({
    queryKey: ['audit', 'match', album.path],
    queryFn: ({ signal }) => auditApi.catalogMatch(album.path ?? '', signal),
    enabled: expanded && Boolean(album.path),
    retry: false,
  })
  useEffect(() => {
    if (match.data?.ok) {
      void qc.invalidateQueries({ queryKey: ['audit', 'summary'] })
      void qc.invalidateQueries({ queryKey: ['audit', 'albums'] })
    }
  }, [match.data, qc])
  const report = match.data?.ok ? match.data.data : null
  // Never queue a previously cached list when a fresh catalog check fails.
  const positions = report?.is_catalog_matched && report.completeness === 'incomplete'
    && report.deezer_album_id && !match.isFetching
    ? (report.missing_tracks ?? []).filter((track) =>
        !track.is_present && track.track_number > 0 && track.disc_number > 0 && Boolean(track.deezer_id)
      ).map((track) => ({
        track_number: track.track_number,
        disc_number: track.disc_number,
        deezer_id: track.deezer_id,
      }))
    : []
  return (
    <li className="audit-row">
      <div className="audit-row-main">
        <div>
          <strong>{album.album || album.path}</strong>
          <small>
            {album.artist} · {album.present_count ?? 0} /{' '}
            {album.expected_count ?? '?'} треков ·{' '}
            {album.is_catalog_matched ? 'сверен' : 'требует сверки'}
          </small>
          <small className="audit-path">{album.path}</small>
        </div>
        <button type="button" onClick={() => setExpanded(!expanded)}>
          {expanded ? 'Скрыть сверку' : 'Сверить с каталогом'}
        </button>
      </div>
      {expanded && (
        <div className="audit-detail">
          {match.isPending && <p>Сверяем релиз…</p>}
          {auditError(match.data) && (
            <p role="alert">{auditError(match.data)}</p>
          )}
          {report && (
            <>
              <p>
                Каталог:{' '}
                {report.is_catalog_matched ? report.album : 'не найден'} ·{' '}
                {report.present_count} / {report.expected_count} треков
              </p>
              <ul>
                {report.all_tracks.map((track) => (
                  <li key={`${track.disc_number}:${track.track_number}`}>
                    <span>
                      Диск {track.disc_number}, № {track.track_number}:{' '}
                      {track.title}
                    </span>
                    <small>
                      {track.is_present ? 'в медиатеке' : 'отсутствует'}
                    </small>
                  </li>
                ))}
              </ul>
              {positions.length > 0 && (
                <button
                  type="button"
                  disabled={busy || !album.path}
                  onClick={() => { if (report.deezer_album_id) onDownload(album.path ?? '', positions, report.deezer_album_id) }}
                >
                  Поставить недостающие позиции (
                  {positions
                    .map(
                      (position) =>
                        `${position.disc_number}.${position.track_number}`,
                    )
                    .join(', ')}
                  )
                </button>
              )}
              {positions.length === 0 && (
                <p>Подтверждённых отсутствующих позиций пока нет.</p>
              )}
            </>
          )}
        </div>
      )}
    </li>
  )
}

function TagRow({
  issue,
  onFix,
  onCatalog,
  busy,
}: {
  busy: boolean
  issue: TagIssue
  onFix: (issue: TagIssue) => void
  onCatalog: (match: CatalogTrackMatch, version: string) => void
}) {
  const [expanded, setExpanded] = useState(false)
  const qc = useQueryClient()
  const catalog = useQuery({
    queryKey: ['audit', 'tag-catalog', issue.file_path, issue.tag_version],
    queryFn: ({ signal }) => auditApi.tagCatalogMatch(issue.file_path, signal),
    enabled: expanded,
    retry: false,
  })
  const catalogCurrent = catalog.data?.ok && !!issue.tag_version && catalog.data.data.tag_version === issue.tag_version
  return (
    <li className="audit-row">
      <div className="audit-row-main">
        <div>
          <strong>{issue.title || issue.file_path}</strong>
          <small>
            {issue.artist} · {issue.album}
          </small>
          <small className="audit-path">{issue.file_path}</small>
          <div className="audit-badges">
            {(issue.issues ?? []).map((item) => (
              <span
                className={
                  issue.severity === 'safe_autofix'
                    ? 'audit-safe'
                    : issue.severity === 'info' ? 'audit-info' : 'audit-review'
                }
                key={item}
              >
                {item}
              </span>
            ))}
          </div>
          {issue.proposed && (
            <small>
              Предложение: {issue.proposed.title || '—'} ·{' '}
              {issue.proposed.artist || '—'} · {issue.proposed.album || '—'} ·{' '}
              {issue.proposed.year || '—'}
            </small>
          )}
        </div>
        <div className="audit-actions">
          {issue.severity === 'safe_autofix' && (
            <button type="button" disabled={busy || !issue.tag_version} onClick={() => onFix(issue)}>
              Применить предложение
            </button>
          )}
          <button type="button" onClick={() => setExpanded(!expanded)}>
            {expanded ? 'Скрыть каталог' : 'Сравнить с каталогом'}
          </button>
        </div>
      </div>
      {expanded && (
        <div className="audit-detail">
          {catalog.isPending && <p>Ищем совпадения…</p>}
          {auditError(catalog.data) && (
            <p role="alert">{auditError(catalog.data)}</p>
          )}
          {catalog.data?.ok && !catalogCurrent && (
            <div role="alert">Теги изменились или не подтверждены. Обновите список перед применением.
              <button type="button" onClick={() => void qc.invalidateQueries({ queryKey: ['audit', 'tags'] })}>Обновить список</button>
            </div>
          )}
          {catalog.data?.ok &&
            (catalog.data.data.matches ?? []).map((match, index) => (
              <div
                key={`${match.source}:${index}`}
                className="audit-catalog-match"
              >
                <span>
                  {issue.title} · {issue.artist} · {issue.album} → {match.title}{' '}
                  · {match.artist} · {match.album}
                </span>
                <small>
                  {match.source} · совпадение {match.match_score}%
                </small>
                <button type="button" disabled={busy || catalog.isFetching || !catalogCurrent} onClick={() => { if (catalogCurrent && issue.tag_version) onCatalog(match, issue.tag_version) }}>
                  Применить это совпадение
                </button>
              </div>
            ))}
          {catalog.data?.ok && !catalog.data.data.matches?.length && (
            <p>Каталог не предложил совпадений.</p>
          )}
        </div>
      )}
    </li>
  )
}

export function AuditCategory({ category }: { category: string }) {
  const id = category as Category
  const qc = useQueryClient()
  const confirm = useConfirm()
  const [message, setMessage] = useState('')
  const write = useAuditWrite()
  const busy = write.busy
  const [albumOffset, setAlbumOffset] = useState(0)
  const [kept, setKept] = useState<Record<string, string>>({})
  const [deleteChoices, setDeleteChoices] = useState<Record<string, string[]>>({})
  const [artistChoices, setArtistChoices] = useState<Record<string, number>>({})
  const [backfillJob, setBackfillJob] = useState('')
  const lyricsWasRunning = useRef(false)
  const coversWasRunning = useRef(false)
  const lastLyrics = useRef<BatchProgress | null>(qc.getQueryData<BatchProgress>(['audit', 'last-success', 'lyrics']) ?? null)
  const lastCovers = useRef<BatchProgress | null>(qc.getQueryData<BatchProgress>(['audit', 'last-success', 'covers']) ?? null)
  const duplicates = useQuery({
    queryKey: ['audit', 'duplicates'],
    queryFn: ({ signal }) => auditApi.duplicates(signal),
    enabled: id === 'duplicates',
    retry: false,
  })
  const paths = useQuery({
    queryKey: ['audit', 'paths'],
    queryFn: ({ signal }) => auditApi.invalidPaths(signal),
    enabled: id === 'paths',
    retry: false,
  })
  const lyrics = useQuery({
    queryKey: ['audit', 'lyrics'],
    queryFn: ({ signal }) => auditApi.missingLyrics(signal),
    enabled: id === 'lyrics',
    retry: false,
  })
  const lyricsProgress = useQuery({
    queryKey: ['audit', 'lyrics-progress'],
    queryFn: async ({ signal }) => {
      const result = await auditApi.lyricsProgress(signal)
      if (result.ok) {
        lastLyrics.current = result.data
        qc.setQueryData(['audit', 'last-success', 'lyrics'], result.data)
      }
      return result
    },
    refetchInterval: (query) =>
      query.state.data?.ok && !query.state.data.data.is_running ? 15000 : 2000,
    retry: false,
  })
  const covers = useQuery({
    queryKey: ['audit', 'covers'],
    queryFn: ({ signal }) => auditApi.missingCovers(signal),
    enabled: id === 'covers',
    retry: false,
  })
  const coversProgress = useQuery({
    queryKey: ['audit', 'covers-progress'],
    queryFn: async ({ signal }) => {
      const result = await auditApi.coversProgress(signal)
      if (result.ok) {
        lastCovers.current = result.data
        qc.setQueryData(['audit', 'last-success', 'covers'], result.data)
      }
      return result
    },
    refetchInterval: (query) =>
      query.state.data?.ok && !query.state.data.data.is_running ? 15000 : 2000,
    retry: false,
  })
  const albums = useQuery({
    queryKey: ['audit', 'albums', albumOffset],
    queryFn: ({ signal }) => auditApi.incompleteAlbums(albumOffset, signal),
    enabled: id === 'albums',
    retry: false,
  })
  const genres = useQuery({
    queryKey: ['audit', 'genres'],
    queryFn: ({ signal }) => auditApi.nonEnGenres(signal),
    enabled: id === 'genres',
    retry: false,
  })
  const tags = useQuery({
    queryKey: ['audit', 'tags'],
    queryFn: ({ signal }) => auditApi.tagIssues(signal),
    enabled: id === 'tags',
    retry: false,
  })
  const artists = useQuery({
    queryKey: ['audit', 'artists'],
    queryFn: ({ signal }) => auditApi.artistConflicts(signal),
    enabled: id === 'artists',
    retry: false,
  })

  async function run<T>(
    label: string,
    operation: () => Promise<ApiResult<T>>,
    confirmation?: string,
  ) {
    if (write.isBusy()) return
    if (confirmation && !await confirm({
      title: label, message: confirmation, confirmLabel: 'Подтвердить',
      destructive: /удал|исправить все|сбор/i.test(label),
    })) return
    await write.execute(async () => {
    setMessage('')
    const result = await operation()
    if (!result.ok) {
      setMessage(`${label}: ${result.error.message}`)
      return
    }
    if (label === 'Сбор текстов' || label === 'Сбор обложек') {
      const progress = result.data as { is_running?: boolean }
      const isRunning = progress.is_running === true
      if (label === 'Сбор текстов') {
        lyricsWasRunning.current = isRunning
        lastLyrics.current = result.data as BatchProgress
        qc.setQueryData(['audit', 'last-success', 'lyrics'], result.data)
        qc.setQueryData(['audit', 'lyrics-progress'], result)
      } else {
        coversWasRunning.current = isRunning
        lastCovers.current = result.data as BatchProgress
        qc.setQueryData(['audit', 'last-success', 'covers'], result.data)
        qc.setQueryData(['audit', 'covers-progress'], result)
      }
    }
    if (label === 'Дозагрузка релиза' && Array.isArray(result.data)) {
      if (!result.data.length) {
        setMessage('Дозагрузка релиза: сервер не создал задачу. Обновите сверку.')
        await qc.invalidateQueries({ queryKey: ['audit'] })
        return
      }
      const firstJob = result.data[0] as { id?: unknown } | undefined
      setBackfillJob(typeof firstJob?.id === 'string' ? firstJob.id : '')
    }
    const body = result.data as Record<string, unknown> | null
    const failures = body && Array.isArray(body.errors)
      ? body.errors.filter((value) => typeof value === 'string') as string[]
      : []
    const report = body?.report as Record<string, unknown> | undefined
    const reportText = report
      ? `Прав: ${report.directories_fixed ?? 0} каталогов, ${report.files_perms_fixed ?? 0} файлов; тегов: ${report.tags_normalized ?? 0}; одиночных треков: ${report.singles_fixed ?? 0}.`
      : ''
    const reviewGroups = typeof body?.review_groups === 'number' ? body.review_groups : 0
    const deletedCount = typeof body?.deleted_count === 'number' ? body.deleted_count : 0
    if (label === 'Удаление дубликатов') {
      const warnings = Array.isArray(body?.warnings)
        ? body.warnings.filter((value): value is string => typeof value === 'string') : []
      const detail = failures.length ? ` Ошибки: ${failures.join('; ')}` : ''
      const notice = warnings.length ? ` Предупреждения: ${warnings.join('; ')}` : ''
      setMessage(body?.success !== true || reviewGroups > 0 || deletedCount === 0 || failures.length
        ? `Удаление не завершено. Удалено файлов: ${deletedCount}.${detail}${notice}`
        : `Удалено файлов: ${deletedCount}.${notice}`)
      return
    }
    setMessage(reviewGroups > 0
      ? `${label}: ручная проверка групп: ${reviewGroups}; удалено файлов: ${deletedCount}.${failures.length ? ` Ошибки: ${failures.join('; ')}` : ''}`
      : failures.length
      ? `${label}: частично выполнено. Ошибки: ${failures.join('; ')}`
      : body?.success === false
        ? `${label}: сервер сообщил о неполном результате`
        : `${label}: выполнено. ${reportText}`)
    }, (error) => setMessage(`${label}: ${error}`))
  }

  const currentQueries = {
    duplicates: [duplicates], paths: [paths], lyrics: [lyrics, lyricsProgress],
    covers: [covers, coversProgress], albums: [albums], genres: [genres],
    tags: [tags], artists: [artists], maintenance: [],
  }[id] ?? []
  const errors = currentQueries.map((query) => auditError(query.data)).filter(Boolean)
  const report = duplicates.data?.ok ? duplicates.data.data : null
  const pathItems = paths.data?.ok ? (paths.data.data ?? []) : null
  const lyricItems = lyrics.data?.ok ? (lyrics.data.data ?? []) : null
  const coverItems = covers.data?.ok ? (covers.data.data ?? []) : null
  const albumPage = albums.data?.ok ? albums.data.data : null
  const genreItems = genres.data?.ok ? (genres.data.data ?? []) : null
  const tagReport = tags.data?.ok ? tags.data.data : null
  const artistItems = artists.data?.ok ? (artists.data.data ?? []) : null
  const lyricJob = lyricsProgress.data?.ok ? lyricsProgress.data.data : lastLyrics.current
  const coverJob = coversProgress.data?.ok ? coversProgress.data.data : lastCovers.current
  useEffect(() => {
    if (lyricJob?.is_running) lyricsWasRunning.current = true
    else if (lyricsProgress.data?.ok && lyricJob && lyricsWasRunning.current) {
      lyricsWasRunning.current = false
      void qc.invalidateQueries({ queryKey: ['audit', 'summary'] })
      void qc.invalidateQueries({ queryKey: ['audit', 'lyrics'] })
    }
  }, [lyricJob, lyricsProgress.data, qc])
  useEffect(() => {
    if (coverJob?.is_running) coversWasRunning.current = true
    else if (coversProgress.data?.ok && coverJob && coversWasRunning.current) {
      coversWasRunning.current = false
      void qc.invalidateQueries({ queryKey: ['audit', 'summary'] })
      void qc.invalidateQueries({ queryKey: ['audit', 'covers'] })
    }
  }, [coverJob, coversProgress.data, qc])

  const lastAlbumOffset = albumPage ? Math.max(0, Math.floor((albumPage.total_incomplete_albums - 1) / 50) * 50) : albumOffset
  useEffect(() => {
    if (albumOffset > lastAlbumOffset) setAlbumOffset(lastAlbumOffset)
  }, [albumOffset, lastAlbumOffset])
  const categoryQuery = {
    duplicates, paths, lyrics, covers, albums, genres, tags, artists,
    maintenance: null,
  }[id]
  const loading = Boolean(categoryQuery?.isPending)
  if (category === '' || category === 'censorship') return null
  return (
    <div className="audit-category" aria-busy={busy || loading}>
      {loading && <p role="status">Загружаем список проблем…</p>}
      {message && (
        <p className="audit-message" role="status">
          {message}
        </p>
      )}
      {errors.map((error, i) => (
        <p role="alert" className="audit-error" key={i}>
          {error}
        </p>
      ))}
      {id === 'duplicates' && (
        <>
          <div className="audit-section-head">
            <h2>Кандидаты в дубликаты</h2>
            <p>
              {report?.total_duplicate_files ?? '—'} лишних файлов · отметьте, что оставить и что удалить
            </p>
          </div>
          <ul className="audit-list">
            {(report?.groups ?? []).map((group) => {
              const keep = (group.tracks ?? []).some((track) => track.path === kept[group.key ?? ''])
                 ? kept[group.key ?? ''] : ''
              const groupKey = group.key ?? ''
              const remove = (group.tracks ?? [])
                .map((track) => track.path ?? '')
                .filter((path) => path && path !== keep && (deleteChoices[groupKey] ?? []).includes(path))
              return (
                <li className="audit-row" key={group.key}>
                  <strong>
                    {group.artist} — {group.title}
                  </strong>
                  <small>{group.album_dir}</small>
                  <fieldset>
                    <legend>Выбор действия для файлов</legend>
                    {(group.tracks ?? []).map((track) => {
                      const path = track.path ?? ''
                      return (
                        <div className="audit-choice" key={path}>
                          <span className="audit-path">{path}</span>
                          <small>
                            {track.bitrate ? `${track.bitrate} kbps` : ''}{' '}
                            {track.size_bytes ? `· ${track.size_bytes} Б` : ''}
                          </small>
                          <div className="audit-actions">
                            <label>
                              <input type="radio" name={`keep-${groupKey}`}
                                aria-label={`Оставить ${path}`} checked={keep === path}
                                disabled={busy || !path}
                                onChange={() => {
                                  setKept((current) => ({ ...current, [groupKey]: path }))
                                  setDeleteChoices((current) => ({ ...current, [groupKey]: (current[groupKey] ?? []).filter((item) => item !== path) }))
                                }} />
                              Оставить
                            </label>
                            <label>
                              <input type="checkbox" aria-label={`Удалить ${path}`}
                                checked={remove.includes(path)} disabled={busy || !path || keep === path}
                                onChange={(event) => {
                                  const checked = event.target.checked
                                  setDeleteChoices((current) => ({ ...current, [groupKey]: checked
                                    ? [...(current[groupKey] ?? []), path]
                                    : (current[groupKey] ?? []).filter((item) => item !== path) }))
                                }} />
                              Удалить
                            </label>
                          </div>
                        </div>
                      )
                    })}
                  </fieldset>
                  <button
                    type="button"
                    disabled={busy || duplicates.isFetching || !group.key || !keep || remove.length === 0}
                    onClick={() =>
                      void run(
                        'Удаление дубликатов',
                        () =>
                          auditApi.resolveDuplicates(
                            group.key ?? '',
                            keep,
                            remove,
                          ),
                        `Оставить:\n${keep}\n\nУдалить (${remove.length}):\n${remove.join('\n')}\n\nОдноимённые .lrc и .txt также будут удалены, даже если аудио или тексты отличаются либо текст используется другим MP3.`,
                      )
                    }
                  >
                    Удалить выбранные дубликаты
                  </button>
                </li>
              )
            })}
          </ul>
          {report && !(report.groups ?? []).length && <p>Дубликатов нет.</p>}
        </>
      )}
      {id === 'paths' && (
        <>
          <div className="audit-section-head">
            <h2>Неканонические пути</h2>
            <button
              disabled={busy || !pathItems?.length}
              onClick={() =>
                void run(
                  'Массовое исправление путей',
                  auditApi.fixAllPaths,
                  `Исправить ${pathItems?.length ?? 0} путей? Файлы будут перемещены.`,
                )
              }
            >
              Исправить все
            </button>
          </div>
          <ul className="audit-list">
            {(pathItems ?? []).map((item) => (
              <li className="audit-row" key={item.path}>
                <strong className="audit-path">{item.path}</strong>
                <small>{item.reason}</small>
                <small>
                  Предложение:{' '}
                  <span className="audit-path">{item.suggested_path}</span>
                </small>
                <button
                  disabled={busy}
                  onClick={() =>
                    void run(
                      'Исправление пути',
                      () => auditApi.fixPath(item.path),
                      `Переместить файл?\n${item.path}\n→ ${item.suggested_path}`,
                    )
                  }
                >
                  Исправить
                </button>
              </li>
            ))}
          </ul>
          {pathItems && !pathItems.length && <p>Проблем с путями нет.</p>}
        </>
      )}
      {id === 'lyrics' && (
        <>
          <div className="audit-section-head">
            <h2>Треки без текста</h2>
            <button
              disabled={busy || !lyricsProgress.data?.ok || lyricJob?.is_running || !lyricItems?.length}
              onClick={() =>
                void run(
                  'Сбор текстов',
                  auditApi.fetchLyrics,
                  'Запустить фоновый поиск текстов для треков без .lrc/.txt?',
                )
              }
            >
              Найти тексты
            </button>
          </div>
          {lyricJob?.is_running && (
            <Progress label="Поиск текстов" {...lyricJob} />
          )}
          <p>Показано {lyricItems?.length ?? '—'} (до 200 записей); полный счётчик находится в сводке.</p>
          {lyricItems && !lyricItems.length && <p>Треков без текста нет.</p>}
          {lyricsProgress.data && !lyricsProgress.data.ok && <p role="status">Статус поиска временно недоступен. Повторяем запрос…</p>}
          <ul className="audit-list">
            {(lyricItems ?? []).map((item) => (
              <li className="audit-row" key={item.path}>
                <strong>
                  {item.artist} — {item.title}
                </strong>
                <small>{item.album}</small>
                <small className="audit-path">{item.path}</small>
              </li>
            ))}
          </ul>
        </>
      )}
      {id === 'covers' && (
        <>
          <div className="audit-section-head">
            <h2>Альбомы без обложки</h2>
            <div className="audit-actions">
              <button
                disabled={busy || !coversProgress.data?.ok || coverJob?.is_running || !coverItems?.length}
                onClick={() =>
                  void run(
                    'Сбор обложек',
                    auditApi.backfillCovers,
                    'Запустить поиск обложек для всех альбомов без обложки?',
                  )
                }
              >
                Найти все
              </button>
              <button
                disabled={busy || !coversProgress.data?.ok || !coverJob?.is_running}
                onClick={() =>
                  void run('Остановка поиска', auditApi.cancelCovers)
                }
              >
                Остановить
              </button>
            </div>
          </div>
          {coverJob?.is_running && (
            <Progress label="Поиск обложек" {...coverJob} />
          )}
          <p>
            Показано {coverItems?.length ?? '—'} (до 200 альбомов); полный счётчик находится в сводке.
          </p>
          {coverItems && !coverItems.length && <p>Альбомов без обложки нет.</p>}
          {coversProgress.data && !coversProgress.data.ok && <p role="status">Статус поиска временно недоступен. Повторяем запрос…</p>}
          <ul className="audit-list">
            {(coverItems ?? []).map((item) => (
              <li className="audit-row" key={item.path}>
                <strong>
                  {item.artist} — {item.album || item.title}
                </strong>
                <small>{item.track_count ?? 0} треков</small>
                <small className="audit-path">{item.path}</small>
                <button
                  disabled={busy}
                  onClick={() =>
                    void run(
                      'Обложка',
                      () => auditApi.backfillCover(item.path),
                      `Найти и записать обложку в ${item.path}?`,
                    )
                  }
                >
                  Найти обложку
                </button>
              </li>
            ))}
          </ul>
        </>
      )}
      {id === 'albums' && (
        <>
          <div className="audit-section-head">
            <h2>Неполные релизы</h2>
            <p>
              {albumPage?.total_incomplete_albums ?? '—'} альбомов · недостающих
              на странице: {albumPage?.total_missing_tracks ?? '—'}
            </p>
          </div>
          {backfillJob && <p className="audit-message" role="status">Задача {backfillJob} поставлена в очередь. <Link to={`/downloads?job=${encodeURIComponent(backfillJob)}`}>Следить за загрузкой</Link> · После завершения <Link to={`/library/backfill?job=${encodeURIComponent(backfillJob)}`}>открыть полный релиз в редакторе</Link>.</p>}
          <ul className="audit-list">
            {(albumPage?.albums ?? []).map((album) => (
              <AlbumRow
                key={album.path}
                album={album}
                busy={busy}
                onDownload={(path, positions, albumID) =>
                  void run(
                    'Дозагрузка релиза',
                    () => auditApi.downloadMissing(path, positions, albumID),
                    `Поставить в очередь только позиции ${positions.map((position) => `${position.disc_number}.${position.track_number}`).join(', ')} из ${path}?`,
                  )
                }
              />
            ))}
          </ul>
          <div className="audit-pages">
            <button
              disabled={!albumOffset}
              onClick={() => setAlbumOffset(Math.max(0, albumOffset - 50))}
            >
              Назад
            </button>
            <span className="audit-number">
              {albumPage?.total_incomplete_albums && albumOffset <= lastAlbumOffset ? albumOffset + 1 : 0}–
              {Math.min(
                albumOffset + 50,
                albumPage?.total_incomplete_albums ?? 0,
              )}
            </span>
            <button
              disabled={
                !albumPage ||
                albumOffset + 50 >= albumPage.total_incomplete_albums
              }
              onClick={() => setAlbumOffset(albumOffset + 50)}
            >
              Далее
            </button>
          </div>
        </>
      )}
      {id === 'genres' && (
        <>
          <div className="audit-section-head">
            <h2>Неанглийские жанры</h2>
            <button
              disabled={busy || !genreItems?.length}
              onClick={() =>
                void run(
                  'Нормализация жанров',
                  auditApi.retagGenres,
                  'Нормализовать жанры во всей медиатеке? Сервер обработает все назначения, а не только видимые строки.',
                )
              }
            >
              Нормализовать все
            </button>
          </div>
          <ul className="audit-list">
            {(genreItems ?? []).map((item) => (
              <li
                className="audit-row"
                key={`${item.path}:${item.current_genre}`}
              >
                <strong className="audit-path">{item.path}</strong>
                <small>
                  {item.current_genre} →{' '}
                  {item.canonical_genre || 'требует проверки'}
                </small>
                <span className={item.canonical_genre ? 'audit-safe' : 'audit-review'}>
                  {item.canonical_genre ? 'Предложение' : 'Ручная проверка'}
                </span>
                <button disabled={busy || !item.canonical_genre || item.current_genre === item.canonical_genre}
                  onClick={() => void run(
                    'Исправление жанра',
                    () => auditApi.fixGenre(item),
                    `Заменить жанр ${item.current_genre} на ${item.canonical_genre} в ${item.path}? Остальные жанры сохранятся.`,
                  )}>Исправить жанр</button>
              </li>
            ))}
          </ul>
          {genreItems && !genreItems.length && <p>Проблем с жанрами нет.</p>}
        </>
      )}
      {id === 'tags' && (
        <>
          <div className="audit-section-head">
            <h2>Проблемы тегов</h2>
            <button
              disabled={
                busy ||
                !((tagReport?.safe_count ?? 0) > 0 || tagReport?.issues?.some(
                  (item) => item.severity === 'safe_autofix',
                ))
              }
              onClick={() =>
                void run(
                  'Безопасные исправления',
                  auditApi.fixSafeTags,
                  'Исправить все безопасные проблемы тегов?',
                )
              }
            >
              Исправить безопасные
            </button>
          </div>
          {tagReport ? (
            <p>
              Показано {tagReport.issues?.length ?? 0} из {tagReport.total_count} проблемных дорожек.
              Неоднозначные предложения требуют ручной проверки.
            </p>
          ) : tags.isFetching ? (
            <p role="status">Проверяем индексированные ID3-метаданные медиатеки…</p>
          ) : (
            <div role="alert" className="audit-notice">
              Список проблемных тегов не загружен.
              <button type="button" onClick={() => void tags.refetch()}>Повторить</button>
            </div>
          )}
          <ul className="audit-list">
            {(tagReport?.issues ?? []).map((item) => (
              <TagRow
                key={item.file_path}
                issue={item}
                busy={busy}
                onFix={(issue) =>
                  void run(
                    'Исправление тегов',
                    () => auditApi.fixTag(issue),
                    `Применить предложенные теги к ${issue.file_path}?\nНазвание: ${issue.title} → ${issue.proposed?.title}\nИсполнители: ${issue.artist} → ${issue.proposed?.artist}`,
                  )
                }
                onCatalog={(match, version) =>
                  void run(
                    'Применение каталога',
                    () => auditApi.applyCatalogTag(item.file_path, match, version),
                    `Сохранить каталожные теги для ${item.file_path}?\n${item.title} → ${match.title}\n${item.artist} → ${match.artist}`,
                  )
                }
              />
            ))}
          </ul>
          {tagReport && !tagReport.issues?.length && <p>Проблем с тегами нет.</p>}
        </>
      )}
      {id === 'artists' && (
        <>
          <div className="audit-section-head">
            <h2>Конфликты исполнителей</h2>
            <p>Выберите существующую запись исполнителя для каждого файла.</p>
          </div>
          <ul className="audit-list">
            {(artistItems ?? []).map((item) => {
              const key = `${item.path}:${item.album_artist}`
              return (
                <li className="audit-row" key={key}>
                  <strong>{item.name}</strong>
                  <small className="audit-path">{item.path}</small>
                  <small>{item.album_artist ? 'Album Artist' : 'Artist'}</small>
                  <select
                    aria-label={`Выбор исполнителя для ${item.path}`}
                    value={artistChoices[key] ?? ''}
                    onChange={(event) =>
                      setArtistChoices({
                        ...artistChoices,
                        [key]: Number(event.target.value),
                      })
                    }
                  >
                    <option value="">Выберите исполнителя</option>
                    {(item.choices ?? []).map((choice) => (
                      <option key={choice.id} value={choice.id}>
                        {choice.name}
                      </option>
                    ))}
                  </select>
                  <button
                    disabled={busy || !item.choices?.some((choice) => choice.id === artistChoices[key])}
                    onClick={() =>
                      void run(
                        'Выбор исполнителя',
                        () =>
                          auditApi.resolveArtist(
                            item.path,
                            item.album_artist,
                            artistChoices[key],
                          ),
                        `Связать ${item.path} с выбранным исполнителем?`,
                      )
                    }
                  >
                    Применить
                  </button>
                </li>
              )
            })}
          </ul>
          {artistItems && !artistItems.length && <p>Конфликтов исполнителей нет.</p>}
        </>
      )}
      {id === 'maintenance' && (
        <>
          <div className="audit-section-head">
            <h2>Обслуживание медиатеки</h2>
          </div>
          <div className="audit-maintenance">
            <div>
              <h3>Реорганизация</h3>
              <p>
                Переместить файлы по канонической структуре. Старые пути
                изменятся.
              </p>
              <button
                disabled={busy}
                onClick={() =>
                  void run(
                    'Реорганизация',
                    auditApi.reorganize,
                    'Реорганизовать всю медиатеку? Пути файлов изменятся.',
                  )
                }
              >
                Реорганизовать
              </button>
            </div>
            <div>
              <h3>Navidrome</h3>
              <p>Нормализовать права и теги для совместимости.</p>
              <button
                disabled={busy}
                onClick={() =>
                  void run(
                    'Нормализация Navidrome',
                    auditApi.normalizeNavidrome,
                    'Нормализовать права и теги всей медиатеки для Navidrome?',
                  )
                }
              >
                Нормализовать
              </button>
            </div>
          </div>
          <p>
            <Link to="/library">Открыть медиатеку</Link> для проверки
            результата.
          </p>
        </>
      )}
    </div>
  )
}
