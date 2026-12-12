import { useEffect, useRef, useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useAuditWrite } from './useAuditWrite'
import { useConfirm } from '../../shared/ui/ConfirmProvider'
import {
  auditApi,
  auditError,
  type CensorshipItem,
  type CensorshipRuns,
  type CensorshipRun,
} from '../../shared/api'

const verdicts: Record<string, string> = {
  not_checked: 'Не проверен',
  insufficient_data: 'Недостаточно данных',
  suspected: 'Подозрение',
  checked_words_preserved: 'В проверенных местах слова сохранены',
}
const decisions = [
  { value: 'confirmed_censored', label: 'Цензура подтверждена' },
  { value: 'cleared', label: 'Подозрение отклонено' },
  { value: 'uncertain', label: 'Не уверен' },
]

function CensorshipRow({
  item,
  onSave,
  onRelink,
  busy,
  onPrevious,
}: {
  onPrevious: (runID: string) => void
  item: CensorshipItem
  onSave: (id: number, decision: string, note: string, audioHash: string, referenceHash: string) => void
  onRelink: (id: number, role: 'target' | 'reference', path: string) => void
  busy: boolean
}) {
  const [decision, setDecision] = useState(item.manual_decision ?? '')
  const [note, setNote] = useState(item.manual_note ?? '')
  const fragment = useRef<{
    player: HTMLAudioElement
    start: number
    end: number
    waitingForMetadata: boolean
  } | null>(null)
  const [relinkRole, setRelinkRole] = useState<'target' | 'reference' | null>(
    null,
  )
  const [relinkPath, setRelinkPath] = useState('')
  const [audioError, setAudioError] = useState(false)
  const [referenceError, setReferenceError] = useState(false)
  const audioRef = useRef<HTMLAudioElement>(null)
  const referenceAudioRef = useRef<HTMLAudioElement>(null)
  useEffect(() => {
    setDecision(item.manual_decision ?? '')
    setNote(item.manual_note ?? '')
  }, [item.id, item.manual_decision, item.manual_note])
  function playbackFailed(player: HTMLAudioElement) {
    if (fragment.current?.player === player) fragment.current = null
    if (player === referenceAudioRef.current) setReferenceError(true)
    else if (player === audioRef.current) setAudioError(true)
  }

  function startFragment(player: HTMLAudioElement) {
    const request = fragment.current
    if (!request || request.player !== player || !request.waitingForMetadata) return
    request.waitingForMetadata = false
    try {
      if (!Number.isFinite(player.duration) || request.start >= player.duration) {
        playbackFailed(player)
        return
      }
      player.currentTime = request.start
      void player.play().catch(() => {
        if (fragment.current === request) playbackFailed(player)
      })
    } catch {
      playbackFailed(player)
    }
  }

  function listen(start: number, end: number, reference = false) {
    const player = reference ? referenceAudioRef.current : audioRef.current
    if (!player) return
    const other = reference ? audioRef.current : referenceAudioRef.current
    other?.pause()
    player.pause()
    fragment.current = { player, start, end, waitingForMetadata: true }
    if (reference) setReferenceError(false)
    else setAudioError(false)
    if (player.readyState >= HTMLMediaElement.HAVE_METADATA) {
      startFragment(player)
    } else {
      // Keep unused rows lazy; request metadata only for the selected player.
      player.preload = 'metadata'
      player.load()
    }
  }

  function stopFragment(player: HTMLAudioElement) {
    const request = fragment.current
    if (
      request?.player === player &&
      !request.waitingForMetadata &&
      !player.seeking &&
      player.currentTime >= request.end
    ) {
      player.pause()
      fragment.current = null
    }
  }
  return (
    <li className="audit-row">
      <div className="audit-row-main">
        <div>
          <strong className="audit-path">
            {item.current_path || item.path}
          </strong>
          <span
            className={
              item.verdict === 'suspected' ? 'audit-review' : item.verdict === 'checked_words_preserved' ? 'audit-safe' : 'audit-info'
            }
          >
            {verdicts[item.verdict ?? ''] || item.verdict}
          </span>
          <small>
            {item.result?.coverage || 'Область проверки не указана'} ·{' '}
            {item.result?.algorithm || 'алгоритм не указан'}
          </small>
          {item.error && <small role="alert">{item.error}</small>}
        </div>
      </div>
      {(item.result?.limitations ?? []).length > 0 && (
        <p>Ограничения: {item.result?.limitations?.join('; ')}</p>
      )}
      {(item.result?.evidence ?? []).length > 0 && (
        <ul className="audit-evidence">
          {item.result?.evidence?.map((evidence, index) => (
            <li key={index}>
              <button
                type="button"
                onClick={() => listen(evidence.start, evidence.end)}
                aria-label={`Слушать фрагмент ${index + 1}`}
              >
                ▶{' '}
                <span className="audit-number">
                  {evidence.start}–{evidence.end} с
                </span>
              </button>{' '}
              {evidence.reference && item.result?.reference_audio_hash && <button type="button" onClick={() => listen(evidence.start, evidence.end, true)} aria-label={`Слушать эталон ${index + 1}`}>Эталон</button>}{' '}
              · {evidence.kind}
              {evidence.expected && (
                <small>Ожидалось: {evidence.expected}</small>
              )}
              {evidence.heard && <small>Услышано: {evidence.heard}</small>}
            </li>
          ))}
        </ul>
      )}
      {item.id && (
        <audio
          ref={audioRef}
          controls
          preload="none"
          src={auditApi.audioUrl(item.id, false, item.result?.audio_hash)}
          onError={(event) => playbackFailed(event.currentTarget)}
          onLoadedMetadata={(event) => startFragment(event.currentTarget)}
          onTimeUpdate={(event) => stopFragment(event.currentTarget)}
          aria-label={`Фрагмент ${item.path}`}
        />
      )}
      {item.id && item.result?.reference_audio_hash && (
        <audio
          ref={referenceAudioRef}
          controls
          preload="none"
          src={auditApi.audioUrl(item.id, true, item.result?.reference_audio_hash)}
          onError={(event) => playbackFailed(event.currentTarget)}
          onLoadedMetadata={(event) => startFragment(event.currentTarget)}
          onTimeUpdate={(event) => stopFragment(event.currentTarget)}
          aria-label={`Эталон ${item.path}`}
        />
      )}
      {audioError && <small role="alert">Проверенная аудиозапись недоступна или изменилась. Укажите актуальный файл; сохранённое решение не удаляется.</small>}
      {referenceError && <small role="alert">Аудио эталона недоступно или изменилось. Укажите актуальный эталон.</small>}
      {item.state === 'done' && (
        <div className="audit-actions">
          <button
            type="button"
            disabled={busy}
            onClick={() => {
              setRelinkRole('target')
              setRelinkPath(item.current_path || item.path || '')
            }}
          >
            Указать файл
          </button>
          {item.result?.reference_audio_hash && (
            <button
              type="button"
              disabled={busy}
              onClick={() => {
                setRelinkRole('reference')
                setRelinkPath(item.current_reference || item.reference || '')
              }}
            >
              Указать эталон
            </button>
          )}
        </div>
      )}
      {relinkRole && (
        <div className="audit-relink">
          <label>
            Новый относительный путь к MP3
            <input
              value={relinkPath}
              onChange={(event) => setRelinkPath(event.target.value)}
            />
          </label>
          <button
            disabled={busy || !relinkPath.trim()}
            onClick={() => {
              if (item.id) onRelink(item.id, relinkRole, relinkPath.trim())
              setRelinkRole(null)
            }}
          >
            Привязать
          </button>
          <button type="button" onClick={() => setRelinkRole(null)}>
            Отмена
          </button>
        </div>
      )}
      <div className="audit-decision">
        <label>
          Решение{' '}
          <select
            value={decision}
            onChange={(event) => setDecision(event.target.value)}
          >
            <option value="">Без решения</option>
            {decisions.map((choice) => (
              <option key={choice.value} value={choice.value}>
                {choice.label}
              </option>
            ))}
          </select>
        </label>
        <label>
          Примечание{' '}
          <input
            value={note}
            onChange={(event) => setNote(event.target.value)}
            maxLength={2000}
          />
        </label>
        <button
          disabled={busy || !item.id || (Boolean(decision) && (item.state !== 'done' || !item.result?.audio_hash || audioError || referenceError))}
          onClick={() => item.id && onSave(item.id, decision, note, item.result?.audio_hash ?? '', item.result?.reference_audio_hash ?? '')}
        >
          Сохранить решение
        </button>
      </div>
      {item.previous_decision && <p className="audit-info">
        Предыдущее решение: {decisions.find((choice) => choice.value === item.previous_decision?.decision)?.label ?? item.previous_decision.decision}
        {' · '}{item.previous_decision.decided_at}
        {item.previous_decision.run_id && <button type="button" onClick={() => item.previous_decision?.run_id && onPrevious(item.previous_decision.run_id)}>Открыть запуск</button>}
      </p>}
      {item.manual_decision && item.decision_verified === false && <p className="audit-review" role="status">Сохранённое решение устарело после изменения аудио. Прослушайте запись и подтвердите решение снова.</p>}
      {item.manual_decision && item.decision_verified && <small>Ручное решение подтверждено для текущего аудио.</small>}
      {!item.result?.audio_hash && (
        <small>Решение доступно после завершения проверки с аудиохэшем.</small>
      )}
    </li>
  )
}

