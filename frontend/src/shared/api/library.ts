import { getJson, postJson, request, requestBinary, type ApiResult, type BinaryResponse } from './client'
import type { components } from './generated/openapi'

export type LibraryListing = components['schemas']['DirectoryListingResponse']
export type LibraryItem = NonNullable<LibraryListing['items']>[number]
export type GetTagsResponse = components['schemas']['GetTagsResponse']
export type BatchEditRequest = components['schemas']['BatchEditTagsRequest']
export type BatchEditResponse = components['schemas']['BatchEditTagsResponse']
export type CoverSearchItem = components['schemas']['CoverSearchResultItem']
export type CatalogSearchResponse = components['schemas']['CatalogSearchResponse']
export type CatalogReleaseSummary = components['schemas']['CatalogReleaseSummary']
export type CatalogReleaseDetails = components['schemas']['CatalogReleaseDetails']
export type RecognizeAudioResponse = components['schemas']['RecognizeAudioResponse']
export type MusicBrainzOAuthStatus = components['schemas']['MusicBrainzOAuthStatus']
export type LyricsResponse = components['schemas']['LyricsResponse']
export type LyricsSearchResult = components['schemas']['LyricsSearchResult']

export type DirectorySearchResponse = {
  items: { name: string; path: string }[]
  total: number
  limit: number
  offset: number
}

export type RenamePatternResult = {
  current_path: string
  new_path: string
  status: 'ok' | 'conflict' | 'error'
  error?: string
}

export const libraryApi = {
  list(path: string, signal?: AbortSignal): Promise<ApiResult<LibraryListing>> {
    return getJson('/files', { query: { path }, signal })
  },
  directories(query: string, limit = 50, offset = 0, signal?: AbortSignal): Promise<ApiResult<DirectorySearchResponse>> {
    return getJson('/files/directories', { query: { query, limit, offset }, signal })
  },
  tags(path: string, signal?: AbortSignal): Promise<ApiResult<GetTagsResponse>> {
    return getJson('/tags', { query: { path }, signal })
  },
  save(requestBody: BatchEditRequest, signal?: AbortSignal): Promise<ApiResult<BatchEditResponse>> {
    return postJson('/tags/batch-edit', requestBody, { signal })
  },
  deleteFiles(paths: string[]): Promise<ApiResult<components['schemas']['DeleteFileResponse']>> {
    return request('/files', { method: 'DELETE', query: { library_files: true }, body: { paths } })
  },
  deleteDirectory(path: string): Promise<ApiResult<components['schemas']['DeleteFileResponse']>> {
    return request('/api/files/directory', { method: 'DELETE', body: { path, confirm_path: path } })
  },
  cover(path: string, signal?: AbortSignal): Promise<ApiResult<BinaryResponse>> {
    return requestBinary('/tags/cover', { method: 'GET', query: { path }, signal })
  },
  searchCovers(query: string, signal?: AbortSignal): Promise<ApiResult<CoverSearchItem[]>> {
    return getJson('/tags/covers/search', { query: { query }, signal })
  },
  searchCatalog(query: string, signal?: AbortSignal): Promise<ApiResult<CatalogSearchResponse>> {
    return getJson('/api/catalog/search', { query: { query }, signal })
  },
  catalogRelease(source: 'deezer' | 'musicbrainz', id: string, signal?: AbortSignal): Promise<ApiResult<CatalogReleaseDetails>> {
    const path = source === 'deezer'
      ? `/api/catalog/deezer/album/${encodeURIComponent(id)}`
      : `/api/catalog/musicbrainz/release/${encodeURIComponent(id)}`
    return getJson(path as `/${string}`, { signal })
  },
  recognizeAudio(path: string, signal?: AbortSignal): Promise<ApiResult<RecognizeAudioResponse>> {
    return postJson('/tags/recognize-audio', { path }, { signal })
  },
  musicBrainzStatus(signal?: AbortSignal): Promise<ApiResult<MusicBrainzOAuthStatus>> {
    return getJson('/api/auth/musicbrainz/status', { signal })
  },
  musicBrainzLogin(signal?: AbortSignal): Promise<ApiResult<{ url: string; redirect_uri: string }>> {
    return getJson('/api/auth/musicbrainz/login', { query: { format: 'json' }, signal })
  },
  musicBrainzDisconnect(signal?: AbortSignal): Promise<ApiResult<{ success: boolean }>> {
    return postJson('/api/auth/musicbrainz/disconnect', {}, { signal })
  },
  lyrics(path: string, signal?: AbortSignal): Promise<ApiResult<LyricsResponse>> {
    return getJson('/lyrics', { query: { path }, signal })
  },
  searchLyrics(artist: string, title: string, album: string, duration: number, signal?: AbortSignal): Promise<ApiResult<LyricsSearchResult>> {
    return getJson('/lyrics/search', { query: { artist, title, album, duration }, signal })
  },
  saveLyrics(track_path: string, content: string, kind: 'lrc' | 'txt', signal?: AbortSignal): Promise<ApiResult<{ success: boolean }>> {
    return postJson('/lyrics', { track_path, content, kind }, { signal })
  },
  deleteLyrics(path: string, signal?: AbortSignal): Promise<ApiResult<{ success: boolean; deleted: string[] | null }>> {
    return request('/lyrics', { method: 'DELETE', query: { path }, signal })
  },
  renamePreview(items: { current_path: string; new_name: string }[], signal?: AbortSignal): Promise<ApiResult<RenamePatternResult[]>> {
    return postJson('/files/rename-pattern', { items, dry_run: true }, { signal })
  },
  rename(items: { current_path: string; new_name: string }[], signal?: AbortSignal): Promise<ApiResult<RenamePatternResult[]>> {
    return postJson('/files/rename-pattern', { items, dry_run: false }, { signal })
  },
}
