import { getJson, postJson } from './client'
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
  backfillEditor: (path: string, job_id: string, signal?: AbortSignal) =>
    getJson<Schemas['BackfillEditorDataResponse']>('/api/audit/incomplete-albums/editor-data', { query: { path, job_id }, signal }),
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
  fixGenre: (item: NonEnGenre) =>
    postJson<Schemas['RetagGenresResponse']>('/api/audit/retag-genres', {}, {
      query: { path: item.path, current_genre: item.current_genre },
    }),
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
    deezer_album_id: string,
  ) =>
    postJson<Schemas['BackfillJobInfo'][]>(
      '/api/audit/incomplete-albums/download-missing',
      { path, positions, deezer_album_id },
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
  applyCatalogTag: (path: string, match: CatalogTrackMatch, version: string) =>
    postJson<{ success: boolean }>('/api/audit/tag-issues/apply-catalog', {
      path,
      expected_version: version,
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
      expected_version: issue.tag_version,
      title: issue.proposed?.title !== issue.title ? issue.proposed?.title : undefined,
      artist: issue.proposed?.artist !== issue.artist ? issue.proposed?.artist : undefined,
      album: issue.proposed?.album !== issue.album ? issue.proposed?.album : undefined,
      album_artist: issue.issues?.includes('missing_album_artist') ? issue.proposed?.album_artist : undefined,
      year: issue.proposed?.year !== issue.year ? issue.proposed?.year : undefined,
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
  decideCensorship: (itemID: number, decision: string | null, note: string, expected_audio_hash: string, expected_reference_hash: string) =>
    postJson<{ ok: boolean }>(
      `/api/audit/censorship-items/${itemID}/decision`,
      { decision, note, expected_audio_hash, expected_reference_hash },
    ),
  audioUrl: (itemID: number, reference = false, hash?: string) => {
    const params = new URLSearchParams()
    if (reference) params.set('reference', 'true')
    if (hash) params.set('expected_audio_hash', hash)
    return `/api/audit/censorship-items/${itemID}/audio${params.size ? '?' + params.toString() : ''}`
  },
}

export function auditError(
  result: { ok: boolean; error?: { message: string } } | undefined,
): string | null {
  return result && !result.ok
    ? (result.error?.message ?? 'Ошибка запроса')
    : null
}
