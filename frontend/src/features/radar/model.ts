import type { ApiResult, RadarFeed, RadarRelease } from '../../shared/api'

export async function unwrap<T>(result: Promise<ApiResult<T>>): Promise<T> {
  const value = await result
  if (!value.ok) throw new Error(value.error.message)
  return value.data
}

export function mergePages(pages: RadarFeed[]): RadarRelease[] {
  const releases = new Map<number, RadarRelease>()
  for (const page of pages) {
    for (const release of page.items ?? []) releases.set(release.id, release)
  }
  return [...releases.values()]
}

// Advance by server page/limit, not the deduplicated item count.
export function nextPage(page: RadarFeed): number | undefined {
  return page.limit > 0 && page.page * page.limit < page.total && (page.items?.length ?? 0) > 0
    ? page.page + 1 : undefined
}

export function progressInterval(running: boolean | undefined, failed: boolean, pending: boolean, failures = 1): number | false {
  if (failed) return Math.min(30000, 1200 * 2 ** Math.max(0, Math.min(5, failures - 1)))
  return running || pending ? 1200 : false
}

export function feedVersionChanged(pages: RadarFeed[]): boolean {
  return pages.some((page) => page.version !== pages[0]?.version)
}

export function validReleaseId(id: string | undefined): number | null {
  if (!id || !/^[1-9]\d*$/.test(id)) return null
  const value = Number(id)
  return Number.isSafeInteger(value) ? value : null
}
