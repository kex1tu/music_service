import { useEffect, useState } from 'react'
import { RotateCcw, ShieldCheck } from 'lucide-react'
import { getStreamPathUrl, type DownloadJob, type RedownloadResponse } from '../../../shared/api'
import { Button } from '../../../shared/ui/Button'
import { Modal } from '../../../shared/ui/Dialog'
import { Input } from '../../../shared/ui/Input'
import {
  useConfirmRedownloadMutation,
  useStartRedownloadMutation,
} from '../hooks/useDownloaderQueries'
import { formatApiError, getUnconfirmedRedownloadTracks } from '../utils/formatters'

type RedownloadRequestModalProps = {
  open: boolean
  onClose: () => void
  onCreated: (response: RedownloadResponse) => void
}

export function RedownloadRequestModal({
  open,
  onClose,
  onCreated,
}: RedownloadRequestModalProps) {
  const [step, setStep] = useState<'input' | 'confirm'>('input')
  const [path, setPath] = useState('')
  const [type, setType] = useState<'track' | 'album'>('track')
  const [targetUrl, setTargetUrl] = useState('')
  const [pathError, setPathError] = useState<string | undefined>(undefined)
  const [submitError, setSubmitError] = useState<string | null>(null)

  const redownloadMutation = useStartRedownloadMutation()

  useEffect(() => {
    if (!open) {
      setStep('input')
      setPath('')
      setType('track')
      setTargetUrl('')
      setPathError(undefined)
      setSubmitError(null)
    }
  }, [open])

  function handleNextStep() {
    const trimmed = path.trim()
    if (!trimmed) {
      setPathError('Укажите относительный путь в медиатеке')
      return
    }
    setPathError(undefined)
    setSubmitError(null)
    setStep('confirm')
  }

  async function handleExecute(chooseSource: boolean) {
    setSubmitError(null)
    const trimmedPath = path.trim()
    const trimmedUrl = targetUrl.trim()
    const res = await redownloadMutation.mutateAsync({
      path: trimmedPath,
      type,
      ...(type === 'track' && trimmedUrl ? { target_url: trimmedUrl } : {}),
      choose_source: chooseSource,
      delete_existing: false,
    })

    if (!res.ok) {
      setSubmitError(formatApiError(res.error, 'Не удалось создать задачу повторной загрузки'))
      return
    }

    onCreated(res.data)
    onClose()
  }

  return (
    <Modal
      open={open}
      onOpenChange={(nextOpen) => {
        if (!nextOpen && !redownloadMutation.isPending) {
          onClose()
        }
      }}
      title="Безопасная повторная загрузка"
      description="Текущие файлы медиатеки сохраняются до отдельного подтверждения замены."
      preventClose={redownloadMutation.isPending}
    >
      {step === 'input' ? (
        <div className="dl-picker-body">
          <Input
            id="redownload-path"
            label="Относительный путь файла или папки альбома в медиатеке"
            placeholder="Например: Artist - Album/01. Track.mp3 или Artist - Album"
            value={path}
            error={pathError}
            onChange={(event) => {
              setPath(event.target.value)
              if (pathError) setPathError(undefined)
            }}
          />

          <label className="dl-field-label">
            <span>Тип объекта</span>
            <select
              className="ui-select"
              value={type}
              onChange={(event) => setType(event.target.value as 'track' | 'album')}
            >
              <option value="track">Одиночный трек</option>
              <option value="album">Альбом / папка</option>
            </select>
          </label>

          {type === 'track' && (
            <Input
              id="redownload-target-url"
              label="Явный URL аудиоисточника (необязательно)"
              placeholder="https://soundcloud.com/... или YouTube / Bandcamp"
              value={targetUrl}
              onChange={(event) => setTargetUrl(event.target.value)}
            />
          )}

          <div className="dl-modal-footer">
            <Button onClick={onClose}>Отмена</Button>
            <Button variant="primary" onClick={handleNextStep}>
              Продолжить к подтверждению
            </Button>
          </div>
        </div>
      ) : (
        <div className="dl-picker-body">
          <div className="dl-notice-box" role="status">
            <strong>Подтверждение повторной загрузки</strong>
            <p>
              Объект: <code>{path.trim()}</code> ({type === 'album' ? 'Альбом / релиз' : 'Трек'})
            </p>
            <p>
              Исходные файлы в медиатеке не удаляются. После загрузки вы сможете прослушать новую версию и отдельно подтвердить замену.
            </p>
          </div>

          {submitError && (
            <div className="dl-alert-box" role="alert">
              <p>{submitError}</p>
            </div>
          )}

          <div className="dl-modal-footer">
            <Button onClick={() => setStep('input')} disabled={redownloadMutation.isPending}>
              Назад
            </Button>
            <div className="dl-action-row">
              {type === 'track' && (
                <Button
                  loading={redownloadMutation.isPending}
                  onClick={() => void handleExecute(true)}
                >
                  Выбрать другой источник
                </Button>
              )}
              <Button
                variant="primary"
                loading={redownloadMutation.isPending}
                onClick={() => void handleExecute(false)}
              >
                <RotateCcw size={14} aria-hidden="true" />
                <span>Скачать заново</span>
              </Button>
            </div>
          </div>
        </div>
      )}
    </Modal>
  )
}

