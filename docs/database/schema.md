# Схема SQLite v17

Справочник деклараций, восстановленный по миграциям и сверенный с фактическим DDL новой БД версии 17. Порядок полей сгруппирован для чтения; это не исполняемый дамп. NULL допустим при отсутствии NOT NULL с учётом правил SQLite для первичных ключей. INTEGER, TEXT, REAL, BOOLEAN и DATETIME — объявленные типы, не строгие типы хранения; BOOLEAN обычно 0/1, DATETIME не отдельный storage class. Уникальные ограничения создают внутренние индексы. Для повторной сверки используйте [процедуру](migrations.md).

## Медиатека

### artists

Исполнители, включая одноимённых артистов; имя не является уникальным.

```sql
id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, clean_name TEXT NOT NULL, deezer_id TEXT,
spotify_id TEXT, youtube_id TEXT, yandex_id TEXT, genius_id TEXT, created_at DATETIME DEFAULT CURRENT_TIMESTAMP
```

### albums

Локальный релиз, идентифицируемый уникальным каталогом.

```sql
id INTEGER PRIMARY KEY AUTOINCREMENT, artist_id INTEGER NOT NULL REFERENCES artists(id) ON DELETE CASCADE,
title TEXT NOT NULL, clean_title TEXT NOT NULL, album_artist TEXT, year INTEGER, total_tracks INTEGER DEFAULT 0,
total_discs INTEGER DEFAULT 1, cover_path TEXT, has_cover BOOLEAN DEFAULT 0, cover_mime TEXT,
is_complete BOOLEAN DEFAULT 1, expected_tracks_count INTEGER DEFAULT 0, present_tracks_count INTEGER DEFAULT 0,
folder_path TEXT NOT NULL, is_path_valid BOOLEAN DEFAULT 1, deezer_id TEXT, spotify_id TEXT, youtube_id TEXT,
yandex_id TEXT, genius_id TEXT, created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
updated_at DATETIME DEFAULT CURRENT_TIMESTAMP, UNIQUE(folder_path), search_title TEXT, search_clean_title TEXT,
catalog_checked_at DATETIME, catalog_revision INTEGER NOT NULL DEFAULT 0
```

### tracks

Индекс физического аудиофайла; путь уникален.

```sql
id INTEGER PRIMARY KEY AUTOINCREMENT, album_id INTEGER NOT NULL REFERENCES albums(id) ON DELETE CASCADE,
artist_id INTEGER NOT NULL REFERENCES artists(id) ON DELETE CASCADE, title TEXT NOT NULL,
clean_title TEXT NOT NULL, track_number INTEGER DEFAULT 1, track_total INTEGER DEFAULT 1,
disc_number INTEGER DEFAULT 1, disc_total INTEGER DEFAULT 1, duration REAL DEFAULT 0.0, bitrate INTEGER,
file_path TEXT NOT NULL UNIQUE, file_size INTEGER NOT NULL, mtime REAL NOT NULL, file_hash TEXT,
has_embedded_cover BOOLEAN DEFAULT 0, lyrics_status TEXT DEFAULT 'none', lyrics_path TEXT,
is_path_valid BOOLEAN DEFAULT 1, path_violation_reason TEXT, suggested_path TEXT, deezer_id TEXT, spotify_id TEXT,
isrc TEXT, created_at DATETIME DEFAULT CURRENT_TIMESTAMP, updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
search_title TEXT, search_clean_title TEXT, source_url TEXT
```

### genres

Справочник жанров.

```sql
id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL UNIQUE, is_valid_en BOOLEAN DEFAULT 1,
canonical_en_name TEXT
```

### track_genres

Связь треков с жанрами.

```sql
track_id INTEGER NOT NULL REFERENCES tracks(id) ON DELETE CASCADE,
genre_id INTEGER NOT NULL REFERENCES genres(id) ON DELETE CASCADE, PRIMARY KEY (track_id, genre_id)
```

### album_artists

Упорядоченные кредиты исполнителей альбома.

```sql
album_id INTEGER NOT NULL REFERENCES albums(id) ON DELETE CASCADE,
artist_id INTEGER NOT NULL REFERENCES artists(id) ON DELETE RESTRICT,
position INTEGER NOT NULL CHECK (position >= 1), PRIMARY KEY (album_id, artist_id), UNIQUE (album_id, position)
```

### release_tracklist

Подтверждённые позиции каталожного треклиста и наличие файла.

