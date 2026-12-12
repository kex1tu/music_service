import type {
  BatchSaveTagsRequest,
  DownloadJob,
  DownloadJobStatus,
  DownloadPreflightResponse,
  DownloadTracksResponse,
  MatchEvaluation,
  ReleaseCandidateItem,
  ResolvedTrack,
  VersionPolicy,
} from '../../shared/api'

export type InputMode = 'single' | 'batch'

export type SourceOption =
  | 'auto'
  | 'soundcloud'
  | 'deezer'
  | 'yandex'
  | 'spotify'
  | 'applemusic'
  | 'youtube'

export type DiscographyFilter = 'all' | 'album' | 'single' | 'compilation'

export type FeedbackMessage = {
  kind: 'info' | 'success' | 'warning' | 'error'
  text: string
}

export type TrackPickerContext = {
  jobId: string | null
  trackId: string
  trackNumber: number
  title: string
  artist: string
  album: string
  expectedDuration: number
  isrc: string
}

export type ReleasePickerContext = {
  jobId: string
  artist: string
  album: string
  targetTracks: ResolvedTrack[]
  initialPolicy: VersionPolicy
}

export type RedownloadRequestDraft = {
  path: string
  type: 'track' | 'album'
  targetUrl: string
}

export type StatusTone = 'neutral' | 'info' | 'warning' | 'success' | 'error'

export type PipelineStepState = 'pending' | 'active' | 'waiting' | 'completed'

export type {
  BatchSaveTagsRequest,
  DownloadJob,
  DownloadJobStatus,
  DownloadPreflightResponse,
  DownloadTracksResponse,
  MatchEvaluation,
  ReleaseCandidateItem,
  ResolvedTrack,
  VersionPolicy,
}
