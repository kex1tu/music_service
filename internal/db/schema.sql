-- Canonical SQLite schema for Music Service, version 17.
-- Generated from the current database implementation.

CREATE TABLE album_artists (
			album_id INTEGER NOT NULL REFERENCES albums(id) ON DELETE CASCADE,
			artist_id INTEGER NOT NULL REFERENCES artists(id) ON DELETE RESTRICT,
			position INTEGER NOT NULL CHECK (position >= 1),
			PRIMARY KEY (album_id, artist_id),
			UNIQUE (album_id, position)
		);

CREATE TABLE "albums" (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    artist_id INTEGER NOT NULL REFERENCES artists(id) ON DELETE CASCADE,
    title TEXT NOT NULL,
    clean_title TEXT NOT NULL,
    album_artist TEXT,
    year INTEGER,
    total_tracks INTEGER DEFAULT 0,
    total_discs INTEGER DEFAULT 1,
    cover_path TEXT,
    has_cover BOOLEAN DEFAULT 0,
    cover_mime TEXT,
    is_complete BOOLEAN DEFAULT 1,
    expected_tracks_count INTEGER DEFAULT 0,
    present_tracks_count INTEGER DEFAULT 0,
    folder_path TEXT NOT NULL,
    is_path_valid BOOLEAN DEFAULT 1,
    deezer_id TEXT,
    spotify_id TEXT,
    youtube_id TEXT,
    yandex_id TEXT,
    genius_id TEXT,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME DEFAULT CURRENT_TIMESTAMP, search_title TEXT, search_clean_title TEXT, catalog_checked_at DATETIME, catalog_revision INTEGER NOT NULL DEFAULT 0,
    UNIQUE(folder_path)
);

