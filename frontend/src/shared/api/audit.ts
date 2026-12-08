import { getJson, postJson, type ApiResult } from './client'
import { libraryApi } from './library'
import type { components } from './generated/openapi'

type Schemas = components['schemas']
export type AuditSummary = Schemas['AuditSummary']
export type AuditSearchResult = Schemas['AuditSearchResult']
export type DuplicateReport = Schemas['DuplicatesResponse']
export type InvalidPath = Schemas['InvalidPathRecord']
export type MissingLyrics = Schemas['MissingLyricsItem']
export type MissingCover = Schemas['MissingCoverItem']
export type NonEnGenre = Schemas['NonEnGenreItem']
export type IncompleteAlbums = Schemas['IncompleteAlbumsResponse']
export type IncompleteAlbum = IncompleteAlbums['albums'][number]
export type TagIssue = Schemas['TagIssue']
export type TagIssues = Schemas['TagIssuesResponse']
export type BatchProgress = Schemas['BatchProgress']
export type ArtistConflict = Schemas['ArtistConflict']
export type CensorshipRun = Schemas['CensorshipRun']
export type CensorshipItem = Schemas['CensorshipItem']
export type CatalogMatch = Schemas['IncompleteAlbumCatalogMatchReport']
export type CatalogTrackMatch = Schemas['CatalogTrackMatch']
export type TrackCatalogMatches = Schemas['TrackCatalogMatchResult']

export type CensorshipRuns = {
  runs: CensorshipRun[] | null
  selected_run?: CensorshipRun
  providers: string[]
  daily_audio_seconds: number
  next_cursor?: string
  quota: {
    provider: string
    day: string
    limit_seconds: number
    reserved_seconds: number
    remaining_seconds: number
  }[]
  active: boolean
}

