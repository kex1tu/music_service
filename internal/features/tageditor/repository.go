package tageditor

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"music-manager/internal/services/resolver"
)

var (
	// ErrTrackNotFound возвращается, если трек по указанному пути отсутствует в базе данных.
	ErrTrackNotFound = errors.New("track not found in database")
	// ErrAlbumNotFound возвращается, если альбом не найден.
	ErrAlbumNotFound = errors.New("album not found in database")
)

// DBTX определяет универсальный контракт выполнения SQL-запросов (*sql.DB, *sql.Tx).
type DBTX interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// TrackRecord представляет запись трека из SQLite базы данных медиатеки.
type TrackRecord struct {
	ID               int64
	AlbumID          int64
	ArtistID         int64
	Title            string
	CleanTitle       string
	TrackNumber      int
	TrackTotal       int
	DiscNumber       int
	DiscTotal        int
	Duration         float64
	Bitrate          int
	FilePath         string
	FileSize         int64
	Mtime            float64
	FileHash         string
	HasEmbeddedCover bool
	LyricsStatus     string
	ArtistName       string
	AlbumTitle       string
	AlbumArtist      string
	Year             int
	CoverPath        string
	Genres           []string
}

// ToTrackTags конвертирует запись из БД в доменную структуру TrackTags.
func (tr TrackRecord) ToTrackTags() TrackTags {
	genreFormatted := ""
	if len(tr.Genres) > 0 {
		genreFormatted = strings.Join(tr.Genres, "\\\\")
	}
	return TrackTags{
		Path:         tr.FilePath,
		Title:        tr.Title,
		Artist:       tr.ArtistName,
		Album:        tr.AlbumTitle,
		AlbumArtist:  tr.AlbumArtist,
		Year:         tr.Year,
		Genre:        genreFormatted,
		TrackNumber:  tr.TrackNumber,
		TrackTotal:   tr.TrackTotal,
		DiscNumber:   tr.DiscNumber,
		DiscTotal:    tr.DiscTotal,
		Duration:     tr.Duration,
		Bitrate:      tr.Bitrate,
		HasCover:     tr.HasEmbeddedCover,
		LyricsStatus: tr.LyricsStatus,
	}
}

// TagRepository определяет контракт персистентного слоя SQLite WAL для редактора тегов.
type TagRepository interface {
	// 1. Поиск и чтение метаданных треков
	GetTrackByPath(ctx context.Context, relPath string) (*TrackRecord, error)
	GetTracksByAlbumID(ctx context.Context, albumID int64) ([]TrackRecord, error)
	GetTracksByFolderPath(ctx context.Context, folderPath string) ([]TrackRecord, error)

	// 2. Модификация тегов и путей
	UpdateTrackFilePath(ctx context.Context, oldPath, newPath string) error

	// 4. Связи жанров
	GetTrackGenres(ctx context.Context, trackID int64) ([]string, error)

	// 5. Системные настройки и MusicBrainz OAuth токены
	GetSetting(ctx context.Context, key string) (string, error)
	SetSetting(ctx context.Context, key, val string) error
	DeleteSetting(ctx context.Context, key string) error
	SaveMusicBrainzTokens(ctx context.Context, accessToken, refreshToken string, expiresAt time.Time, username string) error
	LoadMusicBrainzTokens(ctx context.Context) (accessToken, refreshToken, username string, expiresAt time.Time, err error)
	ClearMusicBrainzTokens(ctx context.Context) error
	SaveTokens(ctx context.Context, accessToken, refreshToken string, expiresAt time.Time, username string) error
	ClearTokens(ctx context.Context) error
}

// Repository реализует персистентный слой TagRepository поверх SQLite WAL.
type Repository struct {
	db DBTX
}

// NewRepository создает новый экземпляр репозитория TagEditor.
func NewRepository(db DBTX) *Repository {
	return &Repository{db: db}
}

// ----------------------------------------------------------------------------
// 1. Поиск и чтение метаданных треков
// ----------------------------------------------------------------------------

