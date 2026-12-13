import { useRef, type FormEvent } from 'react'
import { ClipboardPaste, Disc3, Download, Eye, List, Link2, RotateCcw, X } from 'lucide-react'
import { Button } from '../../../shared/ui/Button'
import type { InputMode, SourceOption } from '../types'
import { isArtistUrl, parseBatchUrls } from '../utils/formatters'

type DownloadFormProps = {
  isAdmin: boolean
  mode: InputMode
  onModeChange: (mode: InputMode) => void
  url: string
  onUrlChange: (value: string) => void
  batchText: string
  onBatchTextChange: (value: string) => void
  source: SourceOption
  onSourceChange: (source: SourceOption) => void
  isSubmitting: boolean
  isLoadingPreflight: boolean
  isLoadingDiscography: boolean
  onSubmitSingle: () => void
  onSubmitBatch: () => void
  onOpenPreflight: () => void
  onOpenDiscography: () => void
  onOpenRedownload: () => void
  onFeedback: (kind: 'info' | 'error', text: string) => void
}

const SOURCE_GROUPS: Array<{
  label: string
  options: Array<{ value: SourceOption; label: string }>
}> = [
  {
    label: 'Прямые аудиоисточники',
    options: [
      { value: 'soundcloud', label: 'SoundCloud' },
      { value: 'youtube', label: 'YouTube / YT Music' },
      { value: 'bandcamp', label: 'Bandcamp' },
    ],
  },
  {
    label: 'Каталоги (треклист и метаданные)',
    options: [
      { value: 'deezer', label: 'Deezer' },
      { value: 'yandex', label: 'Яндекс Музыка' },
    ],
  },
]

function SourceSelectOptions() {
  return (
    <>
      <option value="auto">Автоопределение</option>
      {SOURCE_GROUPS.map((group) => (
        <optgroup key={group.label} label={group.label}>
          {group.options.map((option) => (
            <option key={option.value} value={option.value}>
              {option.label}
            </option>
          ))}
        </optgroup>
      ))}
    </>
  )
}

