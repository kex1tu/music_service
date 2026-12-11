package filemanager

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"

	"music-manager/internal/db"
)

// DBTX определяет контракт для выполнения SQL-запросов (совместим с *sql.DB и *sql.Tx).
type DBTX interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// Repository определяет методы доступа к данным медиатеки в SQLite WAL.
type Repository interface {
	GetTracksMetadataCache(ctx context.Context) (map[string]FileItem, error)
	DeleteTrackByPath(ctx context.Context, relPath string) (int64, error)
	DeleteDirectoryRecords(ctx context.Context, dirRelPath string) (int64, error)
	UpdateTrackPath(ctx context.Context, oldRelPath, newRelPath string) error
	GetAlbumCoverPath(ctx context.Context, folderPath string) (string, error)
	UpdateAlbumCoverStatus(ctx context.Context, folderPath, coverPath, coverMime string) error
	GetTrackDetailsForRedownload(ctx context.Context, relPath string) (artist, title, album, deezerID, pinnedURL string, duration int, albumDeezerID string, err error)
	GetAlbumDetailsForRedownload(ctx context.Context, dirRelPath string) (artist, album, deezerID string, err error)
}

// SQLiteRepository реализует Repository поверх базы SQLite.
type SQLiteRepository struct {
	db DBTX
}

// NewRepository создает новый экземпляр репозитория FileManager.
func NewRepository(db DBTX) *SQLiteRepository {
	return &SQLiteRepository{db: db}
}

// GetTracksMetadataCache извлекает облегченный кэш метаданных всех треков для мгновенного построения дерева файлов.
func (r *SQLiteRepository) GetTracksMetadataCache(ctx context.Context) (map[string]FileItem, error) {
	query := `
	SELECT 
		t.file_path, 
		COALESCE(t.id, 0),
		COALESCE(t.file_hash, ''),
		t.track_number, 
		t.track_total,
		t.disc_number,
		t.disc_total,
		t.title, 
		COALESCE(ar.name, ''), 
		COALESCE(al.title, ''), 
		COALESCE(al.album_artist, ''),
		COALESCE(al.year, 0),
		COALESCE(t.duration, 0.0), 
		COALESCE(t.bitrate, 320),
		(t.has_embedded_cover OR al.has_cover), 
		COALESCE(t.lyrics_status, 'none'),
		COALESCE((SELECT GROUP_CONCAT(g.name, '\\') FROM track_genres tg JOIN genres g ON tg.genre_id = g.id WHERE tg.track_id = t.id), ''),
		COALESCE(t.deezer_id, ''),
		COALESCE(t.source_url, ''),
		COALESCE(al.deezer_id, '')
	FROM tracks t
	LEFT JOIN albums al ON t.album_id = al.id
	LEFT JOIN artists ar ON t.artist_id = ar.id;
	`
	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("GetTracksMetadataCache: query: %w", err)
	}
	defer rows.Close()

	cache := make(map[string]FileItem)
	for rows.Next() {
		var it FileItem
		var fPath sql.NullString
		var id int64
		var fHash sql.NullString
		var trkNum, trkTot, discNum, discTot, yr sql.NullInt64
		var title, artist, album, albArtist, lyrStatus, genre sql.NullString
		var durVal sql.NullFloat64
		var bit sql.NullInt64
		var cov sql.NullBool
		var dzID, pinnedURL, albDzID sql.NullString

		if err := rows.Scan(
			&fPath, &id, &fHash, &trkNum, &trkTot, &discNum, &discTot,
			&title, &artist, &album, &albArtist, &yr,
			&durVal, &bit, &cov, &lyrStatus, &genre,
			&dzID, &pinnedURL, &albDzID,
		); err != nil {
			return nil, fmt.Errorf("GetTracksMetadataCache: scan: %w", err)
		}
		if !fPath.Valid || fPath.String == "" {
			continue
		}
		cleanPath := filepath.ToSlash(fPath.String)
		it.Path = cleanPath
		it.TrackID = id
		it.TrackHash = fHash.String
		if trkNum.Valid && trkNum.Int64 > 0 {
			num := int(trkNum.Int64)
			it.TrackNumber = &num
		}
		if trkTot.Valid && trkTot.Int64 > 0 {
			num := int(trkTot.Int64)
			it.TrackTotal = &num
		}
		if discNum.Valid && discNum.Int64 > 0 {
			num := int(discNum.Int64)
			it.DiscNumber = &num
		}
		if discTot.Valid && discTot.Int64 > 0 {
			num := int(discTot.Int64)
			it.DiscTotal = &num
		}
		if yr.Valid && yr.Int64 > 0 {
			y := int(yr.Int64)
			it.Year = &y
		}
		it.Title = title.String
		it.Artist = artist.String
		it.Album = album.String
		it.AlbumArtist = albArtist.String
		it.Genre = genre.String
		dur := int(durVal.Float64)
		it.Duration = &dur
		it.Bitrate = int(bit.Int64)
		it.HasCover = cov.Bool
		lyr := lyrStatus.String
		if lyr == "synced" {
			lyr = "lrc"
		} else if lyr == "plain" {
			lyr = "txt"
		}
		it.LyricsStatus = lyr
		it.HasLyrics = lyr == "lrc" || lyr == "txt"
		it.DeezerID = dzID.String
		it.SourceURL = pinnedURL.String
		it.AlbumDeezerID = albDzID.String

		cache[cleanPath] = it
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("GetTracksMetadataCache: iterate: %w", err)
	}
	return cache, nil
}

