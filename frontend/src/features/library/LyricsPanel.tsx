import { useEffect, useRef, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { libraryApi, type TrackTags } from '../../shared/api'
import { useConfirm } from '../../shared/ui/ConfirmProvider'

export function LyricsPanel({ track, onMessage, onDirtyChange }: { track: TrackTags | null; onMessage: (message: string) => void; onDirtyChange: (dirty: boolean) => void }) {
  const path = track?.path ?? ''
  const activePathRef = useRef(path)
  const draftRevision = useRef(0)
  useEffect(() => {
    activePathRef.current = path
    return () => { activePathRef.current = '' }
  }, [path])
  const client = useQueryClient()
  const confirm = useConfirm()
  const [content, setContent] = useState('')
  const [kind, setKind] = useState<'lrc' | 'txt'>('txt')
  const [dirty, setDirty] = useState(false)
  const lyrics = useQuery({ queryKey: ['library', 'lyrics', path], queryFn: ({ signal }) => libraryApi.lyrics(path, signal), enabled: Boolean(path), retry: false })
  const search = useMutation({ mutationFn: () => libraryApi.searchLyrics(track?.artist ?? '', track?.title ?? '', track?.album ?? '', Math.round(track?.duration ?? 0)) })
  const save = useMutation({ mutationFn: (draft: { path: string; content: string; kind: 'lrc' | 'txt' }) => libraryApi.saveLyrics(draft.path, draft.content, draft.kind) })
  const remove = useMutation({ mutationFn: () => libraryApi.deleteLyrics(path) })
  useEffect(() => onDirtyChange(dirty), [dirty, onDirtyChange])
  useEffect(() => {
    if (!lyrics.data?.ok || dirty) return
    setContent(lyrics.data.data.content ?? lyrics.data.data.lyrics ?? '')
    setKind(lyrics.data.data.kind === 'lrc' ? 'lrc' : 'txt')
    setDirty(false)
  }, [lyrics.data, path, dirty])

  async function saveLyrics() {
    const revision = draftRevision.current
    const result = await save.mutateAsync({ path, content, kind })
    if (!result.ok) {
      if (activePathRef.current === path) onMessage(`Текст не сохранён: ${result.error.message}`)
      return
    }
    // Preserve a newer draft if the user continued editing while POST was in flight.
    if (activePathRef.current === path && draftRevision.current === revision) setDirty(false)
    await client.invalidateQueries({ queryKey: ['library', 'lyrics', path] })
    if (activePathRef.current === path) onMessage('Текст сохранён рядом с MP3.')
  }

  async function deleteLyrics() {
    if (!await confirm({ title: 'Удалить внешний текст?', message: 'Удалить внешний текст этой дорожки?', confirmLabel: 'Удалить', destructive: true })) return
    const result = await remove.mutateAsync()
    if (!result.ok) { onMessage(`Не удалось удалить текст: ${result.error.message}`); return }
    await client.invalidateQueries({ queryKey: ['library', 'lyrics', path] })
    onMessage('Внешний текст удалён.')
  }

  return <section className="tag-side-panel" aria-label="Текст песни"><h3>Внешний текст</h3><p>Текст хранится в `.lrc` или `.txt` рядом с MP3 и не встраивается в теги.</p>
    {!track && <p>Выберите дорожку.</p>}
    {track && <>
      {lyrics.isPending && <p>Читаем текст…</p>}
      {lyrics.data && !lyrics.data.ok && <p role="alert">{lyrics.data.error.message}</p>}
      <label>Формат <select value={kind} disabled={!lyrics.data?.ok} onChange={(event) => { draftRevision.current++; setKind(event.target.value as 'lrc' | 'txt'); setDirty(true) }}><option value="txt">Обычный .txt</option><option value="lrc">Синхронный .lrc</option></select></label>
      <label>Текст <textarea rows={9} value={content} disabled={!lyrics.data?.ok} onChange={(event) => { draftRevision.current++; setContent(event.target.value); setDirty(true) }} placeholder="Вставьте текст или найдите в каталоге"/></label>
      <div className="tag-panel-actions"><button type="button" onClick={() => { const requestedPath = path; const revision = draftRevision.current; void search.mutateAsync().then((result) => { if (activePathRef.current !== requestedPath || draftRevision.current !== revision) return; if (!result.ok) { onMessage(result.error.message); return } const found = result.data.content ?? result.data.lyrics ?? ''; if (!found) { onMessage('Текст не найден.'); return } draftRevision.current++; setContent(found); setKind(result.data.synced ? 'lrc' : 'txt'); setDirty(true) }) }} disabled={!lyrics.data?.ok || search.isPending}>Найти текст</button><button type="button" onClick={() => void saveLyrics()} disabled={!lyrics.data?.ok || !dirty || save.isPending}>Сохранить текст</button><button type="button" onClick={() => void deleteLyrics()} disabled={remove.isPending || !lyrics.data?.ok || lyrics.data.data.kind === 'none'}>Удалить текст</button></div>
    </>}
  </section>
}
