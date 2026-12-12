import { afterEach, describe, expect, test, vi } from 'vitest'
import {
  authApi,
  createLatestRequestController,
  getJson,
  postJson,
  registerUnauthorizedHandler,
  requestBinary,
  requestEmpty,
  requestStream,
  requestText,
} from './index'

afterEach(() => {
  registerUnauthorizedHandler(null)
  vi.unstubAllGlobals()
})

describe('shared/api client', () => {
  test('reads JSON over same-origin without inventing CSRF headers and supports query params', async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      new Response('{"status":"ok"}', {
        headers: { 'Content-Type': 'application/json' },
      }),
    )
    vi.stubGlobal('fetch', fetchMock)

    const result = await getJson<{ status: string }>('/api/health', {
      query: { check: 'full', empty: '', skip: undefined, nil: null },
    })

    expect(result).toEqual({ ok: true, data: { status: 'ok' } })
    expect(fetchMock).toHaveBeenCalledTimes(1)
    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit]
    expect(url).toBe('/api/health?check=full')
    expect(init.credentials).toBe('same-origin')
    const headers = new Headers(init.headers)
    expect(headers.has('X-CSRF-Token')).toBe(false)

    await getJson<{ status: string }>('/files?path=Artist', { query: { sort: 'name' } })
    const [existingQueryUrl] = fetchMock.mock.calls[1] as [string, RequestInit]
    expect(existingQueryUrl).toBe('/files?path=Artist&sort=name')
  })

  test('reads text/plain responses and rejects unexpected HTML for text', async () => {
    vi.stubGlobal(
      'fetch',
      vi
        .fn()
        .mockResolvedValueOnce(
          new Response('plain body', {
            headers: { 'Content-Type': 'text/plain; charset=utf-8' },
          }),
        )
        .mockResolvedValueOnce(
          new Response('<html><body>not text</body></html>', {
            headers: { 'Content-Type': 'text/html; charset=utf-8' },
          }),
        ),
    )

    expect(await requestText('/lyrics')).toEqual({ ok: true, data: 'plain body' })
    expect(await requestText('/lyrics')).toEqual({
      ok: false,
      error: {
        kind: 'decode',
        message: 'Ожидался текстовый ответ сервера',
        contentType: 'text/html',
      },
    })
  })

  test('handles 204 and empty responses without JSON decoding', async () => {
    vi.stubGlobal(
      'fetch',
      vi
        .fn()
        .mockResolvedValueOnce(new Response(null, { status: 204 }))
        .mockResolvedValueOnce(new Response('', { status: 200 }))
        .mockResolvedValueOnce(new Response('{"unexpected":true}', { status: 200 })),
    )

    expect(await requestEmpty('/downloads/1', { method: 'DELETE' })).toEqual({
      ok: true,
      data: undefined,
    })
    expect(await requestEmpty('/downloads/2', { method: 'DELETE' })).toEqual({
      ok: true,
      data: undefined,
    })
    expect(await requestEmpty('/downloads/3', { method: 'DELETE' })).toEqual({
      ok: false,
      error: {
        kind: 'decode',
        message: 'Ожидался пустой ответ сервера',
        contentType: 'text/plain',
      },
    })
  })

  test('reads binary responses with Content-Type and filename, rejects JSON/HTML payloads', async () => {
    const bytes = new Uint8Array([0xff, 0xd8, 0xff, 0xe0])
    vi.stubGlobal(
      'fetch',
      vi
        .fn()
        .mockResolvedValueOnce(
          new Response(bytes, {
            headers: {
              'Content-Type': 'image/jpeg',
              'Content-Disposition': 'inline; filename="cover.jpg"',
            },
          }),
        )
        .mockResolvedValueOnce(
          new Response('{"error":"not an image"}', {
            status: 200,
            headers: { 'Content-Type': 'application/json' },
          }),
        ),
    )

    const binaryResult = await requestBinary('/tags/cover')
    expect(binaryResult.ok).toBe(true)
    if (binaryResult.ok) {
      expect(binaryResult.data.contentType).toBe('image/jpeg')
      expect(binaryResult.data.filename).toBe('cover.jpg')
      expect(new Uint8Array(await binaryResult.data.blob.arrayBuffer())).toEqual(bytes)
    }

    expect(await requestBinary('/tags/cover')).toEqual({
      ok: false,
      error: {
        kind: 'decode',
        message: 'Ожидался бинарный ответ сервера',
        contentType: 'application/json',
      },
    })
  })

  test('returns ReadableStream without buffering or reading as JSON', async () => {
    const chunk = new Uint8Array([1, 2, 3, 4])
    const stream = new ReadableStream<Uint8Array>({
      start(controller) {
        controller.enqueue(chunk)
        controller.close()
      },
    })
    const fakeResponse = new Response(stream, {
      status: 206,
      headers: {
        'Content-Type': 'audio/mpeg',
        'Content-Range': 'bytes 0-3/100',
      },
    })
    const jsonSpy = vi.spyOn(fakeResponse, 'json')
    const textSpy = vi.spyOn(fakeResponse, 'text')
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(fakeResponse))

    const result = await requestStream('/api/stream')
    expect(jsonSpy).not.toHaveBeenCalled()
    expect(textSpy).not.toHaveBeenCalled()
    expect(result.ok).toBe(true)
    if (result.ok) {
      expect(result.data.status).toBe(206)
      expect(result.data.contentType).toBe('audio/mpeg')
      expect(result.data.stream.locked).toBe(false)
      const reader = result.data.stream.getReader()
      const first = await reader.read()
      expect(first.value).toEqual(chunk)
    }
  })

  test('parses text/plain JSON-in-text errors from Go http.Error and triggers onUnauthorized only for protected 401', async () => {
    const onUnauthorized = vi.fn()
    registerUnauthorizedHandler(onUnauthorized)

    vi.stubGlobal(
      'fetch',
      vi
        .fn()
        .mockResolvedValueOnce(
          new Response('{"error":"unauthorized"}', {
            status: 401,
            headers: { 'Content-Type': 'text/plain; charset=utf-8' },
          }),
        )
        .mockResolvedValueOnce(
          new Response('{"error":"invalid credentials"}', {
            status: 401,
            headers: { 'Content-Type': 'text/plain; charset=utf-8' },
          }),
        ),
    )

    const protectedRes = await getJson('/downloads')
    expect(protectedRes).toEqual({
      ok: false,
      error: { kind: 'unauthorized', status: 401, message: 'unauthorized' },
    })
    expect(onUnauthorized).toHaveBeenCalledTimes(1)

    const loginRes = await authApi.login({ email: 'admin@example.test', password: 'wrong' })
    expect(loginRes).toEqual({
      ok: false,
      error: { kind: 'unauthorized', status: 401, message: 'invalid credentials' },
    })
    // Public auth endpoints must NOT trigger global unauthorized redirect.
    expect(onUnauthorized).toHaveBeenCalledTimes(1)
  })

  test('keeps 4xx, 5xx, network, decode, and abort errors distinct and never treats them as logout', async () => {
    const onUnauthorized = vi.fn()
    registerUnauthorizedHandler(onUnauthorized)

    const controller = new AbortController()
    controller.abort()

    vi.stubGlobal(
      'fetch',
      vi
        .fn()
        .mockResolvedValueOnce(
          new Response('{"error":"not found","detail":"track missing","code":404}', {
            status: 404,
            headers: { 'Content-Type': 'application/json' },
          }),
        )
        .mockResolvedValueOnce(
          new Response('service unavailable', {
            status: 503,
            headers: { 'Content-Type': 'text/plain' },
          }),
        )
        .mockRejectedValueOnce(new TypeError('Failed to fetch'))
        .mockResolvedValueOnce(new Response('not-json', { status: 200 }))
        .mockRejectedValueOnce(new DOMException('Aborted', 'AbortError')),
    )

    expect(await getJson('/files')).toEqual({
      ok: false,
      error: { kind: 'http', status: 404, message: 'not found', detail: 'track missing', code: 404 },
    })
    expect(await getJson('/files')).toEqual({
      ok: false,
      error: { kind: 'server', status: 503, message: 'service unavailable' },
    })
    expect(await getJson('/files')).toEqual({
      ok: false,
      error: { kind: 'network', message: 'Сервер недоступен' },
    })
    expect(await getJson('/api/health')).toEqual({
      ok: false,
      error: { kind: 'decode', message: 'Некорректный ответ сервера', contentType: 'text/plain' },
    })
    expect(await getJson('/files', controller.signal)).toEqual({
      ok: false,
      error: { kind: 'aborted', message: 'Запрос отменён' },
    })

    expect(onUnauthorized).not.toHaveBeenCalled()
  })

  test('classifies a failed response validator as a decode error', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(
      new Response('{"status":"ok"}', { headers: { 'Content-Type': 'application/json' } }),
    ))

    const result = await getJson('/api/health', {
      decode: () => { throw new Error('invalid payload') },
    })

    expect(result).toEqual({
      ok: false,
      error: {
        kind: 'decode',
        message: 'Неожиданная структура ответа сервера',
        contentType: 'application/json',
      },
    })
  })

  test('authApi validates session and login/logout payloads at runtime', async () => {
    vi.stubGlobal(
      'fetch',
      vi
        .fn()
        .mockResolvedValueOnce(
          new Response('{"authenticated":false,"email":"","login":""}', {
            headers: { 'Content-Type': 'application/json' },
          }),
        )
        .mockResolvedValueOnce(
          new Response('{"authenticated":"yes"}', {
            headers: { 'Content-Type': 'application/json' },
          }),
        )
        .mockResolvedValueOnce(
          new Response('{"success":true,"message":"Авторизация успешна","user":{"id":"admin-test","email":"admin@example.test","role":"admin"}}', {
            headers: { 'Content-Type': 'application/json' },
          }),
        )
        .mockResolvedValueOnce(
          new Response('{"success":true}', {
            headers: { 'Content-Type': 'application/json' },
          }),
        ),
    )

    expect(await authApi.me()).toEqual({
      ok: true,
      data: { authenticated: false, login: '', email: '', role: '' },
    })
    expect(await authApi.me()).toEqual({
      ok: false,
      error: {
        kind: 'decode',
        message: 'Неожиданная структура ответа сервера',
        contentType: 'application/json',
      },
    })
    expect(await authApi.login({ email: 'admin@example.test', password: 'secret' })).toEqual({
      ok: true,
      data: { success: true, message: 'Авторизация успешна', user: { id: 'admin-test', email: 'admin@example.test', role: 'admin' } },
    })
    expect(await authApi.logout()).toEqual({
      ok: true,
      data: { success: true },
    })

    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValueOnce(
        new Response('{"success":false}', {
          headers: { 'Content-Type': 'application/json' },
        }),
      ),
    )
    expect(await authApi.logout()).toEqual({
      ok: false,
      error: {
        kind: 'decode',
        message: 'Неожиданная структура ответа сервера',
        contentType: 'application/json',
      },
    })
  })

  test('accepts the previous anonymous session response but rejects an empty authenticated role', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn()
        .mockResolvedValueOnce(new Response('{"authenticated":false,"email":"","login":"","role":""}', {
          headers: { 'Content-Type': 'application/json' },
        }))
        .mockResolvedValueOnce(new Response('{"authenticated":true,"email":"admin@example.test","login":"admin@example.test","role":""}', {
          headers: { 'Content-Type': 'application/json' },
        })),
    )

    expect(await authApi.me()).toEqual({
      ok: true,
      data: { authenticated: false, login: '', email: '', role: '' },
    })
    expect(await authApi.me()).toEqual({
      ok: false,
      error: {
        kind: 'decode',
        message: 'Неожиданная структура ответа сервера',
        contentType: 'application/json',
      },
    })
  })

  test('postJson passes FormData without forcing application/json', async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      new Response('{"ok":true}', { headers: { 'Content-Type': 'application/json' } }),
    )
    vi.stubGlobal('fetch', fetchMock)

    const form = new FormData()
    form.append('file', 'data')
    await postJson<{ ok: boolean }>('/upload', form)

    const [, init] = fetchMock.mock.calls[0] as [string, RequestInit]
    expect(init.body).toBe(form)
    expect(new Headers(init.headers).has('Content-Type')).toBe(false)
  })

  test('does not trigger onUnauthorized when aborted while reading a 401 response body', async () => {
    const onUnauthorized = vi.fn()
    registerUnauthorizedHandler(onUnauthorized)

    const controller = new AbortController()
    const fakeResponse = new Response('{"error":"unauthorized"}', {
      status: 401,
      headers: { 'Content-Type': 'text/plain; charset=utf-8' },
    })
    vi.spyOn(fakeResponse, 'text').mockImplementation(async () => {
      controller.abort()
      throw new DOMException('Aborted', 'AbortError')
    })
    vi.stubGlobal('fetch', vi.fn().mockResolvedValueOnce(fakeResponse))

    const result = await getJson('/downloads', controller.signal)
    expect(result).toEqual({
      ok: false,
      error: { kind: 'aborted', message: 'Запрос отменён' },
    })
    expect(onUnauthorized).not.toHaveBeenCalled()
  })

  test('createLatestRequestController aborts previous signals', () => {
    const controller = createLatestRequestController()
    const first = controller.nextSignal()
    const second = controller.nextSignal()
    expect(first.aborted).toBe(true)
    expect(second.aborted).toBe(false)
    controller.abort()
    expect(second.aborted).toBe(true)
  })
})