// DeleteTrackByPath удаляет трек по относительному пути и атомарно очищает осиротевшие альбомы и артистов.
func (r *SQLiteRepository) DeleteTrackByPath(ctx context.Context, relPath string) (int64, error) {
	return db.DeleteLibraryTracks(ctx, r.db, relPath, false)
}

// DeleteDirectoryRecords удаляет индекс треков внутри заданной директории.
func (r *SQLiteRepository) DeleteDirectoryRecords(ctx context.Context, dirRelPath string) (int64, error) {
	return db.DeleteLibraryTracks(ctx, r.db, dirRelPath, true)
}

// UpdateTrackPath обновляет путь к файлу трека и связанные задачи аудита.
func (r *SQLiteRepository) UpdateTrackPath(ctx context.Context, oldRelPath, newRelPath string) error {
	_, err := r.db.ExecContext(ctx, "UPDATE tracks SET file_path = ?, updated_at = CURRENT_TIMESTAMP WHERE file_path = ?", newRelPath, oldRelPath)
	if err != nil {
		return err
	}
	_, _ = r.db.ExecContext(ctx, "UPDATE audit_issues SET file_path = ? WHERE file_path = ?", newRelPath, oldRelPath)
	return nil
}

// GetAlbumCoverPath returns the currently indexed sidecar path for a library album.
func (r *SQLiteRepository) GetAlbumCoverPath(ctx context.Context, folderPath string) (string, error) {
	var coverPath sql.NullString
	root := db.AlbumRoot(filepath.ToSlash(folderPath))
	if err := r.db.QueryRowContext(ctx, "SELECT cover_path FROM albums WHERE folder_path = ?", root).Scan(&coverPath); err != nil {
		if err == sql.ErrNoRows {
			return "", nil
		}
		return "", fmt.Errorf("GetAlbumCoverPath: %w", err)
	}
	return coverPath.String, nil
}

