import { downloadsApi, type DownloadJob, type DownloadTracksResponse, type ResolvedTrack, type TrackTags } from '../../shared/api'
import { isTrackReadyForImport } from '../downloader/utils/formatters'

export type StagedRow = { jobId: string; path: string; identity: string; group: string; label: string; single: boolean; tags: TrackTags & { path: string } }
export type StagedJob = { job: DownloadJob; rows: StagedRow[] }

export function canEditStaging(job: DownloadJob): boolean {
  return !job.is_redownload && !job.cleanup_pending && (job.status === 'READY' || job.status === 'PARTIAL_READY')
}

export function validJobId(id: string): boolean {
  return /^[a-zA-Z0-9_-]+$/.test(id)
}

// The server must identify an existing converted file in this exact job.
// Never synthesize a filename or accept a path in another job or MUSIC_DIR.
export function stagedPath(jobId: string, value: string | null | undefined): string | null {
  if (!validJobId(jobId) || !value || value.includes('\\') || value.includes('\u0000')) return null
  const bare = value.replace(/^(?:tmp_downloads|tmp)\//, '')
  const parts = bare.split('/')
  if (parts.length !== 3 || parts[0] !== jobId || parts[1] !== 'converted' ||
      !parts[2] || !parts[2].toLowerCase().endsWith('.mp3')) return null
  return 'tmp_downloads/' + bare
}

function rowFor(jobId: string, track: ResolvedTrack, data: DownloadTracksResponse): StagedRow | null {
  const path = stagedPath(jobId, track.converted_path)
  if (!path || !isTrackReadyForImport(track) || !track.track_id) return null
  const artist = [track.album_artist, track.artist, data.album_artist].map((value) => value?.trim()).find(Boolean) || 'Unknown Artist'
  const album = (track.album || '').trim()
  const single = !album || /^(single|singles)$/i.test(album)
  const title = single ? (track.title.trim() || 'Single') : album
  const group = JSON.stringify([artist.toLowerCase(), single ? 'singles' : 'album', single ? '' : album.toLowerCase()])
  const tags = {
    path, title: track.title, artist: track.artist, album: title, album_artist: artist,
    year: track.year && track.year > 0 ? track.year : data.year && data.year > 0 ? data.year : undefined,
    genre: track.genre ?? data.genre ?? '',
    track_number: track.track_number || 1, track_total: track.track_total ?? data.track_total,
    disc_number: track.disc_number || 1, disc_total: track.disc_total ?? data.disc_total,
    duration: track.duration, lyrics_status: 'none' as const,
  }
  return { jobId, path, group, single, label: single ? 'Синглы — ' + artist : artist + ' — ' + album,
    identity: JSON.stringify([track.track_id, track.audio_source_url, tags]), tags }
}

export function stagingRows(jobId: string, data: DownloadTracksResponse): StagedRow[] {
  if (data.job_id !== jobId || data.is_backfill) throw new Error('Состав задачи изменился')
  const rows = (data.tracks ?? []).map((track) => rowFor(jobId, track, data)).filter((row): row is StagedRow => row !== null)
  if (new Set(rows.map((row) => row.path)).size !== rows.length) throw new Error('Неоднозначные пути скачанных дорожек')
  return rows
}

export async function readStagedJob(id: string, signal?: AbortSignal): Promise<StagedJob> {
  const result = await downloadsApi.getJob(id, signal)
  if (!result.ok) throw new Error(result.error.message)
  const job = result.data
  if (job.id !== id || !canEditStaging(job)) throw new Error('Задача больше не готова к редактированию')
  if (job.is_backfill) return { job, rows: [] }
  const tracks = await downloadsApi.getJobTracks(id, signal)
  if (!tracks.ok) throw new Error(tracks.error.message)
  return { job, rows: stagingRows(id, tracks.data) }
}
