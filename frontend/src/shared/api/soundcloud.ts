import { getJson, type ApiResult } from './client'

export type SoundCloudType = 'track' | 'album' | 'playlist'

export type SoundCloudItem = {
  id: string
  title: string
  artist: string
  uploader: string
  verified: boolean
  url: string
  duration: number
  track_count: number
  artwork_url?: string
  avatar_url?: string
}

export type SoundCloudGroup = {
  type: SoundCloudType
  items: SoundCloudItem[]
  next_offset: number
  next_token?: string
  error?: string
}

export type SoundCloudSearchResponse = {
  query: string
  groups: SoundCloudGroup[]
}

export type SoundCloudCursor = { offset: number; token?: string }

function decodeSearch(raw: unknown): SoundCloudSearchResponse | null {
  if (!raw || typeof raw !== 'object') return null
  const value = raw as Partial<SoundCloudSearchResponse>
  if (typeof value.query !== 'string' || !Array.isArray(value.groups)) return null
  for (const group of value.groups) {
    if (!group || !['track', 'album', 'playlist'].includes(group.type) || !Array.isArray(group.items) || typeof group.next_offset !== 'number') return null
    if (group.items.some((item) => typeof item.url !== 'string' || typeof item.title !== 'string')) return null
  }
  return value as SoundCloudSearchResponse
}

export function soundCloudPermalinkKey(raw: string): string {
  try {
    const url = new URL(raw.startsWith('http') ? raw : `https://${raw}`)
    if (!['soundcloud.com', 'www.soundcloud.com', 'm.soundcloud.com'].includes(url.hostname.toLowerCase())) return ''
    const path = url.pathname.replace(/\/+$/, '')
    return path ? `soundcloud.com${path}` : ''
  } catch {
    return ''
  }
}

export const soundcloudApi = {
  search(query: string, type: SoundCloudType, cursor?: SoundCloudCursor, signal?: AbortSignal): Promise<ApiResult<SoundCloudSearchResponse>> {
    const params = new URLSearchParams({ q: query, type })
    if (cursor) {
      if (cursor.token) params.set(`${type}_token`, cursor.token)
      else params.set(`${type}_offset`, String(cursor.offset))
    }
    return getJson(`/downloads/soundcloud/search?${params}`, { signal, decode: decodeSearch })
  },
}