type RedownloadConfirmModalProps = {
  job: DownloadJob | null
  onClose: () => void
  onConfirmed: (appliedCount: number) => void
}

export function RedownloadConfirmModal({
  job,
  onClose,
  onConfirmed,
}: RedownloadConfirmModalProps) {
  const [selectedIds, setSelectedIds] = useState<string[]>([])
  const [trackErrors, setTrackErrors] = useState<Record<string, string>>({})
  const [submitError, setSubmitError] = useState<string | null>(null)

  const confirmMutation = useConfirmRedownloadMutation()
  const unconfirmedTracks = getUnconfirmedRedownloadTracks(job)

  useEffect(() => {
    if (!job) {
      setSelectedIds([])
      setTrackErrors({})
      setSubmitError(null)
      return
    }
    const nextTracks = getUnconfirmedRedownloadTracks(job)
    setSelectedIds(nextTracks.map((t) => t.track_id))
    setTrackErrors({})
    setSubmitError(null)
  }, [job])

  function toggleTrack(trackId: string) {
    setSelectedIds((prev) =>
      prev.includes(trackId) ? prev.filter((id) => id !== trackId) : [...prev, trackId],
    )
  }

  async function handleConfirm() {
    if (!job || selectedIds.length === 0) {
      return
    }
    setSubmitError(null)
    const res = await confirmMutation.mutateAsync({
      jobId: job.id,
      payload: { track_ids: selectedIds },
    })

    if (!res.ok) {
      setSubmitError(formatApiError(res.error, 'Не удалось подтвердить замену дорожек'))
      return
    }

    const applied = res.data.results.filter((item) => !item.error)
    const failed = res.data.results.filter((item) => Boolean(item.error))

    if (failed.length > 0) {
      const nextErrors: Record<string, string> = {}
      for (const item of failed) {
        if (item.error) {
          nextErrors[item.track_id] = item.error
        }
      }
      setTrackErrors(nextErrors)
      const appliedSet = new Set(applied.map((item) => item.track_id))
      setSelectedIds((prev) => prev.filter((id) => !appliedSet.has(id)))
      if (applied.length > 0) {
        onConfirmed(applied.length)
      }
      return
    }

    onConfirmed(applied.length)
    onClose()
  }

  return (
    <Modal
      open={Boolean(job)}
      onOpenChange={(nextOpen) => {
        if (!nextOpen && !confirmMutation.isPending) {
          onClose()
        }
      }}
      title="Подтверждение замены файлов"
      description="Выбранные дорожки заменят текущие файлы в медиатеке. Недостающие дорожки будут добавлены в релиз."
      preventClose={confirmMutation.isPending}
    >
      {job && (
        <div className="dl-picker-body">
          {unconfirmedTracks.length === 0 ? (
            <div className="dl-empty-box">Нет готовых дорожек, ожидающих подтверждения замены.</div>
          ) : (
            <ul className="dl-confirm-list">
              {unconfirmedTracks.map((track) => {
                const checked = selectedIds.includes(track.track_id)
                const err = trackErrors[track.track_id]
                return (
                  <li key={track.track_id} className="dl-confirm-item">
                    <label className="dl-checkbox-label">
                      <input
                        type="checkbox"
                        checked={checked}
                        disabled={confirmMutation.isPending}
                        onChange={() => toggleTrack(track.track_id)}
                      />
                      <span>{track.title}</span>
                    </label>
                    {track.converted_path && (
                      <audio
                        controls
                        preload="none"
                        className="dl-inline-audio"
                        src={getStreamPathUrl(track.converted_path)}
                        aria-label={`Прослушать ${track.title}`}
                      />
                    )}
                    {err && (
                      <p className="dl-inline-error" role="alert">
                        {err}
                      </p>
                    )}
                  </li>
                )
              })}
            </ul>
          )}

          {submitError && (
            <div className="dl-alert-box" role="alert">
              <p>{submitError}</p>
            </div>
          )}

          <div className="dl-modal-footer">
            <Button onClick={onClose} disabled={confirmMutation.isPending}>
              Отмена
            </Button>
            <Button
              variant="primary"
              loading={confirmMutation.isPending}
              disabled={confirmMutation.isPending || selectedIds.length === 0}
              onClick={() => void handleConfirm()}
            >
              <ShieldCheck size={14} aria-hidden="true" />
              <span>Принять выбранные ({selectedIds.length})</span>
            </Button>
          </div>
        </div>
      )}
    </Modal>
  )
}
