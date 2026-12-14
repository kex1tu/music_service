# Связи и ограничения

| Родитель | Дочернее поле | Кардинальность | ON DELETE |
| --- | --- | --- | --- |
| artists.id | albums.artist_id | 1:N | CASCADE |
| artists.id | tracks.artist_id | 1:N | CASCADE |
| albums.id | tracks.album_id | 1:N | CASCADE |
| tracks.id | track_genres.track_id | 1:N | CASCADE |
| genres.id | track_genres.genre_id | 1:N | CASCADE |
| albums.id | album_artists.album_id | 1:N | CASCADE |
| artists.id | album_artists.artist_id | 1:N | RESTRICT |
| albums.id | release_tracklist.album_id | 1:N | CASCADE |
| artists.id | release_tracklist.artist_id | 1:N | RESTRICT |
| artists.id | library_artist_conflicts.resolved_artist_id | 0..1:N | SET NULL |
| artists.id | download_jobs.artist_id | 0..1:N | SET NULL |
| users.id | download_jobs.owner_user_id | 0..1:N | SET NULL |
| artists.id | tracked_artists.artist_id | 0..1:N | RESTRICT |
| artists.id | radar_release_artists.artist_id | 0..1:N | RESTRICT |
| radar_releases.id | radar_release_artists.release_id | 1:N | CASCADE |
| radar_releases.id | radar_release_sources.release_id | 1:N | CASCADE |
| radar_releases.id | radar_download_receipts.release_id | 1:0..1 | CASCADE |
| radar_releases.id | radar_download_receipt_history.release_id | 1:N | CASCADE |
| censorship_runs.id | censorship_items.run_id | 1:N | CASCADE |
| censorship_items.id | censorship_evidence_archive.item_id | 1:0..1 | CASCADE |

Обязательная связь означает одного родителя на дочернюю строку; у родителя может не быть дочерних строк. Nullable FK с RESTRICT также защищает существующую ссылку, но разрешает отсутствие связи.

## Нормализация и бизнес-идентичность

- track_genres реализует M:N с составным PK (track_id, genre_id). album_artists реализует M:N с PK (album_id, artist_id) и уникальной позицией (album_id, position).
- artists.name не UNIQUE начиная с v7: разные люди могут иметь одинаковое имя. Стабильный числовой id и идентификаторы провайдеров помогают разрешать неоднозначности. Аналогично tracked_artists.name не уникален.
- albums.folder_path UNIQUE: два издания одного альбома в разных папках могут существовать отдельно. tracks.file_path UNIQUE. release_tracklist имеет PK (album_id, disc_number, track_number), позиции положительны.
- radar_releases.identity_key UNIQUE (nullable); credits и provider records отделены от релиза. У radar_release_artists уникальность обеспечивают два частичных индекса, а не PK.
- users.email UNIQUE COLLATE NOCASE; роль ограничена user/admin. Удаление пользователя не удаляет задания автоматически.
- JSON в selection_json, tracklist, credits_json и результатах аудита отражает вложенные документы; это осознанное сочетание реляционной модели и сериализации, а не утверждение о полной третьей нормальной форме.

## Прикладные связи

audit_issues.entity_id не FK: тип сущности выбирается приложением. library_index_pending связывает пути, а не ID. radar_download_receipts.job_id и история квитанций не FK: квитанция сохраняется после удаления записи очереди. Наличие физического аудиофайла проверяет сканер, а не SQLite.

Источники: [актуальный DDL](../../internal/db/schema.sql), [кредиты альбомов](../../internal/db/album_artists.go), [идентичность исполнителей](../../internal/db/artist_identity.go).