```sql
album_id INTEGER NOT NULL REFERENCES albums(id) ON DELETE CASCADE,
disc_number INTEGER NOT NULL CHECK (disc_number > 0), track_number INTEGER NOT NULL CHECK (track_number > 0),
title TEXT NOT NULL, artist_id INTEGER NOT NULL REFERENCES artists(id) ON DELETE RESTRICT,
artist_credit TEXT NOT NULL, expected_duration INTEGER NOT NULL DEFAULT 0, deezer_id TEXT NOT NULL DEFAULT '',
deezer_url TEXT NOT NULL DEFAULT '', isrc TEXT NOT NULL DEFAULT '',
is_present INTEGER NOT NULL DEFAULT 0 CHECK (is_present IN (0, 1)),
PRIMARY KEY (album_id, disc_number, track_number)
```

### library_artist_conflicts

Неоднозначности сопоставления исполнителей.

```sql
file_path TEXT NOT NULL, artist_name TEXT NOT NULL, album_artist INTEGER NOT NULL,
resolved_artist_id INTEGER REFERENCES artists(id) ON DELETE SET NULL, PRIMARY KEY (file_path, album_artist)
```

### library_index_pending

Незавершённое согласование файловых изменений с индексом.

```sql
target_path TEXT PRIMARY KEY, source_path TEXT NOT NULL, source_is_staging INTEGER NOT NULL,
merge_into_target INTEGER NOT NULL, delete_kind INTEGER NOT NULL DEFAULT 0
```

## Аккаунты, загрузки и настройки

### users

Пользователи и роли; пароль хранится только как хеш.

```sql
id TEXT PRIMARY KEY NOT NULL, email TEXT NOT NULL COLLATE NOCASE UNIQUE, password_hash TEXT NOT NULL,
role TEXT NOT NULL CHECK(role IN ('user', 'admin')), created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
```

### download_jobs

Очередь и состояние заданий, включая сериализованные выборки и владельца.

```sql
id TEXT PRIMARY KEY, status TEXT NOT NULL, source TEXT NOT NULL, url TEXT NOT NULL, progress REAL DEFAULT 0.0,
current_step TEXT DEFAULT '', total_tracks INTEGER DEFAULT 0, completed_tracks INTEGER DEFAULT 0, error TEXT,
target_album_path TEXT, is_backfill BOOLEAN DEFAULT 0, album_title TEXT, artist_name TEXT,
created_at DATETIME DEFAULT CURRENT_TIMESTAMP, updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
backfill_selection TEXT, artist_id INTEGER REFERENCES artists(id) ON DELETE SET NULL, selection_json TEXT,
owner_user_id TEXT REFERENCES users(id) ON DELETE SET NULL
```

### app_settings

Настройки ключ–значение.

```sql
key TEXT PRIMARY KEY, value TEXT NOT NULL DEFAULT '', updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
```

## Радар

### tracked_artists

Подписки и настройки мониторинга.

```sql
id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, clean_name TEXT NOT NULL, is_followed BOOLEAN DEFAULT 1,
auto_download BOOLEAN DEFAULT 0, custom_search_alias TEXT, deezer_id TEXT, musicbrainz_id TEXT, yandex_id TEXT,
last_checked_at DATETIME, created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
updated_at DATETIME DEFAULT CURRENT_TIMESTAMP, artist_id INTEGER REFERENCES artists(id) ON DELETE RESTRICT
```

### radar_releases

Каталожные релизы, независимо от локальных альбомов.

```sql
id INTEGER PRIMARY KEY AUTOINCREMENT, artist_name TEXT NOT NULL, clean_artist_name TEXT NOT NULL,
title TEXT NOT NULL, clean_title TEXT NOT NULL, release_type TEXT NOT NULL, release_date TEXT, year INTEGER,
cover_url TEXT, track_count INTEGER DEFAULT 1, deezer_id TEXT, musicbrainz_id TEXT, shazam_id TEXT,
source_url TEXT NOT NULL, status TEXT NOT NULL DEFAULT 'new', is_radar BOOLEAN DEFAULT 0,
created_at DATETIME DEFAULT CURRENT_TIMESTAMP, updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
identity_key TEXT UNIQUE, tracklist TEXT, search_title TEXT, search_clean_title TEXT,
auto_download_enqueued_at DATETIME, has_catalog_credits INTEGER NOT NULL DEFAULT 0
```

### radar_release_artists

Кредиты каталожных релизов, в том числе ещё не связанные с локальными артистами.

```sql
release_id INTEGER NOT NULL REFERENCES radar_releases(id) ON DELETE CASCADE, credit_name TEXT NOT NULL,
artist_id INTEGER REFERENCES artists(id) ON DELETE RESTRICT
```

### radar_release_sources

Источники каталожного релиза и данные поставщика.

