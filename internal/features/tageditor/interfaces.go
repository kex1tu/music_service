package tageditor

import (
	"context"
	"net/http"

	"music-manager/internal/id3"
	"music-manager/internal/services/lyrics"
	"music-manager/internal/services/organizer"
	"music-manager/internal/services/resolver"
)

// PathOrganizer определяет контракт для перемещения и канонической раскладки альбомов.
type PathOrganizer interface {
	HasTrackChanger() bool
	MoveAlbumInto(target, fallbackAlbum, fallbackAlbumArtist string, tracks []id3.TrackTags, coverBase64 string) (*organizer.OrganizerResult, error)
	MoveAlbum(sourceDir string, fallbackAlbum, fallbackAlbumArtist string, tracks []id3.TrackTags, coverBase64 string) (*organizer.OrganizerResult, error)
}

// LyricsService определяет контракт чтения, поиска и сохранения текстов песен (.lrc / .txt).
type LyricsService interface {
	GetLyrics(relPath string) (*lyrics.LyricsResponse, error)
	SearchLyrics(ctx context.Context, artist, title, album string, duration int) (*lyrics.LyricsSearchResult, error)
	SaveLyrics(relPath string, content string, kind string) error
	DeleteLyrics(relPath string) (bool, error)
}

// DeezerCatalog определяет контракт взаимодействия с каталогом Deezer API.
type DeezerCatalog interface {
	SearchAlbums(ctx context.Context, query string) ([]resolver.DeezerAlbum, error)
	GetAlbum(ctx context.Context, albumID string) (*resolver.DeezerAlbum, error)
	SearchTracks(ctx context.Context, query string) ([]resolver.DeezerTrack, error)
	GetTrack(ctx context.Context, trackID string) (*resolver.DeezerTrack, error)
	TrackYearAndGenre(ctx context.Context, track *resolver.DeezerTrack) (int, string)
}

// MusicBrainzCatalog определяет контракт взаимодействия с базой MusicBrainz.
type MusicBrainzCatalog interface {
	SearchArtists(ctx context.Context, query string) ([]resolver.MusicBrainzArtist, error)
	GetArtistReleaseGroups(ctx context.Context, id string) ([]resolver.CatalogReleaseSummary, error)
	SearchReleases(ctx context.Context, query string) ([]resolver.CatalogReleaseSummary, error)
	SearchReleasesWithClient(ctx context.Context, query string, client *http.Client) ([]resolver.CatalogReleaseSummary, error)
	GetRelease(ctx context.Context, mbid string) (*resolver.CatalogReleaseDetails, error)
}

// ShazamCatalog определяет контракт взаимодействия с поиском Apple/Shazam и songrec.
type ShazamCatalog interface {
	Search(ctx context.Context, query string) ([]resolver.CatalogReleaseSummary, error)
	RecognizeAudioFile(ctx context.Context, fullFilePath string) (*resolver.CatalogReleaseDetails, error)
}

// AcoustIDProvider определяет контракт акустического распознавания дорожек по отпечаткам Chromaprint.
type AcoustIDProvider interface {
	Recognize(ctx context.Context, audioPath string) (*resolver.CatalogReleaseDetails, error)
}

// ArtistEnricher определяет контракт для автоматического парсинга приглашенных исполнителей (feat.).
type ArtistEnricher interface {
	EnrichTrackArtists(ctx context.Context, title string, currentArtists []string) []string
}
