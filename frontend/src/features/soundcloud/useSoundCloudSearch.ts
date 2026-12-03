import { useInfiniteQuery } from '@tanstack/react-query'
import { soundcloudApi, type SoundCloudCursor, type SoundCloudItem, type SoundCloudType } from '../../shared/api'

export const SEARCH_TYPES: SoundCloudType[] = ['track', 'album', 'playlist']

export function useSoundCloudSearch(query: string, type: SoundCloudType, enabled: boolean) {
  return useInfiniteQuery({
    queryKey: ['soundcloud', 'search', query, type],
    initialPageParam: undefined as SoundCloudCursor | undefined,
    queryFn: ({ pageParam, signal }) => soundcloudApi.search(query, type, pageParam, signal),
    enabled: enabled && Boolean(query),
    retry: false,
    staleTime: Infinity,
    gcTime: Infinity,
    getNextPageParam: (lastPage) => {
      if (!lastPage.ok) return undefined
      const group = lastPage.data.groups.find((entry) => entry.type === type)
      if (!group || group.error || (group.next_offset < 0 && !group.next_token)) return undefined
      return { offset: group.next_offset, token: group.next_token }
    },
  })
}

export function flattenSoundCloudResults(
  pages: Array<{ ok: boolean; data?: { groups: Array<{ type: SoundCloudType; items: SoundCloudItem[]; error?: string }> } }> | undefined,
  type: SoundCloudType,
): { items: SoundCloudItem[]; groupError: string } {
  const seen = new Set<string>()
  const items: SoundCloudItem[] = []
  let groupError = ''
  for (const page of pages ?? []) {
    if (!page.ok || !page.data) continue
    const group = page.data.groups.find((entry) => entry.type === type)
    if (!group) continue
    groupError = group.error || groupError
    for (const item of group.items) {
      if (seen.has(item.url)) continue
      seen.add(item.url)
      items.push(item)
    }
  }
  return { items, groupError }
}
