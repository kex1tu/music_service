# Индексы и SQL-поиск

## Индексы по основным сценариям

| Таблица | Индекс или ограничение | Назначение |
| --- | --- | --- |
| artists | idx_artists_clean, idx_artists_name, idx_artists_deezer_id (partial) | Имена и ID провайдера |
| albums | UNIQUE(folder_path), idx_albums_artist_id, idx_albums_deezer, idx_albums_clean, idx_albums_complete | Идентификация папки, связи, аудит |
| tracks | UNIQUE(file_path), idx_tracks_album, idx_tracks_artist_id, idx_tracks_clean, idx_tracks_hash, idx_tracks_path_valid, idx_tracks_lyrics | Поиск пути, join, аудит |
| tracks | idx_tracks_isrc | Индекс выражения music_search_key(COALESCE(isrc, '')) |
| albums / tracks / radar_releases | idx_*_search_title | Материализованные нормализованные заголовки |
| album_artists | idx_album_artists_artist | Поиск альбомов по исполнителю |
| track_genres | idx_track_genres_genre | Обратная связь по жанру |
| release_tracklist | idx_release_tracklist_artist | Позиции по исполнителю |
| library_index_pending | idx_library_index_pending_source (partial) | Согласование файловых операций |
| download_jobs | idx_download_jobs_status_created, idx_download_jobs_owner_created, idx_download_jobs_artist_id (partial) | Очередь, история, фильтр владельца |
| radar_releases | UNIQUE(identity_key), idx_radar_releases_artist_status, idx_radar_releases_status, idx_radar_releases_is_radar, idx_radar_releases_clean_title | Каталожная идентичность, фильтры |
| radar_release_sources | idx_radar_release_sources_lookup | Провайдер и внешний ID |
| radar_release_artists | idx_radar_release_artists_artist, idx_radar_release_artists_unlinked_name (partial UNIQUE); idx_radar_release_artists_release | Кредиты |
| audit_issues | idx_audit_issues_entity | Полиморфная сущность |
| censorship_items | idx_censorship_queue, idx_censorship_current_file, idx_censorship_current_reference, idx_censorship_manual_audio | Очередь анализа, текущие пути, решения |
| censorship_runs / censorship_cache | idx_censorship_history, idx_censorship_active, idx_censorship_cache_last_used | История, состояние, очистка |

На чистой БД версии 17 проверено 48 явно созданных индексов и 13 триггеров. Таблица выше перечисляет основные прикладные индексы, а не все объекты. В число 48 не включены системные autoindex для PK/UNIQUE. Полный список, включая внутренние индексы, можно исследовать через pragma_index_list и pragma_index_xinfo; DDL явно созданных индексов выводится по [процедуре](migrations.md).

## Поиск

[QueryLibrarySearch](../../internal/db/library_search.go) нормализует строку через textkey.Search и выполняет параметризованные запросы. Для заголовков используются search_title и search_clean_title; триггеры INSERT/UPDATE поддерживают их через music_search_key. Поиск подстроки выполняется через instr, а не FTS5. Библиотека учитывает кредиты артиста, аудит ограничивает поиск треков и альбомов заголовками. Запросы JOIN связывают трек с альбомом и артистом; результаты имеют LIMIT (по умолчанию 50 на каждую группу).

```sql
SELECT t.id, t.title, ar.name, al.title
FROM tracks t
JOIN albums al ON al.id = t.album_id
JOIN artists ar ON ar.id = t.artist_id
WHERE instr(t.search_title, ?1) > 0
   OR instr(t.search_clean_title, ?1) > 0
LIMIT ?2;
```

B-tree обычно не ускоряет произвольный substring-предикат instr. Индексы полезны для равенства, join, сортировки и подходящих фильтров; фактический план зависит от статистики и данных. Проверять EXPLAIN QUERY PLAN на синтетической базе, не обещать отсутствие сканирования. Физический поиск папок в UI — отдельный сценарий безопасного обхода ФС, не тот же SQL-запрос.

Источники: [library_search.go](../../internal/db/library_search.go), [library_search_keys.go](../../internal/db/library_search_keys.go), [migration 13](../../internal/db/migration_013_audit_consistency.go).
