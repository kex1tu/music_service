package db

import (
	"context"
	"database/sql"
)

// QueryRadarReleaseDetail reads the stored release and its tracklist without
// changing the feed/discography shape or consulting external providers.
func QueryRadarReleaseDetail(ctx context.Context, conn interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, id int64) (*RadarReleaseEntity, sql.NullString, error) {
	const query = `
	SELECT rr.id, rr.artist_name, rr.clean_artist_name, rr.title, rr.clean_title,
		rr.release_type, COALESCE(rr.release_date, ''), rr.year, COALESCE(rr.cover_url, ''),
		rr.track_count, COALESCE(rr.deezer_id, ''), COALESCE(rr.musicbrainz_id, ''),
		COALESCE(rr.shazam_id, ''), rr.source_url, rr.status, rr.is_radar,
		rr.created_at, rr.updated_at, rr.tracklist,
		COALESCE((SELECT job_id FROM radar_download_receipts WHERE release_id=rr.id), '')
	FROM radar_releases rr WHERE rr.id = ? LIMIT 1`
	var release RadarReleaseEntity
	var isRadar int
	var tracklist sql.NullString
	err := conn.QueryRowContext(ctx, query, id).Scan(
		&release.ID, &release.ArtistName, &release.CleanArtistName,
		&release.Title, &release.CleanTitle, &release.ReleaseType,
		&release.ReleaseDate, &release.Year, &release.CoverURL, &release.TrackCount,
		&release.DeezerID, &release.MusicBrainzID, &release.ShazamID,
		&release.SourceURL, &release.Status, &isRadar,
		&release.CreatedAt, &release.UpdatedAt, &tracklist, &release.DownloadReceiptJobID,
	)
	if err != nil {
		return nil, sql.NullString{}, err
	}
	release.IsRadar = isRadar == 1
	return &release, tracklist, nil
}
