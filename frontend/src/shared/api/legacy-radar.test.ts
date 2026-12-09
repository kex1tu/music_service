import { readFileSync } from 'node:fs'
import { runInNewContext } from 'node:vm'
import { describe, expect, it, vi } from 'vitest'

type Feed = { items: { id: number }[]; page: number; total: number; version: string; unread: number }
type Reply = { ok: boolean; json: () => Promise<Feed> }
type Store = {
  feedSearch: string; feedPage: number; feedItems: { id: number }[]; feedVersion: string
  isLoading: boolean; isLoadingMore: boolean
  fetchFeed: (page?: number) => Promise<void>; loadMoreFeed: () => Promise<void>
}
const reply = (id: number, version = 'v1', page = 1): Reply => ({
  ok: true, json: async () => ({ items: [{ id }], page, total: 3, version, unread: 3 }),
})
function fixture() {
  const stores = new Map<string, unknown>()
  const listeners = new Map<string, () => void>()
  const raw = vi.fn<(url: string) => Promise<Reply>>()
  const toast = vi.fn()
  stores.set('app', { showToast: toast })
  runInNewContext(readFileSync(new URL('../../../../web/static/js/radar/radar.js', import.meta.url), 'utf8'), {
    window: { api: { raw } },
    document: { addEventListener: (name: string, fn: () => void) => listeners.set(name, fn) },
    Alpine: { store(name: string, value?: unknown) {
      if (value !== undefined) stores.set(name, value)
      return stores.get(name)
    } },
    URLSearchParams, console: { error: vi.fn() },
  })
  listeners.get('alpine:init')?.()
  return { store: stores.get('radar') as Store, raw, toast }
}
describe('legacy radar feed request generation', () => {
  it('ignores a delayed response for a superseded filter', async () => {
    const { store, raw } = fixture()
    let resolveOld!: (value: Reply) => void
    raw.mockImplementationOnce(() => new Promise<Reply>((resolve) => { resolveOld = resolve }))
      .mockResolvedValueOnce(reply(2, 'v2'))
    store.feedSearch = 'A'
    const old = store.fetchFeed()
    store.feedSearch = 'B'
    await store.fetchFeed()
    resolveOld(reply(1))
    await old
    expect(store.feedItems).toEqual([{ id: 2 }])
    expect(store.feedVersion).toBe('v2')
    expect(store.feedPage).toBe(1)
    expect(store.isLoading).toBe(false)
  })
  it('does not apply mismatched page or advance after failed restart', async () => {
    const { store, raw, toast } = fixture()
    raw.mockResolvedValueOnce(reply(1))
      .mockResolvedValueOnce(reply(2, 'v2', 2))
      .mockResolvedValueOnce({ ...reply(99), ok: false })
    await store.fetchFeed()
    await store.loadMoreFeed()
    expect(store.feedItems).toEqual([{ id: 1 }])
    expect(store.feedVersion).toBe('v1')
    expect(store.feedPage).toBe(1)
    expect(store.isLoadingMore).toBe(false)
    expect(store.isLoading).toBe(false)
    expect(toast).toHaveBeenCalledWith('Не удалось обновить ленту', 'error')
  })
})
