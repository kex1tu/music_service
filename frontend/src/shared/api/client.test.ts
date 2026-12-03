import { afterEach, expect, test, vi } from 'vitest'
import { getJson } from './client'

afterEach(() => vi.unstubAllGlobals())

test('reads JSON over the same origin', async () => {
  const fetchMock = vi.fn().mockResolvedValue(new Response('{"status":"ok"}', { headers: { 'Content-Type': 'application/json' } }))
  vi.stubGlobal('fetch', fetchMock)
  expect(await getJson<{ status: string }>('/api/health')).toEqual({ ok: true, data: { status: 'ok' } })
  expect(fetchMock).toHaveBeenCalledWith('/api/health', { credentials: 'same-origin', signal: undefined })
})

test('keeps HTTP authorization errors distinct from decode errors', async () => {
  vi.stubGlobal('fetch', vi.fn().mockResolvedValueOnce(new Response('Unauthorized', { status: 401 }))
    .mockResolvedValueOnce(new Response('invalid json')))
  expect(await getJson('/files/')).toEqual({ ok: false, error: { kind: 'http', status: 401, message: 'Unauthorized' } })
  expect(await getJson('/api/health')).toEqual({ ok: false, error: { kind: 'decode', message: 'Некорректный ответ сервера' } })
})