func scanTrackRecord(row interface{ Scan(dest ...any) error }) (*TrackRecord, error) {
	var tr TrackRecord
	var artName, albTitle, albArtist, covPath, hash sql.NullString
	var yr sql.NullInt64

	err := row.Scan(
		&tr.ID, &tr.AlbumID, &tr.ArtistID, &tr.Title, &tr.CleanTitle,
		&tr.TrackNumber, &tr.TrackTotal, &tr.DiscNumber, &tr.DiscTotal,
		&tr.Duration, &tr.Bitrate, &tr.FilePath, &tr.FileSize, &tr.Mtime,
		&hash, &tr.HasEmbeddedCover, &tr.LyricsStatus,
		&artName, &albTitle, &albArtist, &yr, &covPath,
	)
	if err != nil {
		return nil, err
	}

	if artName.Valid {
		tr.ArtistName = artName.String
	}
	if albTitle.Valid {
		tr.AlbumTitle = albTitle.String
	}
	if albArtist.Valid {
		tr.AlbumArtist = albArtist.String
	}
	if yr.Valid {
		tr.Year = int(yr.Int64)
	}
	if covPath.Valid {
		tr.CoverPath = covPath.String
	}
	if hash.Valid {
		tr.FileHash = hash.String
	}
	return &tr, nil
}

// GetTrackByPath возвращает запись трека из SQLite по относительному пути к файлу.
func (r *Repository) GetTrackByPath(ctx context.Context, relPath string) (*TrackRecord, error) {
	if r == nil || r.db == nil {
		return nil, ErrTrackNotFound
	}
	cleanRel := filepath.ToSlash(filepath.Clean(relPath))
	query := `
	SELECT t.id, t.album_id, t.artist_id, t.title, t.clean_title,
	       t.track_number, t.track_total, t.disc_number, t.disc_total,
	       t.duration, t.bitrate, t.file_path, t.file_size, t.mtime,
	       t.file_hash, t.has_embedded_cover, t.lyrics_status,
	       ar.name, al.title, al.album_artist, al.year, al.cover_path
	FROM tracks t
	LEFT JOIN artists ar ON t.artist_id = ar.id
	LEFT JOIN albums al ON t.album_id = al.id
	WHERE t.file_path = ? OR t.file_path = ?;
	`
	row := r.db.QueryRowContext(ctx, query, relPath, cleanRel)
	tr, err := scanTrackRecord(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrTrackNotFound
	}
	if err != nil {
		return nil, err
	}

	genres, err := r.GetTrackGenres(ctx, tr.ID)
	if err != nil {
		return nil, fmt.Errorf("GetTrackByPath: %w", err)
	}
	tr.Genres = genres
	return tr, nil
}

// GetTracksByAlbumID возвращает все треки указанного альбома.
func (r *Repository) GetTracksByAlbumID(ctx context.Context, albumID int64) ([]TrackRecord, error) {
	if r == nil || r.db == nil {
		return nil, nil
	}
	query := `
	SELECT t.id, t.album_id, t.artist_id, t.title, t.clean_title,
	       t.track_number, t.track_total, t.disc_number, t.disc_total,
	       t.duration, t.bitrate, t.file_path, t.file_size, t.mtime,
	       t.file_hash, t.has_embedded_cover, t.lyrics_status,
	       ar.name, al.title, al.album_artist, al.year, al.cover_path
	FROM tracks t
	LEFT JOIN artists ar ON t.artist_id = ar.id
	LEFT JOIN albums al ON t.album_id = al.id
	WHERE t.album_id = ?
	ORDER BY t.disc_number ASC, t.track_number ASC, t.file_path ASC;
	`
	rows, err := r.db.QueryContext(ctx, query, albumID)
	if err != nil {
		return nil, fmt.Errorf("GetTracksByAlbumID: query: %w", err)
	}
	defer rows.Close()

	var list []TrackRecord
	for rows.Next() {
		tr, err := scanTrackRecord(rows)
		if err != nil {
			return nil, fmt.Errorf("GetTracksByAlbumID: scan: %w", err)
		}
		list = append(list, *tr)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("GetTracksByAlbumID: iterate: %w", err)
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("GetTracksByAlbumID: close: %w", err)
	}
	for i := range list {
		genres, err := r.GetTrackGenres(ctx, list[i].ID)
		if err != nil {
			return nil, fmt.Errorf("GetTracksByAlbumID: %w", err)
		}
		list[i].Genres = genres
	}
	return list, nil
}

