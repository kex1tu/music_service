# Миграции SQLite

Версия определяется PRAGMA user_version. [migrations.go](../../internal/db/migrations.go) содержит неизменяемую последовательность функций: индекс массива — исходная версия, результат — следующая версия. Максимум в рассматриваемом коде — 17.

| Версия | Изменение | Источник |
| --- | --- | --- |
| 1 | Определение legacy layout, создание базового DDL, перенос данных | [migration_001.go](../../internal/db/migration_001.go) |
| 2 | Индекс tracks.album_id | [migration_002](../../internal/db/migration_002_tracks_album_index.go) |
| 3 | Индексы и очередь согласования путей | [library_index.sql](../../internal/db/library_index.sql) |
| 4 | Альбом по папке, identity_key радара, ключи Unicode-поиска, backfill_selection | [release_migration.go](../../internal/db/release_migration.go), [search keys](../../internal/db/library_search_keys.go) |
| 5 | Связи с artists, кредиты радара, триггеры | [migration_005](../../internal/db/migration_005_artist_identity.go) |
| 6 | Упорядоченные album_artists | [album_artists.go](../../internal/db/album_artists.go) |
| 7 | Неуникальные имена артистов, источник трека, release_tracklist, конфликты; удаление старых pins/missing | [migration_007](../../internal/db/migration_007_track_sources.go) |
| 8 | Перенос selection_json в очередь, удаление отдельных source selections и SC cache | [migration_008](../../internal/db/migration_008_download_queue.go) |
| 9 | Историческое объединение OAuth-настроек и подписок радара | [migration_009](../../internal/db/migration_009_oauth_and_radar_settings.go) |
| 10 | Источники и треклисты каталога радара | [migration_010](../../internal/db/migration_010_radar_release_sources.go) |
| 11 | Удаление radio_history и artist_relations | [migration_011](../../internal/db/migration_011_remove_radio.go) |
| 12 | История цензуры, хеши, архив доказательств | [migration_012](../../internal/db/migration_012_censorship_history.go) |
| 13 | Индексы, проверка lyrics_status, catalog_revision, кредиты источника | [migration_013](../../internal/db/migration_013_audit_consistency.go) |
| 14 | Хеш референса для ручного решения | [migration_014](../../internal/db/migration_014_censorship_reference_decision.go) |
| 15 | Квитанции загрузок радара | [migration_015](../../internal/db/migration_015_radar_download_receipts.go) |
| 16 | История квитанций и защита от replay | [migration_016](../../internal/db/migration_016_radar_receipt_replays.go) |
| 17 | users и владелец задания | [migration_017](../../internal/db/migration_017_accounts.go) |

## Атомарность

На выделенном соединении отключаются FK actions, открывается BEGIN IMMEDIATE (резервирование писателя), определяется версия, последовательно применяются миграции. После каждой проверяется foreign_key_check и обновляется user_version. COMMIT выполняется после всей цепочки; при ошибке ROLLBACK, FK включаются обратно. Версия выше известной отклоняется. Перед переходом через v7 для существующей БД с artists создаётся согласованный снимок VACUUM INTO отдельным читателем. Новая пустая БД этого снимка не требует.

## Проверка на чистой базе

Тесты [migrations_test.go](../../internal/db/migrations_test.go) проверяют исторические схемы, неизвестные layout, откат, backup и версию 17. Для локального снимка используйте checkout проверяемого коммита, Go из go.mod и временную директорию внутри корня репозитория (правила internal imports). Пример не запускает HTTP-сервис и не обращается к production. Сначала выполните:

```bash
go test -v ./internal/db
go test -v ./internal/doccheck ./internal/api -run 'TestOpenAPI|TestCheckOpenAPI'
git diff --check
```

Затем из корня репозитория создайте временный каталог и файл программы. Она вызывает реальный db.Open и выводит фактический DDL таблиц, индексов и триггеров плюс число нарушений FK. Сравните с [схемой](schema.md), [ERD](erd.md) и [связями](relationships.md).

```bash
work=$(mktemp -d "$PWD/db-doccheck.XXXXXX")
trap 'rm -r -- "$work"' EXIT
cat > "$work/main.go" <<'GO'
package main

import (
    "fmt"
    "log"
    "os"
    "path/filepath"

    "music-manager/internal/db"
)

func main() {
    d, err := db.Open(filepath.Join(os.Args[1], "fresh.sqlite"))
    if err != nil { log.Fatal(err) }
    defer d.Close()
    c := d.Conn()
    var version, violations, tables int
    for _, q := range []struct{ sql string; dst *int }{
        {"PRAGMA user_version", &version},
        {"SELECT count(*) FROM pragma_foreign_key_check", &violations},
        {"SELECT count(*) FROM sqlite_schema WHERE type='table' AND name NOT LIKE 'sqlite_%'", &tables},
    } {
        if err := c.QueryRow(q.sql).Scan(q.dst); err != nil { log.Fatal(err) }
    }
    fmt.Printf("version=%d foreign_key_violations=%d tables=%d\n", version, violations, tables)
    if version != 17 || violations != 0 || tables != 25 { log.Fatal("unexpected schema") }
    rows, err := c.Query("SELECT type, name, coalesce(sql,'') FROM sqlite_schema WHERE name NOT LIKE 'sqlite_%' ORDER BY type, name")
    if err != nil { log.Fatal(err) }
    defer rows.Close()
    for rows.Next() {
        var kind, name, ddl string
        if err := rows.Scan(&kind, &name, &ddl); err != nil { log.Fatal(err) }
        fmt.Printf("%s %s\n%s\n", kind, name, ddl)
    }
    if err := rows.Err(); err != nil { log.Fatal(err) }
}
GO
go run "$work/main.go" "$work" > "$work/schema.txt"
cat "$work/schema.txt"
```

Ожидается version=17, foreign_key_violations=0, tables=25. Этот результат подтверждён локальным запуском владельцем проекта на ветке PR #90 (коммит b2cc8daa5d55): version=17, foreign_key_violations=0, tables=25. По полученному DDL подтверждены 20 FK, 48 явно созданных индексов и 13 триггеров. Локальные go test ./internal/db (4,645 с), проверка Markdown (впоследствии удалена) и TestOpenAPIRoutes завершились PASS; git diff --check не вывел ошибок. Проверка не затрагивала production. Это снимок чистой БД, а не утверждение о составе дополнительных исторических индексов на существующих экземплярах. Для проверки конкретных колонок и связей дополнительно используйте pragma_table_info, pragma_foreign_key_list, pragma_index_list и pragma_index_xinfo на соединении приложения.
