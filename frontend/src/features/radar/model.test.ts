import { describe, expect, it } from 'vitest'
import type { DownloadJob, RadarFeed, RadarRelease } from '../../shared/api'
import { matchingQueueJob, mergePages, nextPage, progressInterval, validReleaseId } from './model'

const release = (id: number) => ({ id, title: 'Release ' + id } as RadarRelease)
const page = (index: number, ids: number[], total = 6): RadarFeed => ({
  items: ids.map(release), total, page: index, limit: 2, unread: total,
})
describe('radar pagination', () => {
  it('deduplicates across pages without losing the next server page', () => {
    expect(mergePages([page(1, [1,2]), page(2, [2,3])]).map((r) => r.id)).toEqual([1,2,3])
    expect(nextPage(page(2, [2,3]))).toBe(3)
    expect(nextPage(page(3, [4,5]))).toBeUndefined()
  })
  it('stops on an empty page and accepts nullable arrays', () => {
    expect(nextPage(page(2, []))).toBeUndefined()
    expect(mergePages([{...page(1, []), items: null}])).toEqual([])
  })
})
describe('radar progress', () => {
  it('continues through network failure and stops on a confirmed terminal snapshot', () => {
    expect(progressInterval(true, false, false)).toBe(1200)
    expect(progressInterval(undefined, true, true)).toBe(1200)
    expect(progressInterval(false, true, false)).toBe(1200)
    expect(progressInterval(false, false, false)).toBe(false)
  })
})
describe('release route', () => {
  it('rejects invalid and unsafe IDs', () => {
    expect(validReleaseId('42')).toBe(42)
    for (const id of ['0','-1','1.2','1e2','9007199254740992','foo']) expect(validReleaseId(id)).toBeNull()
  })
})

describe('download deduplication', () => {
  const job = (overrides: Partial<DownloadJob> = {}) => ({ id: 'existing', url: 'https://www.deezer.com/album/42', status: 'QUEUED', is_backfill: false, ...overrides } as DownloadJob)
  it('finds a queued release with the same source but not partial backfill or redownload', () => {
    const url = job().url
    expect(matchingQueueJob([job()], url)?.id).toBe('existing')
    expect(matchingQueueJob([job({is_backfill: true}), job({is_redownload: true}), job({status:'ERROR'})], url)).toBeUndefined()
    expect(matchingQueueJob([job()], 'https://www.deezer.com/album/43')).toBeUndefined()
  })
})