// GetTracksByFolderPath возвращает треки альбома по пути к его папке.
func (r *Repository) GetTracksByFolderPath(ctx context.Context, folderPath string) ([]TrackRecord, error) {
	if r == nil || r.db == nil {
		return nil, nil
	}
	cleanPath := filepath.ToSlash(filepath.Clean(folderPath))
	query := `
	SELECT t.id, t.album_id, t.artist_id, t.title, t.clean_title,
	       t.track_number, t.track_total, t.disc_number, t.disc_total,
	       t.duration, t.bitrate, t.file_path, t.file_size, t.mtime,
	       t.file_hash, t.has_embedded_cover, t.lyrics_status,
	       ar.name, al.title, al.album_artist, al.year, al.cover_path
	FROM tracks t
	JOIN albums al ON t.album_id = al.id
	LEFT JOIN artists ar ON t.artist_id = ar.id
	WHERE al.folder_path = ? OR al.folder_path = ?
	ORDER BY t.disc_number ASC, t.track_number ASC, t.file_path ASC;
	`
	rows, err := r.db.QueryContext(ctx, query, folderPath, cleanPath)
	if err != nil {
		return nil, fmt.Errorf("GetTracksByFolderPath: query: %w", err)
	}
	defer rows.Close()

	var list []TrackRecord
	for rows.Next() {
		tr, err := scanTrackRecord(rows)
		if err != nil {
			return nil, fmt.Errorf("GetTracksByFolderPath: scan: %w", err)
		}
		list = append(list, *tr)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("GetTracksByFolderPath: iterate: %w", err)
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("GetTracksByFolderPath: close: %w", err)
	}
	for i := range list {
		genres, err := r.GetTrackGenres(ctx, list[i].ID)
		if err != nil {
			return nil, fmt.Errorf("GetTracksByFolderPath: %w", err)
		}
		list[i].Genres = genres
	}
	return list, nil
}

// ----------------------------------------------------------------------------
// 2. Модификация тегов и путей
// ----------------------------------------------------------------------------

// UpdateTrackFilePath обновляет путь к файлу после переименования в Puddletag или Органайзере.
func (r *Repository) UpdateTrackFilePath(ctx context.Context, oldPath, newPath string) error {
	if r == nil || r.db == nil {
		return nil
	}
	oldClean := filepath.ToSlash(filepath.Clean(oldPath))
	newClean := filepath.ToSlash(filepath.Clean(newPath))

	query := `
	UPDATE tracks
	SET file_path = ?, is_path_valid = 1, path_violation_reason = '', updated_at = CURRENT_TIMESTAMP
	WHERE file_path = ? OR file_path = ?;
	`
	_, err := r.db.ExecContext(ctx, query, newClean, oldPath, oldClean)
	if err != nil {
		return err
	}

	_, _ = r.db.ExecContext(ctx, `
		UPDATE audit_issues
		SET file_path = ?, updated_at = CURRENT_TIMESTAMP
		WHERE file_path = ? OR file_path = ?;
	`, newClean, oldPath, oldClean)

	return nil
}

// ----------------------------------------------------------------------------
// 4. Связи жанров
// ----------------------------------------------------------------------------

