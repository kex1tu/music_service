import { useCallback, useEffect, useRef, useState } from 'react'
import { downloadsApi } from '../../../shared/api'
import { formatApiError } from '../utils/formatters'

export function useAudioPreview() {
  const [previewingUrl, setPreviewingUrl] = useState<string | null>(null)
  const [loadingUrl, setLoadingUrl] = useState<string | null>(null)
  const [previewError, setPreviewError] = useState<string | null>(null)

  const audioRef = useRef<HTMLAudioElement | null>(null)
  const objectUrlRef = useRef<string | null>(null)
  const abortRef = useRef<AbortController | null>(null)

  const stopPreview = useCallback(() => {
    abortRef.current?.abort()
    abortRef.current = null
    if (audioRef.current) {
      audioRef.current.pause()
      audioRef.current.removeAttribute('src')
      audioRef.current.load()
      audioRef.current = null
    }
    if (objectUrlRef.current) {
      URL.revokeObjectURL(objectUrlRef.current)
      objectUrlRef.current = null
    }
    setPreviewingUrl(null)
    setLoadingUrl(null)
  }, [])

  useEffect(() => stopPreview, [stopPreview])

  const togglePreview = useCallback(
    async (targetUrl: string) => {
      if (!targetUrl) {
        return
      }
      if (previewingUrl === targetUrl || loadingUrl === targetUrl) {
        stopPreview()
        return
      }

      stopPreview()
      setPreviewError(null)
      setLoadingUrl(targetUrl)

      const controller = new AbortController()
      abortRef.current = controller

      const result = await downloadsApi.fetchPreviewAudio(targetUrl, controller.signal)
      if (controller.signal.aborted) {
        return
      }

      if (!result.ok) {
        setLoadingUrl(null)
        if (result.error.kind !== 'aborted') {
          setPreviewError(formatApiError(result.error, 'Не удалось загрузить предпрослушивание'))
        }
        return
      }

      const objectUrl = URL.createObjectURL(result.data.blob)
      objectUrlRef.current = objectUrl

      if (typeof Audio === 'undefined') {
        setLoadingUrl(null)
        setPreviewingUrl(targetUrl)
        return
      }

      const audio = new Audio(objectUrl)
      audioRef.current = audio
      audio.onended = () => {
        if (audioRef.current === audio && !controller.signal.aborted) stopPreview()
      }
      audio.onerror = () => {
        if (audioRef.current !== audio || controller.signal.aborted) return
        setPreviewError('Ошибка воспроизведения фрагмента')
        stopPreview()
      }

      setLoadingUrl(null)
      setPreviewingUrl(targetUrl)
      try {
        await audio.play()
      } catch {
        if (audioRef.current !== audio || controller.signal.aborted) return
        setPreviewError('Браузер заблокировал воспроизведение или формат не поддерживается')
        stopPreview()
      }
    },
    [loadingUrl, previewingUrl, stopPreview],
  )

  return {
    previewingUrl,
    loadingUrl,
    previewError,
    clearPreviewError: () => setPreviewError(null),
    togglePreview,
    stopPreview,
  }
}
