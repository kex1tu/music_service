# ER-диаграммы

Диаграммы показывают физические внешние ключи версии 17. Обозначение o| означает необязательную ссылку, || — обязательную (для дочерней записи). Полный перечень колонок и правил удаления — [схема](schema.md) и [связи](relationships.md).

## Медиатека и очередь

```mermaid
erDiagram
  artists ||--o{ albums : primary_artist
  artists ||--o{ tracks : track_artist
  albums ||--o{ tracks : contains
  tracks ||--o{ track_genres : has
  genres ||--o{ track_genres : classifies
  albums ||--o{ album_artists : credited
  artists ||--o{ album_artists : credits
  albums ||--o{ release_tracklist : expects
  artists ||--o{ release_tracklist : credited
  artists o|--o{ library_artist_conflicts : resolves
  artists o|--o{ download_jobs : references
  users o|--o{ download_jobs : owns
  artists {
    INTEGER id PK
    TEXT name
  }
  albums {
    INTEGER id PK
    INTEGER artist_id FK
    TEXT folder_path UK
  }
  tracks {
    INTEGER id PK
    INTEGER album_id FK
    INTEGER artist_id FK
    TEXT file_path UK
  }
  genres {
    INTEGER id PK
    TEXT name UK
  }
  users {
    TEXT id PK
    TEXT email UK
    TEXT role
  }
  download_jobs {
    TEXT id PK
    TEXT owner_user_id FK
    INTEGER artist_id FK
  }
```

## Радар

```mermaid
erDiagram
  artists o|--o{ tracked_artists : follows
  artists o|--o{ radar_release_artists : linked_credit
  radar_releases ||--o{ radar_release_artists : credits
  radar_releases ||--o{ radar_release_sources : sources
  radar_releases ||--o| radar_download_receipts : latest_receipt
  radar_releases ||--o{ radar_download_receipt_history : previous_receipts
```

## Аудит

```mermaid
erDiagram
  censorship_runs ||--o{ censorship_items : contains
  censorship_items ||--o| censorship_evidence_archive : archived_evidence
```

Самостоятельные таблицы без физических FK: app_settings, audit_issues, library_index_pending, censorship_cache, censorship_transcripts, censorship_cloud_usage. audit_issues связывается логически по entity_type/entity_id и file_path; квитанции радара хранят job_id без FK на очередь, чтобы переживать удаление заданий. Отсутствие линии на ERD не означает отсутствие прикладной связи.
