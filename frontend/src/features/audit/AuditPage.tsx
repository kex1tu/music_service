import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Link, useNavigate, useParams } from 'react-router'
import { auditApi, auditError, type AuditSummary } from '../../shared/api'
import { AuditCategory } from './AuditCategory'
import { CensorshipPanel } from './CensorshipPanel'
import { useAuditWrite } from './useAuditWrite'
import { useSessionQuery } from '../auth'

const metrics: {
  key: keyof AuditSummary
  category: string
  label: string
  unit: string
}[] = [
  { key: 'total_tracks', category: '', label: 'Треков', unit: 'треков' },
  {
    key: 'missing_lyrics_count',
    category: 'lyrics',
    label: 'Без текстов',
    unit: 'треков',
  },
  {
    key: 'missing_covers_count',
    category: 'covers',
    label: 'Без обложек',
    unit: 'альбомов',
  },
  {
    key: 'duplicates_count',
    category: 'duplicates',
    label: 'Дубликаты',
    unit: 'лишних файлов',
  },
  {
    key: 'incomplete_albums_count',
    category: 'albums',
    label: 'Неполные релизы',
    unit: 'альбомов',
  },
  {
    key: 'invalid_paths_count',
    category: 'paths',
    label: 'Некорректные пути',
    unit: 'треков',
  },
  {
    key: 'non_en_genres_count',
    category: 'genres',
    label: 'Жанры',
    unit: 'назначений',
  },
  { key: 'tag_issues_count', category: 'tags', label: 'Теги', unit: 'треков' },
]

const categories = [
  { id: '', label: 'Сводка' },
  { id: 'duplicates', label: 'Дубликаты' },
  { id: 'paths', label: 'Пути' },
  { id: 'lyrics', label: 'Тексты' },
  { id: 'covers', label: 'Обложки' },
  { id: 'albums', label: 'Релизы' },
  { id: 'genres', label: 'Жанры' },
  { id: 'tags', label: 'Теги' },
  { id: 'artists', label: 'Исполнители' },
  { id: 'censorship', label: 'Цензура' },
  { id: 'maintenance', label: 'Обслуживание' },
]

