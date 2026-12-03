export type ApiError = { kind: 'http'; status: number; message: string }
  | { kind: 'network'; message: string }
  | { kind: 'decode'; message: string }
  | { kind: 'aborted'; message: string }

export type ApiResult<T> = { ok: true; data: T } | { ok: false; error: ApiError }

export async function getJson<T>(path: `/${string}`, signal?: AbortSignal): Promise<ApiResult<T>> {
  try {
    const response = await fetch(path, { credentials: 'same-origin', signal })
    if (!response.ok) {
      const body = await response.text()
      let message = body
      if (response.headers.get('content-type')?.includes('application/json')) {
        try { message = (JSON.parse(body) as { error?: string }).error ?? body } catch { /* use raw body */ }
      }
      return { ok: false, error: { kind: 'http', status: response.status, message } }
    }
    try { return { ok: true, data: await response.json() as T } }
    catch { return { ok: false, error: { kind: 'decode', message: 'Некорректный ответ сервера' } } }
  } catch (error) {
    if (error instanceof DOMException && error.name === 'AbortError') {
      return { ok: false, error: { kind: 'aborted', message: 'Запрос отменён' } }
    }
    return { ok: false, error: { kind: 'network', message: 'Сервер недоступен' } }
  }
}
