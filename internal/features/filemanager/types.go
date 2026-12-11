package filemanager

// BreadcrumbItem представляет элемент навигационной цепочки (хлебных крошек).
type BreadcrumbItem struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// DirectoryListingResponse представляет канонический ответ для файлового проводника и рабочей станции Puddletag.
type DirectoryListingResponse struct {
	CurrentPath      string           `json:"current_path"`
	ParentPath       *string          `json:"parent_path"`
	Breadcrumbs      []BreadcrumbItem `json:"breadcrumbs"`
	Items            []FileItem       `json:"items"`
	TotalDirectories int              `json:"total_directories"`
	TotalFiles       int              `json:"total_files"`
}

// FileItem представляет отдельный элемент файловой системы (аудиофайл или директорию) для медиатеки.
type FileItem struct {
	Name          string  `json:"name"`
	Path          string  `json:"path"`
	Type          string  `json:"type"` // "directory" или "file"
	IsDir         bool    `json:"is_dir"`
	Size          *int64  `json:"size,omitempty"`
	ModTime       string  `json:"mod_time,omitempty"`
	Extension     string  `json:"extension,omitempty"`
	TrackCount    *int    `json:"track_count,omitempty"` // Для каталогов: количество треков внутри
	TrackNumber   *int    `json:"track_number,omitempty"`
	TrackTotal    *int    `json:"track_total,omitempty"`
	DiscNumber    *int    `json:"disc_number,omitempty"`
	DiscTotal     *int    `json:"disc_total,omitempty"`
	Title         string  `json:"title,omitempty"`
	Artist        string  `json:"artist,omitempty"`
	Album         string  `json:"album,omitempty"`
	AlbumArtist   string  `json:"album_artist,omitempty"`
	Year          *int    `json:"year,omitempty"`
	Genre         string  `json:"genre,omitempty"`
	Duration      *int    `json:"duration,omitempty"`
	Bitrate       int     `json:"bitrate,omitempty"`
	HasCover      bool    `json:"has_cover"`
	HasLyrics     bool    `json:"has_lyrics,omitempty"`
	LyricsStatus  string  `json:"lyrics_status"`
	ID            *string `json:"id,omitempty"`
	StreamURL     *string `json:"stream_url,omitempty"`
	TrackID       int64   `json:"track_id,omitempty"`
	TrackHash     string  `json:"track_hash,omitempty"`
	DeezerID      string  `json:"deezer_id,omitempty"`
	SourceURL     string  `json:"source_url,omitempty"`
	AlbumDeezerID string  `json:"album_deezer_id,omitempty"`
}

// RedownloadRequest задает параметры повторной загрузки трека или альбома.
type RedownloadRequest struct {
	TargetURL    string `json:"target_url,omitempty"`
	ChooseSource bool   `json:"choose_source,omitempty"`
	Path         string `json:"path"`
	Type         string `json:"type,omitempty"` // "track" или "album"
	// Deprecated: accepted for compatibility; originals are always preserved.
	DeleteExisting bool `json:"delete_existing"`
}

// RedownloadResponse содержит результат инициации повторной загрузки.
type RedownloadResponse struct {
	Success   bool   `json:"success"`
	Message   string `json:"message"`
	JobID     string `json:"job_id,omitempty"`
	SourceURL string `json:"source_url,omitempty"`
	Deleted   bool   `json:"deleted"`
	Type      string `json:"type"` // "track" или "album"
}

// RenameRequest задает параметры переименования или перемещения файла/каталога.
type RenameRequest struct {
	OldPath string `json:"oldPath"`
	NewPath string `json:"newPath"`
}

// RenameResponse содержит результат операции переименования.
type RenameResponse struct {
	Success        bool     `json:"success"`
	OldPath        string   `json:"oldPath"`
	NewPath        string   `json:"newPath"`
	AffectedFiles  []string `json:"affected_files,omitempty"`
	AffectedTracks int      `json:"affected_tracks,omitempty"`
	Error          string   `json:"error,omitempty"`
}

// DeleteRequest содержит путь или список путей для удаления.
type DeleteRequest struct {
	Path  string   `json:"path,omitempty"`
	Paths []string `json:"paths,omitempty"`
}

// DeleteDirectoryRequest requires the caller to repeat the exact directory path.
type DeleteDirectoryRequest struct {
	Path        string `json:"path"`
	ConfirmPath string `json:"confirm_path"`
}

// DeleteResponse содержит результат удаления файла, каталога или пакета файлов.
type DeleteResponse struct {
	Success       bool     `json:"success"`
	Message       string   `json:"message"`
	DeletedTracks int      `json:"deleted_tracks,omitempty"`
	Path          string   `json:"path,omitempty"`
	DeletedPaths  []string `json:"deleted_paths,omitempty"`
	FailedPaths   []string `json:"failed_paths,omitempty"`
}

// ReorganizeResponse описывает результаты операции массовой реорганизации файлов.
type ReorganizeResponse struct {
	Success   bool     `json:"success"`
	Processed int      `json:"processed"`
	Renamed   int      `json:"renamed"`
	Errors    []string `json:"errors,omitempty"`
}
