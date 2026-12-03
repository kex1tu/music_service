import {
  classifyHttpError,
  isAbortError,
  notifyUnauthorized,
  parseErrorPayload,
  type ApiError,
} from './errors'
import { fetchTransport, type ApiTransport } from './transport'

export type { ApiError, UnauthorizedError, UnauthorizedHandler } from './errors'
export { registerUnauthorizedHandler } from './errors'
export type { ApiTransport } from './transport'
export { fetchTransport } from './transport'
export type { components as OpenApiComponents, paths as OpenApiPaths } from './generated/openapi'

export type ApiResult<T> = { ok: true; data: T } | { ok: false; error: ApiError }

export type ResponseKind = 'json' | 'text' | 'empty' | 'binary' | 'stream'
export type AuthPolicy = 'protected' | 'public'
export type HttpMethod = 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE' | 'HEAD'
export type QueryParams = Record<string, string | number | boolean | null | undefined>

export type BinaryResponse = {
  blob: Blob
  contentType: string
  filename?: string
}

export type StreamResponse = {
  stream: ReadableStream<Uint8Array>
  status: number
  contentType: string
  headers: Headers
}

export type RequestOptions<T = unknown> = {
  method?: HttpMethod
  query?: QueryParams
  body?: unknown
  headers?: HeadersInit
  signal?: AbortSignal
  responseType?: ResponseKind
  decode?: (raw: unknown) => T | null
  authPolicy?: AuthPolicy
  transport?: ApiTransport
}

function buildUrl(path: `/${string}`, query?: QueryParams): string {
  if (!query) {
    return path
  }
  const params = new URLSearchParams()
  for (const [key, value] of Object.entries(query)) {
    if (value !== undefined && value !== null && value !== '') {
      params.append(key, String(value))
    }
  }
  const serialized = params.toString()
  if (!serialized) {
    return path
  }
  const separator = path.includes('?') ? '&' : '?'
  return `${path}${separator}${serialized}`
}

function isRawBody(body: unknown): body is BodyInit {
  return (
    typeof body === 'string' ||
    body instanceof FormData ||
    body instanceof Blob ||
    body instanceof URLSearchParams ||
    body instanceof ArrayBuffer ||
    ArrayBuffer.isView(body)
  )
}

function normalizeContentType(header: string | null): string {
  return (header ?? '').split(';', 1)[0]?.trim().toLowerCase() ?? ''
}

function parseContentDispositionFilename(header: string | null): string | undefined {
  if (!header) {
    return undefined
  }
  const utf8Match = /filename\*\s*=\s*UTF-8''([^;\s]+)/i.exec(header)
  if (utf8Match?.[1]) {
    try {
      return decodeURIComponent(utf8Match[1])
    } catch {
      return utf8Match[1]
    }
  }
  const quotedMatch = /filename\s*=\s*"([^"]+)"/i.exec(header)
  if (quotedMatch?.[1]) {
    return quotedMatch[1]
  }
  const plainMatch = /filename\s*=\s*([^;\s]+)/i.exec(header)
  return plainMatch?.[1]
}

async function decodeJsonResponse<T>(
  response: Response,
  contentType: string,
  decode?: (raw: unknown) => T | null,
): Promise<ApiResult<T>> {
  if (response.status === 204 || response.status === 205 || contentType === 'text/html') {
    return {
      ok: false,
      error: { kind: 'decode', message: 'Некорректный ответ сервера', contentType },
    }
  }
  const rawText = await response.text()
  if (!rawText.trim()) {
    return {
      ok: false,
      error: { kind: 'decode', message: 'Пустой JSON-ответ сервера', contentType },
    }
  }
  let parsed: unknown
  try {
    parsed = JSON.parse(rawText)
  } catch {
    return {
      ok: false,
      error: { kind: 'decode', message: 'Некорректный ответ сервера', contentType },
    }
  }
  if (decode) {
    let validated: T | null
    try {
      validated = decode(parsed)
    } catch (error) {
      if (isAbortError(error)) {
        throw error
      }
      return {
        ok: false,
        error: { kind: 'decode', message: 'Неожиданная структура ответа сервера', contentType },
      }
    }
    if (validated === null) {
      return {
        ok: false,
        error: { kind: 'decode', message: 'Неожиданная структура ответа сервера', contentType },
      }
    }
    return { ok: true, data: validated }
  }
  return { ok: true, data: parsed as T }
}

