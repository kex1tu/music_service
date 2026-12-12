export type ApiError =
  | { kind: 'unauthorized'; status: 401; message: string; detail?: string }
  | { kind: 'http'; status: number; message: string; detail?: string; code?: number }
  | { kind: 'server'; status: number; message: string; detail?: string; code?: number }
  | { kind: 'network'; message: string }
  | { kind: 'decode'; message: string; contentType?: string }
  | { kind: 'aborted'; message: string }

export type UnauthorizedError = Extract<ApiError, { kind: 'unauthorized' }>
export type UnauthorizedHandler = (error: UnauthorizedError) => void

export type ParsedErrorBody = {
  message: string
  detail?: string
  code?: number
}

let unauthorizedHandler: UnauthorizedHandler | null = null

export function registerUnauthorizedHandler(handler: UnauthorizedHandler | null): () => void {
  unauthorizedHandler = handler
  return () => {
    if (unauthorizedHandler === handler) {
      unauthorizedHandler = null
    }
  }
}

export function notifyUnauthorized(error: UnauthorizedError): void {
  unauthorizedHandler?.(error)
}

export function isAbortError(error: unknown, signal?: AbortSignal): boolean {
  if (signal?.aborted) {
    return true
  }
  if (error instanceof DOMException && error.name === 'AbortError') {
    return true
  }
  return typeof error === 'object' && error !== null && 'name' in error && error.name === 'AbortError'
}

function readOptionalString(record: Record<string, unknown>, key: string): string | undefined {
  const value = record[key]
  if (typeof value !== 'string') {
    return undefined
  }
  const trimmed = value.trim()
  return trimmed.length > 0 ? trimmed : undefined
}

function readOptionalNumber(record: Record<string, unknown>, key: string): number | undefined {
  const value = record[key]
  return typeof value === 'number' && Number.isFinite(value) ? value : undefined
}

export async function parseErrorPayload(
  response: Response,
  signal?: AbortSignal,
): Promise<ParsedErrorBody> {
  const fallback = `HTTP ${response.status}`
  let raw = ''
  try {
    raw = (await response.text()).trim()
  } catch (error) {
    if (isAbortError(error, signal)) {
      throw error
    }
    return { message: fallback }
  }
  if (signal?.aborted) {
    throw new DOMException('Aborted', 'AbortError')
  }

  if (!raw) {
    return { message: fallback }
  }

  const contentType = response.headers.get('content-type')?.toLowerCase() ?? ''
  // Backend auth.Middleware and AuthHandler.Login call http.Error with a JSON string in text/plain.
  const mayContainJson = contentType.includes('application/json') || raw.startsWith('{')
  if (mayContainJson) {
    try {
      const parsed: unknown = JSON.parse(raw)
      if (typeof parsed === 'object' && parsed !== null && !Array.isArray(parsed)) {
        const record = parsed as Record<string, unknown>
        const errorText = readOptionalString(record, 'error')
        const messageText = readOptionalString(record, 'message')
        const detailText = readOptionalString(record, 'detail')
        const code = readOptionalNumber(record, 'code')
        return {
          message: errorText ?? messageText ?? detailText ?? raw,
          ...(detailText && detailText !== (errorText ?? messageText) ? { detail: detailText } : {}),
          ...(code !== undefined ? { code } : {}),
        }
      }
    } catch {
      // Non-JSON text/plain falls through to raw body message.
    }
  }

  return { message: raw }
}

export function classifyHttpError(status: number, parsed: ParsedErrorBody): ApiError {
  if (status === 401) {
    return {
      kind: 'unauthorized',
      status: 401,
      message: parsed.message,
      ...(parsed.detail ? { detail: parsed.detail } : {}),
    }
  }
  if (status >= 500) {
    return {
      kind: 'server',
      status,
      message: parsed.message,
      ...(parsed.detail ? { detail: parsed.detail } : {}),
      ...(parsed.code !== undefined ? { code: parsed.code } : {}),
    }
  }
  return {
    kind: 'http',
    status,
    message: parsed.message,
    ...(parsed.detail ? { detail: parsed.detail } : {}),
    ...(parsed.code !== undefined ? { code: parsed.code } : {}),
  }
}