export const auditApi = {
  summary: (signal?: AbortSignal) =>
    getJson<AuditSummary>('/api/audit/summary', { signal }),
  search: (q: string, signal?: AbortSignal) =>
    getJson<AuditSearchResult>('/api/audit/search', {
      query: { q, limit: 50 },
      signal,
    }),
  refresh: () => postJson<AuditSummary>('/api/audit/refresh', {}),
  invalidPaths: (signal?: AbortSignal) =>
    getJson<InvalidPath[]>('/api/audit/invalid-paths', { signal }),
  fixPath: (path: string) =>
    postJson<Schemas['FixPathResponse']>('/api/audit/fix-path', {
      path,
      overwrite: false,
    }),
  fixAllPaths: () =>
    postJson<Schemas['FixAllPathsResponse']>('/api/audit/fix-all-paths', {}),
  duplicates: (signal?: AbortSignal) =>
    getJson<DuplicateReport>('/api/audit/duplicates', { signal }),
  resolveDuplicates: (
    group_key: string,
    keep_path: string,
    paths_to_delete: string[],
  ) =>
    postJson<Schemas['FixDuplicatesResponse']>(
      '/api/audit/duplicates/resolve',
      { group_key, keep_path, paths_to_delete },
    ),
  missingLyrics: (signal?: AbortSignal) =>
    getJson<MissingLyrics[]>('/api/audit/missing-lyrics', {
      query: { limit: 200 },
      signal,
    }),
  lyricsProgress: (signal?: AbortSignal) =>
    getJson<BatchProgress>('/api/audit/missing-lyrics/progress', { signal }),
  fetchLyrics: () =>
    postJson<BatchProgress>('/api/audit/missing-lyrics/fetch-all', {}),
  missingCovers: (signal?: AbortSignal) =>
    getJson<MissingCover[]>('/api/audit/missing-covers', {
      query: { limit: 200 },
      signal,
    }),
  coversProgress: (signal?: AbortSignal) =>
    getJson<BatchProgress>('/api/audit/missing-covers/progress', { signal }),
  backfillCover: (folder_path: string) =>
    postJson<Schemas['BackfillCoverResponse']>(
      '/api/audit/missing-covers/backfill',
      { folder_path },
    ),
  backfillCovers: () =>
    postJson<BatchProgress>('/api/audit/missing-covers/backfill-all', {}),
  cancelCovers: () =>
    postJson<{ success: boolean }>('/api/audit/missing-covers/cancel', {}),
  nonEnGenres: (signal?: AbortSignal) =>
    getJson<NonEnGenre[]>('/api/audit/non-en-genres', { signal }),
  async fixGenre(item: NonEnGenre): Promise<ApiResult<{ success: boolean; errors?: string[] }>> {
    // Read the exact current track and replace only the chosen genre assignment.
    // Use the existing library editor write path (no rename, no cover mutation).
    const result = await libraryApi.tags(item.path)
    if (!result.ok) return result
    const tracks = result.data.tracks ?? []
    const track = tracks.length === 1 && tracks[0].path === item.path ? tracks[0] : undefined
    const parts = (track?.genre ?? '').replaceAll('\x00', '\\').split('\\').map((part) => part.trim()).filter(Boolean)
    if (!track || !parts.includes(item.current_genre) || !item.canonical_genre || item.current_genre === item.canonical_genre) {
      return { ok: true, data: { success: false, errors: ['Запись жанра изменилась или нет канонического предложения. Обновите аудит.'] } }
    }
    const genre = [...new Set(parts.flatMap((part) => part === item.current_genre
      ? item.canonical_genre.replaceAll('\x00', '\\').split('\\').map((value) => value.trim()).filter(Boolean)
      : [part]))].join('\x00')
    const saved = await libraryApi.save({ tracks: [{ ...track, genre }] })
    if (!saved.ok) return saved
    const entry = saved.data.track_results.find((value) => value.path === item.path)
    return { ok: true, data: { success: saved.data.success && entry?.status === 'saved',
      errors: entry?.status === 'saved' ? [] : [entry?.error ?? 'Сервер не подтвердил запись жанра'] } }
  },
  retagGenres: () =>
    postJson<Schemas['RetagGenresResponse']>('/api/audit/retag-genres', {}),
  incompleteAlbums: (offset: number, signal?: AbortSignal) =>
    getJson<IncompleteAlbums>('/api/audit/incomplete-albums', {
      query: { limit: 50, offset },
      signal,
    }),
  catalogMatch: (path: string, signal?: AbortSignal) =>
    getJson<CatalogMatch>('/api/audit/incomplete-albums/catalog-match', {
      query: { path },
      signal,
    }),
  downloadMissing: (
    path: string,
    positions: {
      track_number: number
      disc_number: number
      deezer_id?: string
    }[],
  ) =>
    postJson<Schemas['BackfillJobInfo'][]>(
      '/api/audit/incomplete-albums/download-missing',
      { path, positions },
    ),
  tagIssues: (signal?: AbortSignal) =>
    getJson<TagIssues>('/api/audit/tag-issues', {
      query: { limit: 200 },
      signal,
    }),
  tagCatalogMatch: (path: string, signal?: AbortSignal) =>
    getJson<TrackCatalogMatches>('/api/audit/tag-issues/catalog-match', {
      query: { path },
      signal,
    }),
  applyCatalogTag: (path: string, match: CatalogTrackMatch) =>
    postJson<{ success: boolean }>('/api/audit/tag-issues/apply-catalog', {
      path,
      title: match.title,
      artist: match.artist,
      album: match.album,
      year: match.year,
      track_number: match.track_number,
      cover_url: match.cover_url,
    }),
  fixTag: (issue: TagIssue) =>
    postJson<Schemas['FixTagIssueResponse']>('/api/audit/tag-issues/fix', {
      path: issue.file_path,
      title: issue.proposed?.title ?? issue.title,
      artist: issue.proposed?.artist ?? issue.artist,
      album: issue.proposed?.album ?? issue.album,
      year: issue.proposed?.year ?? issue.year,
    }),
  fixSafeTags: () =>
    postJson<Schemas['FixBatchResponse']>('/api/audit/tag-issues/fix-safe', {}),
  artistConflicts: (signal?: AbortSignal) =>
    getJson<ArtistConflict[]>('/files/audit/artist-conflicts', { signal }),
  resolveArtist: (path: string, album_artist: boolean, artist_id: number) =>
    postJson<{ success: boolean }>('/files/audit/artist-conflicts/resolve', {
      path,
      album_artist,
      artist_id,
    }),
  reorganize: () =>
    postJson<Schemas['ReorganizeLibraryResponse']>('/api/audit/reorganize', {}),
  normalizeNavidrome: () =>
    postJson<Schemas['NormalizeNavidromeResponse']>(
      '/api/audit/normalize-navidrome',
      {},
    ),
  censorshipRuns: (run_id?: string, signal?: AbortSignal, cursor?: string) =>
    getJson<CensorshipRuns>('/api/audit/censorship', {
      query: { run_id, cursor },
      signal,
    }),
  startCensorship: (
    path: string,
    paths: string[],
    references: Record<string, string>,
    provider: string,
  ) =>
    postJson<{ id: string }>('/api/audit/censorship', {
      path,
      paths,
      references,
      provider,
    }),
  censorshipItems: (runID: string, offset = 0, signal?: AbortSignal) =>
    getJson<{ items: CensorshipItem[] | null }>(
      `/api/audit/censorship/${encodeURIComponent(runID)}/items`,
      { query: { limit: 100, offset }, signal },
    ),
  controlCensorship: (
    runID: string,
    action: 'pause' | 'resume' | 'retry' | 'cancel',
  ) =>
    postJson<{ ok: boolean }>(
      `/api/audit/censorship/${encodeURIComponent(runID)}/${action}`,
      {},
    ),
  relinkCensorshipAudio: (
    itemID: number,
    role: 'target' | 'reference',
    path: string,
  ) =>
    postJson<{ ok: boolean }>(`/api/audit/censorship-items/${itemID}/relink`, {
      role,
      path,
    }),
  decideCensorship: (itemID: number, decision: string | null, note: string) =>
    postJson<{ ok: boolean }>(
      `/api/audit/censorship-items/${itemID}/decision`,
      { decision, note },
    ),
  audioUrl: (itemID: number, reference = false) => `/api/audit/censorship-items/${itemID}/audio${reference ? '?reference=true' : ''}`,
}

export function auditError(
  result: { ok: boolean; error?: { message: string } } | undefined,
): string | null {
  return result && !result.ok
    ? (result.error?.message ?? 'Ошибка запроса')
    : null
}