```sql
release_id INTEGER NOT NULL REFERENCES radar_releases(id) ON DELETE CASCADE, provider TEXT NOT NULL,
external_id TEXT NOT NULL CHECK (external_id <> ''), source_url TEXT NOT NULL DEFAULT '', title TEXT NOT NULL,
artist_name TEXT NOT NULL, tracklist TEXT,
credits_json TEXT CHECK (credits_json IS NULL OR json_valid(credits_json)),
PRIMARY KEY (release_id, provider, external_id)
```

### radar_download_receipts

Последняя квитанция постановки релиза в очередь.

```sql
release_id INTEGER PRIMARY KEY REFERENCES radar_releases(id) ON DELETE CASCADE, job_id TEXT NOT NULL,
previous_job_id TEXT NOT NULL DEFAULT ''
```

### radar_download_receipt_history

История квитанций для защиты от повторной постановки.

```sql
release_id INTEGER NOT NULL REFERENCES radar_releases(id) ON DELETE CASCADE, job_id TEXT NOT NULL,
PRIMARY KEY (release_id, job_id)
```

## Аудит и анализ цензуры

### audit_issues

Найденные проблемы медиатеки; entity_id полиморфный, без FK.

```sql
id INTEGER PRIMARY KEY AUTOINCREMENT, issue_type TEXT NOT NULL, entity_type TEXT NOT NULL, entity_id INTEGER,
file_path TEXT, details TEXT, is_resolved BOOLEAN DEFAULT 0, is_auto_fixed BOOLEAN DEFAULT 0,
created_at DATETIME DEFAULT CURRENT_TIMESTAMP, updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
```

### censorship_runs

Запуски проверок.

```sql
id TEXT PRIMARY KEY, state TEXT NOT NULL DEFAULT 'queued', provider TEXT NOT NULL DEFAULT 'local',
options_json TEXT NOT NULL, created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
```

### censorship_items

Позиции проверок, результаты и ручные решения.

```sql
id INTEGER PRIMARY KEY AUTOINCREMENT, run_id TEXT NOT NULL REFERENCES censorship_runs(id) ON DELETE CASCADE,
file_path TEXT NOT NULL, reference_path TEXT NOT NULL DEFAULT '', state TEXT NOT NULL DEFAULT 'queued',
verdict TEXT NOT NULL DEFAULT 'not_checked', result_json TEXT NOT NULL DEFAULT '{}',
error TEXT NOT NULL DEFAULT '', manual_decision TEXT NOT NULL DEFAULT '', manual_note TEXT NOT NULL DEFAULT '',
attempt_token TEXT NOT NULL DEFAULT '', UNIQUE(run_id,file_path), current_file_path TEXT,
current_reference_path TEXT, audio_hash TEXT NOT NULL DEFAULT '', manual_audio_hash TEXT NOT NULL DEFAULT '',
decided_at TEXT, manual_reference_audio_hash TEXT NOT NULL DEFAULT ''
```

### censorship_cache

Кэш результатов анализа.

```sql
cache_key TEXT PRIMARY KEY, result_json TEXT NOT NULL, created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
last_used_at INTEGER NOT NULL DEFAULT 0
```

### censorship_transcripts

Кэш транскрипций.

```sql
cache_key TEXT PRIMARY KEY, transcript_json TEXT NOT NULL, created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
```

### censorship_evidence_archive

Архив несовпавших исторических доказательств миграции 12.

```sql
item_id INTEGER PRIMARY KEY REFERENCES censorship_items(id) ON DELETE CASCADE, result_json TEXT NOT NULL,
evidence_rows_json TEXT NOT NULL
```

### censorship_cloud_usage

Учёт использования облачного анализа по поставщику и дню.

```sql
provider TEXT NOT NULL, day TEXT NOT NULL, seconds INTEGER NOT NULL, PRIMARY KEY(provider,day)
```

## Дополнительные ограничения

- tracks: триггеры проверки lyrics_status на none/lrc/txt при INSERT и UPDATE; NULL не запрещён отдельным NOT NULL.
- radar_release_artists: нет явного PRIMARY KEY; частичные UNIQUE (artist_id, release_id) при ненулевом artist_id и (release_id, credit_name) при NULL artist_id.
- Удалённые таблицы ранних версий: missing_tracks, pinned_track_sources, soundcloud_uncensored_cache, download_source_selections, radio_history, artist_relations, censorship_evidence. Они не входят в новую БД версии 17.

Источники: [DDL v1](../../internal/db/schema.sql), [реестр миграций](../../internal/db/migrations.go), [связи](relationships.md), [индексы](indexes-and-search.md).
