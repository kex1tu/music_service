import { getJson, postJson } from './client'
import type { components } from './generated/openapi'

type Schemas = components['schemas']
export type RadarRelease = Schemas['RadarRelease']
export type RadarDetail = Schemas['RadarReleaseDetail']
export type RadarFeed = Schemas['RadarFeedResponse']
export type RadarArtist = Schemas['TrackedArtist']
export type RadarProgress = Schemas['ScanProgress']
export type RadarLinks = Schemas['CustomLinksRequest']
export type RadarStatus = Schemas['SetReleaseStatusRequest']['status']
export type RadarFilters = { type: string; search: string; limit: number }

const artistPath = (name: string) => '/api/radar/artists/' + encodeURIComponent(name) as `/${string}`
export const radarApi = {
  feed: (filters: RadarFilters, page: number, signal?: AbortSignal) =>
    getJson<RadarFeed>('/api/radar/feed', { query: { ...filters, page }, signal }),
  unread: (signal?: AbortSignal) =>
    getJson<Schemas['RadarUnreadCountResponse']>('/api/radar/unread-count', signal),
  artists: (search: string, signal?: AbortSignal) =>
    getJson<Schemas['TrackedArtistsResponse']>('/api/radar/artists', { query: { search }, signal }),
  discography: (artist: RadarArtist, signal?: AbortSignal) =>
    getJson<Schemas['ArtistDiscographyResponse']>(`${artistPath(artist.name)}/discography`, {
      query: { artist_id: artist.artist_id || undefined }, signal,
    }),
  links: (artist: RadarArtist, links: RadarLinks) =>
    postJson<Schemas['RadarStatusResponse']>(`${artistPath(artist.name)}/custom-links`, {
      ...links, artist_id: artist.artist_id || undefined,
    }),
  detail: (id: number, signal?: AbortSignal) =>
    getJson<RadarDetail>(`/api/radar/releases/${id}`, signal),
  scan: (artist?: RadarArtist) =>
    postJson<Schemas['ScanArtistResult'] | Schemas['RadarScanStartedResponse']>('/api/radar/scan',
      artist ? { artist: artist.name, artist_id: artist.artist_id || undefined } : {}),
  progress: (signal?: AbortSignal) => getJson<RadarProgress>('/api/radar/progress', signal),
  cancel: () => postJson<Schemas['RadarStatusResponse']>('/api/radar/cancel'),
  status: (id: number, status: RadarStatus) =>
    postJson<Schemas['RadarStatusResponse']>(`/api/radar/releases/${id}/status`, { status }),
}