async function decodeResponse<T>(
  response: Response,
  responseType: ResponseKind,
  decode?: (raw: unknown) => T | null,
): Promise<ApiResult<T>> {
  const contentType = normalizeContentType(response.headers.get('content-type'))

  switch (responseType) {
    case 'json':
      return decodeJsonResponse(response, contentType, decode)

    case 'text': {
      if (contentType === 'text/html') {
        return {
          ok: false,
          error: { kind: 'decode', message: 'Ожидался текстовый ответ сервера', contentType },
        }
      }
      const text = await response.text()
      return { ok: true, data: text as T }
    }

    case 'empty': {
      if (response.status === 204 || response.status === 205) {
        return { ok: true, data: undefined as T }
      }
      const text = await response.text()
      if (!text.trim()) {
        return { ok: true, data: undefined as T }
      }
      return {
        ok: false,
        error: { kind: 'decode', message: 'Ожидался пустой ответ сервера', contentType },
      }
    }

    case 'binary': {
      if (contentType === 'text/html' || contentType === 'application/json' || contentType === 'text/plain') {
        return {
          ok: false,
          error: { kind: 'decode', message: 'Ожидался бинарный ответ сервера', contentType },
        }
      }
      const blob = await response.blob()
      const filename = parseContentDispositionFilename(response.headers.get('content-disposition'))
      const result: BinaryResponse = {
        blob,
        contentType: contentType || blob.type || 'application/octet-stream',
        ...(filename ? { filename } : {}),
      }
      return { ok: true, data: result as T }
    }

    case 'stream': {
      if (contentType === 'text/html' || contentType === 'application/json') {
        return {
          ok: false,
          error: { kind: 'decode', message: 'Ожидался потоковый ответ сервера', contentType },
        }
      }
      if (!response.body) {
        return {
          ok: false,
          error: { kind: 'decode', message: 'Поток ответа отсутствует', contentType },
        }
      }
      const streamResult: StreamResponse = {
        stream: response.body,
        status: response.status,
        contentType: contentType || 'application/octet-stream',
        headers: response.headers,
      }
      return { ok: true, data: streamResult as T }
    }
  }
}

export async function request<T>(
  path: `/${string}`,
  options: RequestOptions<T> = {},
): Promise<ApiResult<T>> {
  const {
    method = 'GET',
    query,
    body,
    headers: initHeaders,
    signal,
    responseType = 'json',
    decode,
    authPolicy = 'protected',
    transport = fetchTransport,
  } = options

  const url = buildUrl(path, query)
  const headers = new Headers(initHeaders)
  let requestBody: BodyInit | undefined

  if (body !== undefined) {
    if (isRawBody(body)) {
      requestBody = body
    } else {
      if (!headers.has('Content-Type')) {
        headers.set('Content-Type', 'application/json')
      }
      requestBody = JSON.stringify(body)
    }
  }

  try {
    const response = await transport(url, {
      method,
      headers,
      body: requestBody,
      credentials: 'same-origin',
      signal,
    })

    if (!response.ok) {
      const parsedError = await parseErrorPayload(response, signal)
      if (signal?.aborted) {
        return { ok: false, error: { kind: 'aborted', message: 'Запрос отменён' } }
      }
      const classified = classifyHttpError(response.status, parsedError)
      if (classified.kind === 'unauthorized' && authPolicy === 'protected') {
        notifyUnauthorized(classified)
      }
      return { ok: false, error: classified }
    }

    return await decodeResponse(response, responseType, decode)
  } catch (error) {
    if (isAbortError(error, signal)) {
      return { ok: false, error: { kind: 'aborted', message: 'Запрос отменён' } }
    }
    return { ok: false, error: { kind: 'network', message: 'Сервер недоступен' } }
  }
}

export function requestJson<T>(
  path: `/${string}`,
  options: Omit<RequestOptions<T>, 'responseType'> = {},
): Promise<ApiResult<T>> {
  return request<T>(path, { ...options, responseType: 'json' })
}

export function getJson<T>(
  path: `/${string}`,
  signalOrOptions?: AbortSignal | Omit<RequestOptions<T>, 'method' | 'responseType'>,
): Promise<ApiResult<T>> {
  if (signalOrOptions instanceof AbortSignal || signalOrOptions === undefined) {
    return request<T>(path, { method: 'GET', responseType: 'json', signal: signalOrOptions })
  }
  return request<T>(path, { ...signalOrOptions, method: 'GET', responseType: 'json' })
}

export function postJson<T>(
  path: `/${string}`,
  body?: unknown,
  options: Omit<RequestOptions<T>, 'method' | 'body' | 'responseType'> = {},
): Promise<ApiResult<T>> {
  return request<T>(path, { ...options, method: 'POST', body, responseType: 'json' })
}

export function requestText(
  path: `/${string}`,
  options: Omit<RequestOptions<string>, 'responseType' | 'decode'> = {},
): Promise<ApiResult<string>> {
  return request<string>(path, { ...options, responseType: 'text' })
}

export function requestEmpty(
  path: `/${string}`,
  options: Omit<RequestOptions<void>, 'responseType' | 'decode'> = {},
): Promise<ApiResult<void>> {
  return request<void>(path, { ...options, responseType: 'empty' })
}

export function requestBinary(
  path: `/${string}`,
  options: Omit<RequestOptions<BinaryResponse>, 'responseType' | 'decode'> = {},
): Promise<ApiResult<BinaryResponse>> {
  return request<BinaryResponse>(path, { ...options, responseType: 'binary' })
}

export function requestStream(
  path: `/${string}`,
  options: Omit<RequestOptions<StreamResponse>, 'responseType' | 'decode'> = {},
): Promise<ApiResult<StreamResponse>> {
  return request<StreamResponse>(path, { ...options, responseType: 'stream' })
}

export type LatestRequestController = {
  nextSignal: () => AbortSignal
  abort: () => void
}

export function createLatestRequestController(): LatestRequestController {
  let active: AbortController | null = null
  return {
    nextSignal() {
      active?.abort()
      active = new AbortController()
      return active.signal
    },
    abort() {
      active?.abort()
      active = null
    },
  }
}