CREATE TABLE app_settings (
    key TEXT PRIMARY KEY,
    value TEXT NOT NULL DEFAULT '',
    updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE "artists" (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			clean_name TEXT NOT NULL,
			deezer_id TEXT, spotify_id TEXT, youtube_id TEXT, yandex_id TEXT, genius_id TEXT,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);

CREATE TABLE audit_issues (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    issue_type TEXT NOT NULL,
    entity_type TEXT NOT NULL,
    entity_id INTEGER,
    file_path TEXT,
    details TEXT,
    is_resolved BOOLEAN DEFAULT 0,
    is_auto_fixed BOOLEAN DEFAULT 0,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE censorship_cache (
 cache_key TEXT PRIMARY KEY,
 result_json TEXT NOT NULL,
 created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
, last_used_at INTEGER NOT NULL DEFAULT 0);

CREATE TABLE censorship_cloud_usage (
 provider TEXT NOT NULL,
 day TEXT NOT NULL,
 seconds INTEGER NOT NULL,
 PRIMARY KEY(provider,day)
);

CREATE TABLE censorship_evidence_archive (
		    item_id INTEGER PRIMARY KEY REFERENCES censorship_items(id) ON DELETE CASCADE,
		    result_json TEXT NOT NULL,
		    evidence_rows_json TEXT NOT NULL
		);

CREATE TABLE censorship_items (
 id INTEGER PRIMARY KEY AUTOINCREMENT,
 run_id TEXT NOT NULL REFERENCES censorship_runs(id) ON DELETE CASCADE,
 file_path TEXT NOT NULL,
 reference_path TEXT NOT NULL DEFAULT '',
 state TEXT NOT NULL DEFAULT 'queued',
 verdict TEXT NOT NULL DEFAULT 'not_checked',
 result_json TEXT NOT NULL DEFAULT '{}',
 error TEXT NOT NULL DEFAULT '',
 manual_decision TEXT NOT NULL DEFAULT '',
 manual_note TEXT NOT NULL DEFAULT '',
    attempt_token TEXT NOT NULL DEFAULT '', current_file_path TEXT, current_reference_path TEXT, audio_hash TEXT NOT NULL DEFAULT '', manual_audio_hash TEXT NOT NULL DEFAULT '', decided_at TEXT, manual_reference_audio_hash TEXT NOT NULL DEFAULT '',
 UNIQUE(run_id,file_path)
);

CREATE TABLE censorship_runs (
 id TEXT PRIMARY KEY,
 state TEXT NOT NULL DEFAULT 'queued',
 provider TEXT NOT NULL DEFAULT 'local',
 options_json TEXT NOT NULL,
 created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
 updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE censorship_transcripts (
 cache_key TEXT PRIMARY KEY,
 transcript_json TEXT NOT NULL,
 created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE download_jobs (
    id TEXT PRIMARY KEY,
    status TEXT NOT NULL,
    source TEXT NOT NULL,
    url TEXT NOT NULL,
    progress REAL DEFAULT 0.0,
    current_step TEXT DEFAULT '',
    total_tracks INTEGER DEFAULT 0,
    completed_tracks INTEGER DEFAULT 0,
    error TEXT,
    target_album_path TEXT,
    is_backfill BOOLEAN DEFAULT 0,
    album_title TEXT,
    artist_name TEXT,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
, backfill_selection TEXT, artist_id INTEGER REFERENCES artists(id) ON DELETE SET NULL, selection_json TEXT, owner_user_id TEXT REFERENCES users(id) ON DELETE SET NULL);

CREATE TABLE genres (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL UNIQUE,
    is_valid_en BOOLEAN DEFAULT 1,
    canonical_en_name TEXT
);

CREATE TABLE library_artist_conflicts (
			file_path TEXT NOT NULL,
			artist_name TEXT NOT NULL,
			album_artist INTEGER NOT NULL,
			resolved_artist_id INTEGER REFERENCES artists(id) ON DELETE SET NULL,
			PRIMARY KEY (file_path, album_artist)
		);

CREATE TABLE library_index_pending (
    target_path TEXT PRIMARY KEY,
    source_path TEXT NOT NULL,
    source_is_staging INTEGER NOT NULL,
    merge_into_target INTEGER NOT NULL,
    delete_kind INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE radar_download_receipt_history (
			release_id INTEGER NOT NULL REFERENCES radar_releases(id) ON DELETE CASCADE,
			job_id TEXT NOT NULL,
			PRIMARY KEY (release_id, job_id)
		);

CREATE TABLE radar_download_receipts (
			release_id INTEGER PRIMARY KEY REFERENCES radar_releases(id) ON DELETE CASCADE,
			job_id TEXT NOT NULL
		, previous_job_id TEXT NOT NULL DEFAULT '');

CREATE TABLE "radar_release_artists" (
			release_id INTEGER NOT NULL REFERENCES radar_releases(id) ON DELETE CASCADE,
			credit_name TEXT NOT NULL,
			artist_id INTEGER REFERENCES artists(id) ON DELETE RESTRICT
		);

CREATE TABLE radar_release_sources (
			release_id INTEGER NOT NULL REFERENCES radar_releases(id) ON DELETE CASCADE,
			provider TEXT NOT NULL,
			external_id TEXT NOT NULL CHECK (external_id <> ''),
			source_url TEXT NOT NULL DEFAULT '',
			title TEXT NOT NULL,
			artist_name TEXT NOT NULL,
			tracklist TEXT, credits_json TEXT CHECK (credits_json IS NULL OR json_valid(credits_json)),
			PRIMARY KEY (release_id, provider, external_id)
		);

CREATE TABLE "radar_releases" (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    artist_name TEXT NOT NULL,
    clean_artist_name TEXT NOT NULL,
    title TEXT NOT NULL,
    clean_title TEXT NOT NULL,
    release_type TEXT NOT NULL, -- 'album', 'single', 'ep', 'compilation'
    release_date TEXT,          -- 'YYYY-MM-DD' or 'YYYY'
    year INTEGER,
    cover_url TEXT,
    track_count INTEGER DEFAULT 1,
    deezer_id TEXT,
    musicbrainz_id TEXT,
    shazam_id TEXT,
    source_url TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'new', -- 'new', 'in_library', 'version_exists', 'downloaded', 'ignored'
    is_radar BOOLEAN DEFAULT 0,         -- 1 если дата релиза за последние 2 года
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    identity_key TEXT UNIQUE, tracklist TEXT
, search_title TEXT, search_clean_title TEXT, auto_download_enqueued_at DATETIME, has_catalog_credits INTEGER NOT NULL DEFAULT 0);

CREATE TABLE release_tracklist (
			album_id INTEGER NOT NULL REFERENCES albums(id) ON DELETE CASCADE,
			disc_number INTEGER NOT NULL CHECK (disc_number > 0),
			track_number INTEGER NOT NULL CHECK (track_number > 0),
			title TEXT NOT NULL,
			artist_id INTEGER NOT NULL REFERENCES artists(id) ON DELETE RESTRICT,
			artist_credit TEXT NOT NULL,
			expected_duration INTEGER NOT NULL DEFAULT 0,
			deezer_id TEXT NOT NULL DEFAULT '',
			deezer_url TEXT NOT NULL DEFAULT '',
			isrc TEXT NOT NULL DEFAULT '',
			is_present INTEGER NOT NULL DEFAULT 0 CHECK (is_present IN (0, 1)),
			PRIMARY KEY (album_id, disc_number, track_number)
		);

CREATE TABLE track_genres (
    track_id INTEGER NOT NULL REFERENCES tracks(id) ON DELETE CASCADE,
    genre_id INTEGER NOT NULL REFERENCES genres(id) ON DELETE CASCADE,
    PRIMARY KEY (track_id, genre_id)
);

CREATE TABLE "tracked_artists" (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL, clean_name TEXT NOT NULL, is_followed BOOLEAN DEFAULT 1,
			auto_download BOOLEAN DEFAULT 0, custom_search_alias TEXT, deezer_id TEXT,
			musicbrainz_id TEXT, yandex_id TEXT, last_checked_at DATETIME,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP, updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			artist_id INTEGER REFERENCES artists(id) ON DELETE RESTRICT
		);

CREATE TABLE tracks (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    album_id INTEGER NOT NULL REFERENCES albums(id) ON DELETE CASCADE,
    artist_id INTEGER NOT NULL REFERENCES artists(id) ON DELETE CASCADE,
    title TEXT NOT NULL,
    clean_title TEXT NOT NULL,
    track_number INTEGER DEFAULT 1,
    track_total INTEGER DEFAULT 1,
    disc_number INTEGER DEFAULT 1,
    disc_total INTEGER DEFAULT 1,
    duration REAL DEFAULT 0.0,
    bitrate INTEGER,
    file_path TEXT NOT NULL UNIQUE,
    file_size INTEGER NOT NULL,
    mtime REAL NOT NULL,
    file_hash TEXT,
    has_embedded_cover BOOLEAN DEFAULT 0,
    lyrics_status TEXT DEFAULT 'none',
    lyrics_path TEXT,
    is_path_valid BOOLEAN DEFAULT 1,
    path_violation_reason TEXT,
    suggested_path TEXT,
    deezer_id TEXT,
    spotify_id TEXT,
    isrc TEXT,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
, search_title TEXT, search_clean_title TEXT, source_url TEXT);

CREATE TABLE users (
			id TEXT PRIMARY KEY NOT NULL,
			email TEXT NOT NULL COLLATE NOCASE UNIQUE,
			password_hash TEXT NOT NULL,
			role TEXT NOT NULL CHECK(role IN ('user', 'admin')),
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		);

CREATE INDEX idx_album_artists_artist ON album_artists(artist_id, album_id);

CREATE INDEX idx_albums_artist_id ON albums(artist_id);

CREATE INDEX idx_albums_clean ON albums(clean_title);

CREATE INDEX idx_albums_complete ON albums(is_complete);

CREATE INDEX idx_albums_deezer ON albums(deezer_id);

CREATE INDEX idx_albums_search_title ON albums(search_title);

CREATE INDEX idx_artists_clean ON artists(clean_name);

CREATE INDEX idx_artists_deezer_id ON artists(deezer_id) WHERE deezer_id IS NOT NULL;

CREATE INDEX idx_artists_name ON artists(name);

CREATE INDEX idx_audit_issues_entity ON audit_issues(entity_type, entity_id);

CREATE INDEX idx_censorship_active ON censorship_runs(state);

CREATE INDEX idx_censorship_cache_last_used ON censorship_cache(last_used_at);

CREATE INDEX idx_censorship_current_file ON censorship_items(coalesce(current_file_path,file_path));

CREATE INDEX idx_censorship_current_reference ON censorship_items(coalesce(current_reference_path,reference_path));

CREATE INDEX idx_censorship_history ON censorship_runs(created_at DESC,id DESC);

CREATE INDEX idx_censorship_manual_audio ON censorship_items(manual_audio_hash,decided_at DESC,id DESC)
		    WHERE manual_decision!='' AND manual_audio_hash!='';

CREATE INDEX idx_censorship_queue ON censorship_items(run_id,state,id);

CREATE INDEX idx_download_jobs_artist_id ON download_jobs(artist_id) WHERE artist_id IS NOT NULL;

CREATE INDEX idx_download_jobs_artist_id_unlinked ON download_jobs(music_search_key(artist_name)) WHERE artist_id IS NULL;

CREATE INDEX idx_download_jobs_owner_created
			ON download_jobs(owner_user_id, created_at DESC);

CREATE INDEX idx_download_jobs_status_created ON download_jobs(status, created_at);

CREATE INDEX idx_genres_valid ON genres(is_valid_en);

CREATE INDEX idx_library_artist_conflicts_resolved ON library_artist_conflicts(resolved_artist_id) WHERE resolved_artist_id IS NOT NULL;

CREATE INDEX idx_library_index_pending_source ON library_index_pending(source_path)
    WHERE source_is_staging = 0;

CREATE UNIQUE INDEX idx_radar_release_artists_artist ON radar_release_artists(artist_id, release_id) WHERE artist_id IS NOT NULL;

CREATE INDEX idx_radar_release_artists_release ON radar_release_artists(release_id);

CREATE INDEX idx_radar_release_artists_unlinked ON radar_release_artists(music_search_key(credit_name)) WHERE artist_id IS NULL;

CREATE UNIQUE INDEX idx_radar_release_artists_unlinked_name ON radar_release_artists(release_id, credit_name) WHERE artist_id IS NULL;

CREATE INDEX idx_radar_release_sources_lookup ON radar_release_sources(provider, external_id, release_id);

CREATE INDEX idx_radar_releases_artist_status ON radar_releases(clean_artist_name, status);

CREATE INDEX idx_radar_releases_clean_title ON radar_releases(clean_title);

CREATE INDEX idx_radar_releases_is_radar ON radar_releases(is_radar);

CREATE INDEX idx_radar_releases_search_title ON radar_releases(search_title);

CREATE INDEX idx_radar_releases_status ON radar_releases(status);

CREATE INDEX idx_release_tracklist_artist ON release_tracklist(artist_id);

CREATE INDEX idx_track_genres_genre ON track_genres(genre_id);

CREATE INDEX idx_tracked_artists_artist_id ON tracked_artists(artist_id) WHERE artist_id IS NOT NULL;

CREATE INDEX idx_tracked_artists_artist_id_unlinked ON tracked_artists(music_search_key(name)) WHERE artist_id IS NULL;

CREATE INDEX idx_tracked_artists_clean ON tracked_artists(clean_name);

CREATE INDEX idx_tracked_artists_followed ON tracked_artists(is_followed);

CREATE INDEX idx_tracks_album ON tracks(album_id);

CREATE INDEX idx_tracks_artist_id ON tracks(artist_id);

CREATE INDEX idx_tracks_clean ON tracks(clean_title);

CREATE INDEX idx_tracks_hash ON tracks(file_hash);

CREATE INDEX idx_tracks_isrc ON tracks(music_search_key(COALESCE(isrc, '')));

CREATE INDEX idx_tracks_lyrics ON tracks(lyrics_status);

CREATE INDEX idx_tracks_path_valid ON tracks(is_path_valid);

CREATE INDEX idx_tracks_search_title ON tracks(search_title);

CREATE TRIGGER albums_search_insert
				AFTER INSERT ON albums BEGIN
					UPDATE albums SET search_title = music_search_key(new.title),
						search_clean_title = music_search_key(new.clean_title)
					WHERE id = new.id;
				END;

CREATE TRIGGER albums_search_update
				AFTER UPDATE OF title, clean_title ON albums BEGIN
					UPDATE albums SET search_title = music_search_key(new.title),
						search_clean_title = music_search_key(new.clean_title)
					WHERE id = new.id;
				END;

CREATE TRIGGER link_new_artist AFTER INSERT ON artists BEGIN
			UPDATE tracked_artists SET artist_id = NEW.id
			WHERE artist_id IS NULL AND music_search_key(name) = NEW.clean_name
				AND COALESCE((SELECT CASE WHEN COUNT(*) = 1 THEN MIN(id) END FROM artists WHERE name != '' AND name = trim(tracked_artists.name)), CASE WHEN (
					SELECT COUNT(*) FROM tracked_artists siblings WHERE siblings.clean_name = music_search_key(tracked_artists.name)
				) <= 1 THEN (SELECT CASE WHEN COUNT(*) = 1 THEN MIN(id) END
		FROM artists WHERE clean_name != '' AND clean_name = music_search_key(tracked_artists.name)) END) = NEW.id;
			UPDATE OR IGNORE radar_release_artists SET artist_id = NEW.id
			WHERE artist_id IS NULL
		AND NOT EXISTS (SELECT 1 FROM radar_release_sources s
			WHERE s.release_id = radar_release_artists.release_id AND s.credits_json IS NOT NULL)
		AND music_search_key(credit_name) = NEW.clean_name
				AND COALESCE((SELECT CASE WHEN COUNT(*) = 1 THEN MIN(id) END FROM artists WHERE name != '' AND name = trim(radar_release_artists.credit_name)), (SELECT CASE WHEN COUNT(*) = 1 THEN MIN(id) END
		FROM artists WHERE clean_name != '' AND clean_name = music_search_key(radar_release_artists.credit_name))) = NEW.id;
		END;

CREATE TRIGGER link_radar_artists_insert AFTER INSERT ON radar_releases
			WHEN NEW.has_catalog_credits = 0 BEGIN
	INSERT INTO radar_release_artists (release_id, credit_name, artist_id)
	SELECT NEW.id, names.value, COALESCE((SELECT CASE WHEN COUNT(*) = 1 THEN MIN(id) END FROM artists WHERE name != '' AND name = trim(names.value)), (SELECT CASE WHEN COUNT(*) = 1 THEN MIN(id) END
		FROM artists WHERE clean_name != '' AND clean_name = music_search_key(names.value)))
	FROM json_each(music_artist_credit_parts(NEW.artist_name)) names
	WHERE names.value <> '' AND (names.value = NEW.artist_name OR COALESCE((SELECT CASE WHEN COUNT(*) = 1 THEN MIN(id) END FROM artists WHERE name != '' AND name = trim(NEW.artist_name)), (SELECT CASE WHEN COUNT(*) = 1 THEN MIN(id) END
		FROM artists WHERE clean_name != '' AND clean_name = music_search_key(NEW.artist_name))) IS NULL)
	ON CONFLICT DO NOTHING;
 END;

CREATE TRIGGER link_radar_artists_update AFTER UPDATE OF artist_name ON radar_releases
			WHEN NEW.has_catalog_credits = 0 AND NEW.artist_name IS NOT OLD.artist_name
			BEGIN DELETE FROM radar_release_artists WHERE release_id = NEW.id;

	INSERT INTO radar_release_artists (release_id, credit_name, artist_id)
	SELECT NEW.id, names.value, COALESCE((SELECT CASE WHEN COUNT(*) = 1 THEN MIN(id) END FROM artists WHERE name != '' AND name = trim(names.value)), (SELECT CASE WHEN COUNT(*) = 1 THEN MIN(id) END
		FROM artists WHERE clean_name != '' AND clean_name = music_search_key(names.value)))
	FROM json_each(music_artist_credit_parts(NEW.artist_name)) names
	WHERE names.value <> '' AND (names.value = NEW.artist_name OR COALESCE((SELECT CASE WHEN COUNT(*) = 1 THEN MIN(id) END FROM artists WHERE name != '' AND name = trim(NEW.artist_name)), (SELECT CASE WHEN COUNT(*) = 1 THEN MIN(id) END
		FROM artists WHERE clean_name != '' AND clean_name = music_search_key(NEW.artist_name))) IS NULL)
	ON CONFLICT DO NOTHING;
 END;

CREATE TRIGGER link_tracked_artists_artist_id_insert AFTER INSERT ON tracked_artists
				WHEN NEW.artist_id IS NULL AND trim(NEW.name) != ''
				BEGIN
					UPDATE tracked_artists SET artist_id = COALESCE((SELECT CASE WHEN COUNT(*) = 1 THEN MIN(id) END FROM artists WHERE name != '' AND name = trim(NEW.name)), CASE WHEN (
					SELECT COUNT(*) FROM tracked_artists siblings WHERE siblings.clean_name = music_search_key(NEW.name)
				) <= 1 THEN (SELECT CASE WHEN COUNT(*) = 1 THEN MIN(id) END
		FROM artists WHERE clean_name != '' AND clean_name = music_search_key(NEW.name)) END) WHERE rowid = NEW.rowid;
				END;

CREATE TRIGGER link_tracked_artists_update AFTER UPDATE OF name ON tracked_artists WHEN (NEW.name) IS NOT (OLD.name)
			BEGIN
				UPDATE tracked_artists SET
				artist_id = CASE
					WHEN NEW.name IS OLD.name OR NEW.artist_id IS NOT OLD.artist_id THEN NEW.artist_id
					ELSE COALESCE((SELECT CASE WHEN COUNT(*) = 1 THEN MIN(id) END FROM artists WHERE name != '' AND name = trim(NEW.name)), CASE WHEN (
					SELECT COUNT(*) FROM tracked_artists siblings WHERE siblings.clean_name = music_search_key(NEW.name)
				) <= 1 THEN (SELECT CASE WHEN COUNT(*) = 1 THEN MIN(id) END
		FROM artists WHERE clean_name != '' AND clean_name = music_search_key(NEW.name)) END) END WHERE rowid = NEW.rowid;
			END;

CREATE TRIGGER radar_releases_search_insert
				AFTER INSERT ON radar_releases BEGIN
					UPDATE radar_releases SET search_title = music_search_key(new.title),
						search_clean_title = music_search_key(new.clean_title)
					WHERE id = new.id;
				END;

CREATE TRIGGER radar_releases_search_update
				AFTER UPDATE OF title, clean_title ON radar_releases BEGIN
					UPDATE radar_releases SET search_title = music_search_key(new.title),
						search_clean_title = music_search_key(new.clean_title)
					WHERE id = new.id;
				END;

CREATE TRIGGER tracks_lyrics_status_insert BEFORE INSERT ON tracks
			WHEN NEW.lyrics_status NOT IN ('none','lrc','txt') BEGIN
				SELECT RAISE(ABORT, 'invalid lyrics status');
			END;

CREATE TRIGGER tracks_lyrics_status_update BEFORE UPDATE OF lyrics_status ON tracks
			WHEN NEW.lyrics_status NOT IN ('none','lrc','txt') BEGIN
				SELECT RAISE(ABORT, 'invalid lyrics status');
			END;

CREATE TRIGGER tracks_search_insert
				AFTER INSERT ON tracks BEGIN
					UPDATE tracks SET search_title = music_search_key(new.title),
						search_clean_title = music_search_key(new.clean_title)
					WHERE id = new.id;
				END;

CREATE TRIGGER tracks_search_update
				AFTER UPDATE OF title, clean_title ON tracks BEGIN
					UPDATE tracks SET search_title = music_search_key(new.title),
						search_clean_title = music_search_key(new.clean_title)
					WHERE id = new.id;
				END;

PRAGMA user_version = 17;