// UpdateAlbumCoverStatus stores the surviving sidecar and recomputes the album
// aggregate in the same transaction, including covers embedded in any track.
func (r *SQLiteRepository) UpdateAlbumCoverStatus(ctx context.Context, folderPath, coverPath, coverMime string) error {
	var tx *sql.Tx
	ownedTx := false
	switch pool := r.db.(type) {
	case *sql.Tx:
		tx = pool
	case interface {
		BeginTx(context.Context, *sql.TxOptions) (*sql.Tx, error)
	}:
		var err error
		tx, err = pool.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("UpdateAlbumCoverStatus: begin: %w", err)
		}
		ownedTx = true
	default:
		return fmt.Errorf("UpdateAlbumCoverStatus requires a SQLite transaction")
	}
	if ownedTx {
		defer tx.Rollback()
	}

	// Acquire the SQLite writer before reading album state. A deferred WAL
	// transaction must not upgrade from a stale read snapshot after another writer commits.
	if _, err := tx.ExecContext(ctx, "UPDATE albums SET cover_path = cover_path WHERE 0"); err != nil {
		return fmt.Errorf("UpdateAlbumCoverStatus: acquire writer: %w", err)
	}

	root := db.AlbumRoot(filepath.ToSlash(folderPath))
	var albumID int64
	if err := tx.QueryRowContext(ctx, "SELECT id FROM albums WHERE folder_path = ?", root).Scan(&albumID); err != nil {
		if err == sql.ErrNoRows {
			return nil
		}
		return fmt.Errorf("UpdateAlbumCoverStatus: find album: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE albums
		SET cover_path = NULLIF(?1, ''), cover_mime = NULLIF(?2, ''),
			updated_at = CURRENT_TIMESTAMP
		WHERE id = ?3`, coverPath, coverMime, albumID); err != nil {
		return fmt.Errorf("UpdateAlbumCoverStatus: save sidecar: %w", err)
	}
	if err := db.RefreshLibraryAlbum(ctx, tx, albumID); err != nil {
		return fmt.Errorf("UpdateAlbumCoverStatus: refresh aggregate: %w", err)
	}
	if ownedTx {
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("UpdateAlbumCoverStatus: commit: %w", err)
		}
	}
	return nil
}

// GetTrackDetailsForRedownload извлекает необходимые метаданные и идентификаторы трека для повторной загрузки.
func (r *SQLiteRepository) GetTrackDetailsForRedownload(ctx context.Context, relPath string) (artist, title, album, deezerID, pinnedURL string, duration int, albumDeezerID string, err error) {
	cleanRel := filepath.ToSlash(filepath.Clean(relPath))
	query := `
	SELECT 
		COALESCE(ar.name, ''), 
		COALESCE(t.title, ''), 
		COALESCE(al.title, ''), 
		COALESCE(t.deezer_id, ''), 
		COALESCE(t.source_url, ''),
		COALESCE(t.duration, 0.0), 
		COALESCE(al.deezer_id, '')
	FROM tracks t
	JOIN albums al ON t.album_id = al.id
	JOIN artists ar ON t.artist_id = ar.id
	WHERE t.file_path = ? OR t.file_path = ?
	LIMIT 1;
	`
	var dur float64
	row := r.db.QueryRowContext(ctx, query, cleanRel, relPath)
	err = row.Scan(&artist, &title, &album, &deezerID, &pinnedURL, &dur, &albumDeezerID)
	duration = int(dur)
	return
}

// GetAlbumDetailsForRedownload извлекает метаданные и deezer_id альбома по пути к его директории.
func (r *SQLiteRepository) GetAlbumDetailsForRedownload(ctx context.Context, dirRelPath string) (artist, album, deezerID string, err error) {
	cleanRel := filepath.ToSlash(filepath.Clean(dirRelPath))
	// 1. Попытка прямого сопоставления по folder_path альбома
	query := `
	SELECT COALESCE(ar.name, al.album_artist, ''), COALESCE(al.title, ''), COALESCE(al.deezer_id, '')
	FROM albums al
	JOIN artists ar ON al.artist_id = ar.id
	WHERE al.folder_path = ? OR al.folder_path = ?
	LIMIT 1;
	`
	row := r.db.QueryRowContext(ctx, query, cleanRel, dirRelPath)
	err = row.Scan(&artist, &album, &deezerID)
	if err == nil && (artist != "" || album != "") {
		return artist, album, deezerID, nil
	}

	// 2. Фоллбэк: поиск трека внутри этой папки
	prefix := cleanRel + "/%"
	query2 := `
	SELECT COALESCE(ar.name, ''), COALESCE(al.title, ''), COALESCE(al.deezer_id, '')
	FROM tracks t
	JOIN albums al ON t.album_id = al.id
	JOIN artists ar ON t.artist_id = ar.id
	WHERE t.file_path LIKE ?
	LIMIT 1;
	`
	row2 := r.db.QueryRowContext(ctx, query2, prefix)
	err = row2.Scan(&artist, &album, &deezerID)
	return
}