export function CensorshipPanel({ visible }: { visible: boolean }) {
  const qc = useQueryClient()
  const [runID, setRunID] = useState('')
  const [folder, setFolder] = useState('')
  const [paths, setPaths] = useState('')
  const [referencesText, setReferencesText] = useState('')
  const [provider, setProvider] = useState('local')
  const [olderRuns, setOlderRuns] = useState<CensorshipRun[]>([])
  const [olderCursor, setOlderCursor] = useState<string | null>(null)
  const [itemsOffset, setItemsOffset] = useState(0)
  const write = useAuditWrite()
  const busy = write.busy
  const [message, setMessage] = useState('')
  const activeWasRunning = useRef(false)
  const lastRuns = useRef<CensorshipRuns | null>(qc.getQueryData<CensorshipRuns>(['audit', 'last-success', 'censorship', '']) ?? null)
  const runs = useQuery({
    queryKey: ['audit', 'censorship', 'runs', runID],
    queryFn: async ({ signal }) => {
      const result = await auditApi.censorshipRuns(runID || undefined, signal)
      if (result.ok) {
        lastRuns.current = result.data
        qc.setQueryData(['audit', 'last-success', 'censorship', runID], result.data)
      }
      return result
    },
    retry: false,
    refetchInterval: (query) =>
      query.state.data?.ok && !query.state.data.data.active ? 15000 : 3000,
  })
  const confirmAction = useConfirm()
  const data = runs.data?.ok ? runs.data.data : lastRuns.current
  const selected = runID || (data?.runs?.[0]?.id ?? '')
  const items = useQuery({
    queryKey: ['audit', 'censorship', 'items', selected, itemsOffset],
    queryFn: ({ signal }) =>
      auditApi.censorshipItems(selected, itemsOffset, signal),
    enabled: Boolean(selected) && visible,
    retry: false,
    refetchInterval: (runs.data?.ok ? runs.data.data.active : true) ? 3000 : false,
  })

  async function act(
    label: string,
    request: () => Promise<{
      ok: boolean
      data?: unknown
      error?: { message: string }
    }>,
    confirm?: string,
  ) {
    if (write.isBusy()) return
    if (confirm && !await confirmAction({ title: label, message: confirm, confirmLabel: 'Подтвердить', destructive: true })) return
    await write.execute(async () => {
    setMessage('')
    const result = await request()
    setMessage(
      result.ok
        ? `${label}: выполнено`
        : `${label}: ${result.error?.message ?? 'ошибка'}`,
    )
    }, (error) => setMessage(`${label}: ${error}`))
  }
  useEffect(() => {
    if (data?.active) activeWasRunning.current = true
    else if (runs.data?.ok && data && activeWasRunning.current) {
      activeWasRunning.current = false
      void qc.invalidateQueries({ queryKey: ['audit', 'censorship', 'items'] })
    }
  }, [data, runs.data, qc])
  const allRuns = [...(data?.runs ?? []), ...olderRuns]
  const current =
    data?.selected_run?.id === selected
      ? data.selected_run
      : allRuns.find((run) => run.id === selected)
  function parseReferences(): Record<string, string> | null {
    const references: Record<string, string> = {}
    for (const line of referencesText
      .split('\n')
      .map((value) => value.trim())
      .filter(Boolean)) {
      const parts = line.split(' => ')
      if (parts.length !== 2 || !parts[0] || !parts[1]) {
        setMessage('Эталон: путь трека => путь эталона')
        return null
      }
      references[parts[0]] = parts[1]
    }
    return references
  }
  if (!visible) return null
  return (
    <div className="audit-category">
      <div className="audit-section-head">
        <h2>Аудит цензуры</h2>
        <p>
          Подозрения помогают выбрать фрагменты для прослушивания. Проверка не
          доказывает отсутствие изменений во всём треке.
        </p>
      </div>
      {message && (
        <p role="status" className="audit-message">
          {message}
        </p>
      )}
      {(runs.isPending || (selected && items.isPending)) && <p role="status">Загружаем результаты аудита цензуры…</p>}
      {auditError(runs.data) && <p role="alert">{auditError(runs.data)}</p>}
      {auditError(items.data) && <p role="alert">{auditError(items.data)}</p>}
      <div className="audit-censorship-form">
        <label>
          Папка (пусто — вся медиатека)
          <input
            value={folder}
            onChange={(event) => setFolder(event.target.value)}
            placeholder="Исполнитель/Альбом"
          />
        </label>
        <label>
          Провайдер{' '}
          <select
            value={provider}
            onChange={(event) => setProvider(event.target.value)}
          >
            {(data?.providers ?? ['local']).map((item) => (
              <option key={item} value={item}>
                {item}
              </option>
            ))}
          </select>
        </label>
        <label>
          Отдельные MP3, по одному на строку
          <textarea
            rows={3}
            value={paths}
            onChange={(event) => setPaths(event.target.value)}
            placeholder="Artist/Album/Track.mp3"
          />
        </label>
        <label>
          Эталоны: путь трека =&gt; путь эталона
          <textarea
            rows={3}
            value={referencesText}
            onChange={(event) => setReferencesText(event.target.value)}
          />
        </label>
        <button
          disabled={busy || !runs.data?.ok || data?.active}
          onClick={() => {
            const references = parseReferences()
            if (!references) return
            void act(
              'Запуск проверки',
              async () => {
                const result = await auditApi.startCensorship(
                  folder.trim(),
                  paths
                    .split('\n')
                    .map((path) => path.trim())
                    .filter(Boolean),
                  references,
                  provider,
                )
                if (result.ok) {
                  activeWasRunning.current = true
                  setRunID(result.data.id)
                  setItemsOffset(0)
                }
                return result
              },
              `Проверить ${paths.trim() ? 'указанные файлы' : folder.trim() ? `папку ${folder.trim()}` : 'всю медиатеку'} без изменения MP3/LRC?`,
            )
          }}
        >
          Начать проверку
        </button>
      </div>
      <p>
        Облачные провайдеры доступны только при настроенном доступе и квоте.
        Платного резервного этапа нет.
      </p>
      {provider !== 'local' && (
        <p className="audit-review">
          Аудиофрагменты будут переданы провайдеру {provider}; при исчерпании
          квоты обработка остановится.
        </p>
      )}
      {data?.quota
        .filter((quota) => quota.provider === provider)
        .map((quota) => (
          <p className="audit-number" key={quota.provider}>
            {quota.day} UTC · зарезервировано {quota.reserved_seconds} из{' '}
            {quota.limit_seconds} с · осталось {quota.remaining_seconds} с
          </p>
        ))}
      <div className="audit-run-toolbar">
        <label>
          Запуск{' '}
          <select
            value={selected}
            onChange={(event) => {
              setRunID(event.target.value)
              setItemsOffset(0)
            }}
          >
            <option value="">Выберите запуск</option>
            {allRuns.map((run) => (
              <option key={run.id} value={run.id}>
                {run.created_at} · {run.state} · {run.id}
              </option>
            ))}
          </select>
        </label>
        {current && (
          <span className="audit-number">
            {current.done ?? 0} / {current.total ?? 0} · ошибок{' '}
            {current.errors ?? 0}
          </span>
        )}
        {(olderCursor ?? data?.next_cursor) && (
          <button
            disabled={busy}
            onClick={() =>
              void act('Старые запуски', async () => {
                const result = await auditApi.censorshipRuns(
                  undefined,
                  undefined,
                  olderCursor ?? data?.next_cursor,
                )
                if (result.ok) {
                  setOlderRuns((prior) => [
                    ...prior,
                    ...(result.data.runs ?? []).filter(
                      (run) => !prior.some((old) => old.id === run.id),
                    ),
                  ])
                  setOlderCursor(result.data.next_cursor ?? '')
                }
                return result
              })
            }
          >
            Более ранние запуски
          </button>
        )}
      </div>
      {current && (
        <div className="audit-actions">
          {['running', 'queued'].includes(current.state ?? '') && (
            <button
              disabled={busy}
              onClick={() =>
                void act('Пауза', () =>
                  auditApi.controlCensorship(selected, 'pause'),
                )
              }
            >
              Пауза
            </button>
          )}
          {['paused', 'waiting'].includes(current.state ?? '') && (
            <button
              disabled={busy}
              onClick={() =>
                void act('Продолжение', () =>
                  auditApi.controlCensorship(selected, 'resume'),
                )
              }
            >
              Продолжить
            </button>
          )}
          {['completed', 'error', 'cancelled'].includes(
            current.state ?? '',
          ) && (
            <button
              disabled={busy}
              onClick={() =>
                void act('Повторить ошибки', () =>
                  auditApi.controlCensorship(selected, 'retry'),
                )
              }
            >
              Повторить ошибки
            </button>
          )}
          {['running', 'paused', 'queued', 'waiting'].includes(
            current.state ?? '',
          ) && (
            <button
              disabled={busy}
              onClick={() =>
                void act(
                  'Отмена',
                  () => auditApi.controlCensorship(selected, 'cancel'),
                  'Отменить этот запуск аудита?',
                )
              }
            >
              Отменить
            </button>
          )}
        </div>
      )}
      <ul className="audit-list">
        {(items.data?.ok ? (items.data.data.items ?? []) : []).map((item) => (
          <CensorshipRow
            key={`${item.id}:${item.result?.audio_hash ?? ''}:${item.result?.reference_audio_hash ?? ''}:${item.current_path ?? ''}:${item.current_reference ?? ''}`}
            item={item}
            busy={busy}
            onPrevious={(id) => { setRunID(id); setItemsOffset(0) }}
            onSave={(id, decision, note, audioHash, referenceHash) =>
              void act('Ручное решение', () =>
                auditApi.decideCensorship(id, decision, note, audioHash, referenceHash),
              )
            }
            onRelink={(id, role, path) =>
              void act('Привязка аудио', () =>
                auditApi.relinkCensorshipAudio(id, role, path),
              )
            }
          />
        ))}
      </ul>
      <div className="audit-pages">
        <button
          disabled={!itemsOffset}
          onClick={() => setItemsOffset(Math.max(0, itemsOffset - 100))}
        >
          Назад
        </button>
        <span className="audit-number">
          {items.data?.ok && items.data.data.items?.length ? itemsOffset + 1 : 0}–
          {itemsOffset +
            (items.data?.ok ? (items.data.data.items?.length ?? 0) : 0)}
        </span>
        <button
          disabled={
            !items.data?.ok || (items.data.data.items?.length ?? 0) < 100
          }
          onClick={() => setItemsOffset(itemsOffset + 100)}
        >
          Далее
        </button>
      </div>
      {items.data?.ok && !items.data.data.items?.length && (
        <p>В этом запуске пока нет записей.</p>
      )}
    </div>
  )
}