export function AuditPage() {
  const sessionQuery = useSessionQuery()
  const isAdmin = Boolean(sessionQuery.data?.ok && sessionQuery.data.data.role === 'admin')
  const { category = '' } = useParams()
  const navigate = useNavigate()
  const [message, setMessage] = useState('')
  const [refreshing, setRefreshing] = useState(false)
  const write = useAuditWrite()
  const [searchText, setSearchText] = useState('')
  const [submittedSearch, setSubmittedSearch] = useState('')
  const summaryQuery = useQuery({
    queryKey: ['audit', 'summary'],
    queryFn: ({ signal }) => auditApi.summary(signal),
    retry: false,
  })
  const searchQuery = useQuery({
    queryKey: ['audit', 'search', submittedSearch],
    queryFn: ({ signal }) => auditApi.search(submittedSearch, signal),
    enabled: Boolean(submittedSearch),
    retry: false,
  })
  const summary = summaryQuery.data?.ok ? summaryQuery.data.data : null

  async function refresh() {
    if (write.isBusy()) return
    setRefreshing(true)
    await write.execute(async () => {
    setMessage('')
    const result = await auditApi.refresh()
    if (!result.ok) {
      setMessage(result.error.message)
      setRefreshing(false)
      return
    }
    setMessage('Индекс аудита обновлён')
    }, setMessage)
    setRefreshing(false)
  }

  if (!categories.some((item) => item.id === category))
    return (
      <section className="audit-page">
        <h1>Категория не найдена</h1>
        <Link to="/audit">К аудиту</Link>
      </section>
    )

  return (
    <section className="audit-page" aria-labelledby="audit-title">
      <header className="audit-heading">
        <div>
          <p className="audit-kicker">Состояние медиатеки</p>
          <h1 id="audit-title">Аудит</h1>
          <p>
            Проверка файлов, тегов и релизов. Результаты отражают текущий
            индекс.
          </p>
        </div>
        {isAdmin && <button
          type="button"
          aria-busy={refreshing}
          onClick={() => void refresh()}
          disabled={refreshing || write.busy}
        >
          {refreshing ? 'Сканирование…' : 'Обновить индекс'}
        </button>}
      </header>
      {isAdmin && refreshing && <p role="status">Сканирование медиатеки… <progress aria-label="Сканирование" /></p>}
      {message && (
        <p className="audit-message" role="status">
          {message}
        </p>
      )}
      {summaryQuery.isPending && (
        <p className="audit-state">Загружаем сводку…</p>
      )}
      {auditError(summaryQuery.data) && (
        <p className="audit-state" role="alert">
          {auditError(summaryQuery.data)}
        </p>
      )}
      {summary && (
        <div className="audit-metrics" aria-label="Сводка аудита">
          {metrics.map((metric) => (
            <Link
              key={metric.key}
              to={metric.category ? `/audit/${metric.category}` : '/audit'}
              className={`audit-metric ${metric.category === category ? 'is-active' : ''}`}
            >
              <span>{metric.label}</span>
              <strong className="audit-number">
                {summary[metric.key].toLocaleString('ru-RU')}
              </strong>
              <small>{metric.unit}</small>
            </Link>
          ))}
        </div>
      )}
      <div className="audit-summary-line">
        {summary && (
          <span>
            Всего альбомов:{' '}
            <b className="audit-number">
              {summary.total_albums.toLocaleString('ru-RU')}
            </b>
          </span>
        )}
        <span>
          Без условного процента качества: показываем конкретные проблемы.
        </span>
      </div>
      <label className="audit-category-control">
        <span id="audit-category-label">Категория</span>
        <select
          aria-labelledby="audit-category-label"
          value={category}
          onChange={(event) =>
            navigate(
              event.target.value ? `/audit/${event.target.value}` : '/audit',
            )
          }
        >
          {categories.map((item) => (
            <option key={item.id} value={item.id}>
              {item.label}
            </option>
          ))}
        </select>
      </label>
      {category === '' ? (
        <>
          <div className="audit-intro">
            <h2>Выберите проблему</h2>
            <p>
              Откройте счётчик или категорию, чтобы увидеть состояние медиатеки.
              Изменение файлов и массовые операции доступны администратору.
            </p>
          </div>
          <form
            className="audit-search"
            onSubmit={(event) => {
              event.preventDefault()
              setSubmittedSearch(searchText.trim())
            }}
          >
            <label>
              Поиск по индексу аудита
              <input
                value={searchText}
                onChange={(event) => setSearchText(event.target.value)}
                placeholder="Название, исполнитель, альбом"
              />
            </label>
            <button type="submit" disabled={!searchText.trim()}>
              Найти
            </button>
          </form>
          {searchQuery.isPending && submittedSearch && <p>Ищем…</p>}
          {auditError(searchQuery.data) && (
            <p role="alert">{auditError(searchQuery.data)}</p>
          )}
          {searchQuery.data?.ok && (
            <div className="audit-search-results">
              <h2>Результаты поиска</h2>
              <p>
                {searchQuery.data.data.tracks?.length ?? 0} треков ·{' '}
                {searchQuery.data.data.albums?.length ?? 0} альбомов ·{' '}
                {searchQuery.data.data.artists?.length ?? 0} исполнителей
              </p>
              <ul>
                {(searchQuery.data.data.tracks ?? []).map((track) => (
                  <li key={track.path}>
                    <strong>
                      {track.artist} — {track.title}
                    </strong>
                    <small className="audit-path">{track.path}</small>
                  </li>
                ))}
                {(searchQuery.data.data.albums ?? []).map((album) => (
                  <li key={album.path}>
                    <strong>
                      {album.artist} — {album.title}
                    </strong>
                    <small className="audit-path">{album.path}</small>
                  </li>
                ))}
              </ul>
            </div>
          )}
        </>
      ) : null}
      {isAdmin ? <>
        <AuditCategory category={category} />
        <CensorshipPanel visible={category === 'censorship'} />
      </> : category !== '' ? <p className="audit-state">Детальные операции аудита доступны только администратору. Сводка остаётся доступной для просмотра.</p> : null}
    </section>
  )
}