// GetTrackGenres возвращает список канонических жанров для трека.
func (r *Repository) GetTrackGenres(ctx context.Context, trackID int64) ([]string, error) {
	if r == nil || r.db == nil {
		return nil, nil
	}
	query := `
	SELECT g.name
	FROM genres g
	JOIN track_genres tg ON g.id = tg.genre_id
	WHERE tg.track_id = ?
	ORDER BY g.name ASC;
	`
	rows, err := r.db.QueryContext(ctx, query, trackID)
	if err != nil {
		return nil, fmt.Errorf("GetTrackGenres: query: %w", err)
	}
	defer rows.Close()

	var genres []string
	for rows.Next() {
		var g string
		if err := rows.Scan(&g); err != nil {
			return nil, fmt.Errorf("GetTrackGenres: scan: %w", err)
		}
		if g != "" {
			genres = append(genres, g)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("GetTrackGenres: iterate: %w", err)
	}
	return genres, nil
}

// ----------------------------------------------------------------------------
// 5. Системные настройки и MusicBrainz OAuth токены
// ----------------------------------------------------------------------------

// GetSetting возвращает значение настройки из таблицы app_settings.
func (r *Repository) GetSetting(ctx context.Context, key string) (string, error) {
	if r == nil || r.db == nil {
		return "", nil
	}
	var val string
	err := r.db.QueryRowContext(ctx, "SELECT value FROM app_settings WHERE key = ?;", key).Scan(&val)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return val, err
}

// SetSetting сохраняет или обновляет значение настройки.
func (r *Repository) SetSetting(ctx context.Context, key, val string) error {
	if r == nil || r.db == nil {
		return nil
	}
	query := `
	INSERT INTO app_settings (key, value, updated_at)
	VALUES (?, ?, CURRENT_TIMESTAMP)
	ON CONFLICT(key) DO UPDATE SET
		value = excluded.value,
		updated_at = CURRENT_TIMESTAMP;
	`
	_, err := r.db.ExecContext(ctx, query, key, val)
	return err
}

// DeleteSetting удаляет настройку по ключу.
func (r *Repository) DeleteSetting(ctx context.Context, key string) error {
	if r == nil || r.db == nil {
		return nil
	}
	_, err := r.db.ExecContext(ctx, "DELETE FROM app_settings WHERE key = ?;", key)
	return err
}

const musicBrainzTokenKeys = `'mb_access_token','mb_refresh_token','mb_expires_at','mb_username'`

// SaveMusicBrainzTokens updates the session in one transaction.
func (r *Repository) SaveMusicBrainzTokens(ctx context.Context, accessToken, refreshToken string, expiresAt time.Time, username string) error {
	return r.writeMusicBrainzTokens(ctx, `
	INSERT INTO app_settings(key, value, updated_at) VALUES
	    ('mb_access_token', ?1, CURRENT_TIMESTAMP), ('mb_refresh_token', ?2, CURRENT_TIMESTAMP),
	    ('mb_expires_at', ?3, CURRENT_TIMESTAMP), ('mb_username', ?4, CURRENT_TIMESTAMP)
	ON CONFLICT(key) DO UPDATE SET value=excluded.value, updated_at=excluded.updated_at`,
		accessToken, refreshToken, expiresAt.UTC().Format(time.RFC3339), username)
}

func (r *Repository) writeMusicBrainzTokens(ctx context.Context, query string, args ...any) error {
	if conn, ok := r.db.(interface {
		BeginTx(context.Context, *sql.TxOptions) (*sql.Tx, error)
	}); ok {
		tx, err := conn.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			return err
		}
		return tx.Commit()
	}

	// WithTx already owns the connection. A savepoint rolls back this write alone.
	tx, ok := r.db.(*sql.Tx)
	if !ok {
		return errors.New("OAuth storage requires a SQLite transaction")
	}
	if _, err := tx.ExecContext(ctx, "SAVEPOINT musicbrainz_oauth"); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, query, args...); err != nil {
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer cancel()
		_, rollbackErr := tx.ExecContext(cleanupCtx, "ROLLBACK TO musicbrainz_oauth")
		_, releaseErr := tx.ExecContext(cleanupCtx, "RELEASE musicbrainz_oauth")
		return errors.Join(err, rollbackErr, releaseErr)
	}
	_, err := tx.ExecContext(ctx, "RELEASE musicbrainz_oauth")
	return err
}

// LoadMusicBrainzTokens reads the session in a single snapshot.
func (r *Repository) LoadMusicBrainzTokens(ctx context.Context) (accessToken, refreshToken, username string, expiresAt time.Time, err error) {
	rows, err := r.db.QueryContext(ctx, "SELECT key,value FROM app_settings WHERE key IN ("+musicBrainzTokenKeys+")")
	if err != nil {
		return "", "", "", time.Time{}, err
	}
	defer rows.Close()
	settings := make(map[string]string)
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return "", "", "", time.Time{}, err
		}
		settings[key] = value
	}
	if err := rows.Err(); err != nil {
		return "", "", "", time.Time{}, err
	}
	if settings["mb_access_token"] == "" {
		return "", "", "", time.Time{}, nil
	}
	expiresAt, _ = time.Parse(time.RFC3339Nano, settings["mb_expires_at"])
	return settings["mb_access_token"], settings["mb_refresh_token"], settings["mb_username"], expiresAt.UTC(), nil
}

// ClearMusicBrainzTokens deletes the session atomically.
func (r *Repository) ClearMusicBrainzTokens(ctx context.Context) error {
	return r.writeMusicBrainzTokens(ctx, "DELETE FROM app_settings WHERE key IN ("+musicBrainzTokenKeys+")")
}

// Compile-time checks for interface conformance
var (
	_ TagRepository                        = (*Repository)(nil)
	_ TokenPersistence                     = (*Repository)(nil)
	_ resolver.MusicBrainzTokenPersistence = (*Repository)(nil)
)

// SaveTokens реализует интерфейс TokenPersistence и resolver.MusicBrainzTokenPersistence.
func (r *Repository) SaveTokens(ctx context.Context, accessToken, refreshToken string, expiresAt time.Time, username string) error {
	return r.SaveMusicBrainzTokens(ctx, accessToken, refreshToken, expiresAt, username)
}

// ClearTokens реализует интерфейс TokenPersistence и resolver.MusicBrainzTokenPersistence.
func (r *Repository) ClearTokens(ctx context.Context) error {
	return r.ClearMusicBrainzTokens(ctx)
}