export function DownloadForm({
  isAdmin,
  mode,
  onModeChange,
  url,
  onUrlChange,
  batchText,
  onBatchTextChange,
  source,
  onSourceChange,
  isSubmitting,
  isLoadingPreflight,
  isLoadingDiscography,
  onSubmitSingle,
  onSubmitBatch,
  onOpenPreflight,
  onOpenDiscography,
  onOpenRedownload,
  onFeedback,
}: DownloadFormProps) {
  const singleInputRef = useRef<HTMLInputElement | null>(null)
  const artistDetected = isArtistUrl(url)
  const parsedBatchCount = parseBatchUrls(batchText).length

  async function handlePasteSingle() {
    if (!navigator.clipboard?.readText) {
      onFeedback('error', 'Буфер обмена недоступен в этом браузере')
      return
    }
    try {
      const text = (await navigator.clipboard.readText()).trim()
      if (!text) {
        return
      }
      if (text.includes('\n') || text.split(/https?:\/\/|magnet:/i).length > 2) {
        onModeChange('batch')
        onBatchTextChange(text)
        onFeedback('info', 'Обнаружено несколько ссылок: включён пакетный режим')
      } else {
        onUrlChange(text)
      }
    } catch {
      onFeedback('error', 'Не удалось прочитать буфер обмена')
    }
  }

  async function handlePasteBatch() {
    if (!navigator.clipboard?.readText) {
      onFeedback('error', 'Буфер обмена недоступен в этом браузере')
      return
    }
    try {
      const text = (await navigator.clipboard.readText()).trim()
      if (!text) {
        return
      }
      onBatchTextChange(batchText.trim() ? `${batchText.trim()}\n${text}` : text)
      onFeedback('info', 'Ссылки вставлены из буфера обмена')
    } catch {
      onFeedback('error', 'Не удалось прочитать буфер обмена')
    }
  }

  function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (mode === 'batch') {
      onSubmitBatch()
    } else {
      onSubmitSingle()
    }
  }

  return (
    <section className="dl-card" aria-labelledby="dl-form-heading">
      <div className="dl-card-head">
        <div className="dl-card-title-group">
          <h2 id="dl-form-heading" className="dl-card-title">
            Загрузка музыки
          </h2>
          <span className="dl-badge dl-badge--neutral">MP3 320 kbps</span>
        </div>

        <div className="dl-mode-bar" role="group" aria-label="Режим ввода ссылок">
          <button
            type="button"
            className={`dl-mode-btn ${mode === 'single' ? 'is-active' : ''}`}
            aria-pressed={mode === 'single'}
            onClick={() => onModeChange('single')}
          >
            <Link2 size={14} aria-hidden="true" />
            <span>Одна ссылка</span>
          </button>
          <button
            type="button"
            className={`dl-mode-btn ${mode === 'batch' ? 'is-active' : ''}`}
            aria-pressed={mode === 'batch'}
            onClick={() => onModeChange('batch')}
          >
            <List size={14} aria-hidden="true" />
            <span>Список</span>
            {parsedBatchCount > 0 && <span className="dl-count-pill">{parsedBatchCount}</span>}
          </button>
          {isAdmin && <Button
            size="compact"
            onClick={onOpenRedownload}
            title="Повторно скачать трек или альбом из медиатеки с сохранением исходников"
          >
            <RotateCcw size={14} aria-hidden="true" />
            <span>Повторная из медиатеки</span>
          </Button>}
        </div>
      </div>

      <form className="dl-form" onSubmit={handleSubmit} noValidate>
        {mode === 'single' ? (
          <div className="dl-single-row">
            <div className="dl-url-box">
              <label htmlFor="dl-single-url" className="sr-only">
                Ссылка на трек, альбом, плейлист или артиста
              </label>
              <input
                ref={singleInputRef}
                id="dl-single-url"
                type="url"
                inputMode="url"
                className="ui-input dl-url-input"
                value={url}
                onChange={(event) => onUrlChange(event.target.value)}
                placeholder="Вставьте ссылку на трек, альбом, плейлист или артиста (SoundCloud, YouTube / YT Music, Bandcamp, Deezer, Яндекс Музыка)"
              />
              <div className="dl-url-tools">
                {url && (
                  <button
                    type="button"
                    className="ui-icon-button dl-inline-icon-btn"
                    aria-label="Очистить строку ссылки"
                    onClick={() => {
                      onUrlChange('')
                      singleInputRef.current?.focus()
                    }}
                  >
                    <X size={15} aria-hidden="true" />
                  </button>
                )}
                {artistDetected && (
                  <Button
                    size="compact"
                    loading={isLoadingDiscography}
                    onClick={onOpenDiscography}
                  >
                    <Disc3 size={14} aria-hidden="true" />
                    <span>Дискография</span>
                  </Button>
                )}
                <Button
                  size="compact"
                  onClick={() => void handlePasteSingle()}
                  aria-label="Вставить ссылку из буфера"
                >
                  <ClipboardPaste size={14} aria-hidden="true" />
                  <span>Вставить</span>
                </Button>
              </div>
            </div>

            <div className="dl-source-wrap">
              <label htmlFor="dl-single-source" className="sr-only">
                Тип ссылки
              </label>
              <select
                id="dl-single-source"
                className="ui-select"
                value={source}
                onChange={(event) => onSourceChange(event.target.value as SourceOption)}
                aria-label="Тип ссылки"
              >
                <SourceSelectOptions />
              </select>
            </div>

            <div className="dl-submit-group">
              {url.trim() && !artistDetected && (
                <Button
                  onClick={onOpenPreflight}
                  loading={isLoadingPreflight}
                  disabled={isSubmitting}
                >
                  <Eye size={15} aria-hidden="true" />
                  <span>Предпросмотр</span>
                </Button>
              )}
              <Button
                type="submit"
                variant="primary"
                loading={isSubmitting || isLoadingPreflight || isLoadingDiscography}
              >
                <Download size={15} aria-hidden="true" />
                <span>{artistDetected ? 'Открыть дискографию' : 'Скачать'}</span>
              </Button>
            </div>
          </div>
        ) : (
          <div className="dl-batch-box">
            <div className="dl-textarea-wrap">
              <label htmlFor="dl-batch-urls" className="sr-only">
                Список ссылок для пакетного скачивания
              </label>
              <textarea
                id="dl-batch-urls"
                rows={4}
                className="ui-input dl-textarea"
                value={batchText}
                onChange={(event) => onBatchTextChange(event.target.value)}
                placeholder={
                  'Вставьте по одной ссылке на строку:\nhttps://www.deezer.com/album/...\nhttps://music.yandex.ru/album/...\nhttps://soundcloud.com/artist/track\nhttps://music.youtube.com/playlist?list=...\nhttps://artist.bandcamp.com/album/...'
                }
              />
              <div className="dl-textarea-tools">
                {batchText && (
                  <Button
                    size="compact"
                    onClick={() => onBatchTextChange('')}
                    aria-label="Очистить список ссылок"
                  >
                    <X size={14} aria-hidden="true" />
                    <span>Очистить</span>
                  </Button>
                )}
                <Button
                  size="compact"
                  onClick={() => void handlePasteBatch()}
                  aria-label="Вставить ссылки из буфера"
                >
                  <ClipboardPaste size={14} aria-hidden="true" />
                  <span>Вставить</span>
                </Button>
              </div>
            </div>

            <div className="dl-batch-actions">
              <div className="dl-source-wrap">
                <label htmlFor="dl-batch-source" className="sr-only">
                  Тип ссылки
                </label>
                <select
                  id="dl-batch-source"
                  className="ui-select"
                  value={source}
                  onChange={(event) => onSourceChange(event.target.value as SourceOption)}
                  aria-label="Тип ссылки"
                >
                  <SourceSelectOptions />
                </select>
              </div>
              <Button type="submit" variant="primary" loading={isSubmitting}>
                <Download size={15} aria-hidden="true" />
                <span>Добавить в очередь{parsedBatchCount > 0 ? ` (${parsedBatchCount})` : ''}</span>
              </Button>
            </div>
          </div>
        )}
      </form>
    </section>
  )
}
