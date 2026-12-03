import { useEffect, useMemo, useState } from 'react'
import { Download, Music, Search, User } from 'lucide-react'
import type { DiscographyResponse } from '../../../shared/api'
import { Button } from '../../../shared/ui/Button'
import { Modal } from '../../../shared/ui/Dialog'
import type { DiscographyFilter } from '../types'

type DiscographyModalProps = {
  open: boolean
  isLoading: boolean
  isSubmitting: boolean
  errorMessage: string | null
  data: DiscographyResponse | null
  onClose: () => void
  onSubmitReleases: (urls: string[]) => void
}

const FILTER_OPTIONS: Array<{ value: DiscographyFilter; label: string }> = [
  { value: 'all', label: 'Все' },
  { value: 'album', label: 'Альбомы' },
  { value: 'single', label: 'Синглы & EP' },
  { value: 'compilation', label: 'Сборники' },
]

export function DiscographyModal({
  open,
  isLoading,
  isSubmitting,
  errorMessage,
  data,
  onClose,
  onSubmitReleases,
}: DiscographyModalProps) {
  const [filter, setFilter] = useState<DiscographyFilter>('all')
  const [search, setSearch] = useState('')
  const [selectedIds, setSelectedIds] = useState<Record<string, boolean>>({})

  const releases = useMemo(() => data?.releases ?? [], [data?.releases])

  useEffect(() => {
    if (!open || !data?.releases) {
      setSelectedIds({})
      setFilter('all')
      setSearch('')
      return
    }
    const next: Record<string, boolean> = {}
    for (const rel of data.releases) {
      const key = String(rel.id ?? rel.url ?? '')
      if (key) {
        next[key] = true
      }
    }
    setSelectedIds(next)
    setFilter('all')
    setSearch('')
  }, [data, open])

  const filteredReleases = useMemo(() => {
    const query = search.trim().toLowerCase()
    return releases.filter((rel) => {
      const type = (rel.type || 'album').toLowerCase()
      if (filter === 'album' && type !== 'album') return false
      if (filter === 'single' && type !== 'single' && type !== 'ep') return false
      if (filter === 'compilation' && type !== 'compilation' && type !== 'compile') return false
      if (!query) return true
      const titleMatch = (rel.title || '').toLowerCase().includes(query)
      const yearMatch = rel.year ? String(rel.year).includes(query) : false
      return titleMatch || yearMatch
    })
  }, [filter, releases, search])

  const selectedUrls = useMemo(
    () =>
      releases
        .filter((rel) => {
          const key = String(rel.id ?? rel.url ?? '')
          return Boolean(key && selectedIds[key] && rel.url)
        })
        .map((rel) => rel.url as string),
    [releases, selectedIds],
  )

  function toggleRelease(key: string) {
    setSelectedIds((prev) => ({ ...prev, [key]: !prev[key] }))
  }

  function selectAllFiltered(checked: boolean) {
    setSelectedIds((prev) => {
      const next = { ...prev }
      for (const rel of filteredReleases) {
        const key = String(rel.id ?? rel.url ?? '')
        if (key) {
          next[key] = checked
        }
      }
      return next
    })
  }

  return (
    <Modal
      open={open}
      onOpenChange={(nextOpen) => {
        if (!nextOpen) {
          onClose()
        }
      }}
      title={data?.artist_name ? `Дискография: ${data.artist_name}` : 'Дискография исполнителя'}
      description={
        data?.total_releases !== undefined
          ? `Найдено релизов: ${data.total_releases}`
          : 'Выбор релизов для пакетного добавления в очередь'
      }
      size="large"
    >
      {isLoading ? (
        <div className="dl-modal-state" role="status">
          Загрузка дискографии артиста…
        </div>
      ) : errorMessage ? (
        <div className="dl-alert-box" role="alert">
          <p>{errorMessage}</p>
        </div>
      ) : (
        <div className="dl-discography-layout">
          <div className="dl-discography-artist">
            <div className="dl-avatar-box">
              {data?.artist_avatar ? (
                <img src={data.artist_avatar} alt={data.artist_name || 'Артист'} />
              ) : (
                <User size={22} aria-hidden="true" />
              )}
            </div>
            <div>
              <strong>{data?.artist_name || 'Исполнитель'}</strong>
              <div className="dl-selected-badges">
                {data?.source && <span className="dl-badge dl-badge--info">{data.source.toUpperCase()}</span>}
                <span className="dl-muted-small">Релизов: {data?.total_releases ?? releases.length}</span>
              </div>
            </div>
          </div>

          <div className="dl-discography-toolbar">
            <div className="dl-action-row" role="group" aria-label="Фильтр по типу релиза">
              {FILTER_OPTIONS.map((opt) => (
                <Button
                  key={opt.value}
                  size="compact"
                  variant={filter === opt.value ? 'primary' : 'default'}
                  onClick={() => setFilter(opt.value)}
                >
                  {opt.label}
                </Button>
              ))}
            </div>

            <div className="dl-discography-search">
              <div className="dl-search-input-wrap">
                <Search size={14} aria-hidden="true" />
                <input
                  type="search"
                  className="ui-input dl-search-input"
                  value={search}
                  onChange={(event) => setSearch(event.target.value)}
                  aria-label="Фильтр релизов дискографии по названию"
                  placeholder="Фильтр по названию или году…"
                />
              </div>
              <Button size="compact" onClick={() => selectAllFiltered(true)}>
                Выбрать все
              </Button>
              <Button size="compact" onClick={() => selectAllFiltered(false)}>
                Снять
              </Button>
            </div>
          </div>

          {filteredReleases.length === 0 ? (
            <div className="dl-empty-box">Релизы не найдены по заданным критериям фильтрации.</div>
          ) : (
            <ul className="dl-discography-grid">
              {filteredReleases.map((rel, idx) => {
                const key = String(rel.id ?? rel.url ?? idx)
                const checked = Boolean(selectedIds[key])
                return (
                  <li key={key}>
                    <label className={`dl-release-card ${checked ? 'is-selected' : ''}`}>
                      <input
                        type="checkbox"
                        checked={checked}
                        onChange={() => toggleRelease(key)}
                        aria-label={`Выбрать релиз: ${rel.title ?? ''}`}
                      />
                      <div className="dl-release-cover">
                        {rel.cover_url ? (
                          <img src={rel.cover_url} alt="" loading="lazy" />
                        ) : (
                          <Music size={18} aria-hidden="true" />
                        )}
                      </div>
                      <div className="dl-release-info">
                        <span className="dl-release-title">{rel.title || 'Без названия'}</span>
                        <span className="dl-muted-small">
                          {rel.year ? `${rel.year} · ` : ''}
                          {(rel.type || 'album').toUpperCase()}
                          {rel.track_count ? ` · ${rel.track_count} тр.` : ''}
                        </span>
                      </div>
                    </label>
                  </li>
                )
              })}
            </ul>
          )}

          <div className="dl-modal-footer">
            <span className="dl-muted-small">
              Выбрано релизов: {selectedUrls.length} из {data?.total_releases ?? releases.length}
            </span>
            <div className="dl-action-row">
              <Button onClick={onClose} disabled={isSubmitting}>
                Отмена
              </Button>
              <Button
                variant="primary"
                loading={isSubmitting}
                disabled={selectedUrls.length === 0 || isSubmitting}
                onClick={() => onSubmitReleases(selectedUrls)}
              >
                <Download size={15} aria-hidden="true" />
                <span>Скачать выбранное ({selectedUrls.length})</span>
              </Button>
            </div>
          </div>
        </div>
      )}
    </Modal>
  )
}
