# Единый индекс редактора тегов

- **Статус:** `active` (изменения вынесены в отдельное рабочее дерево `../mm-tag-index` на ветке `feat/tag-index` от `develop`; не прошли финальную приёмку и не интегрированы в `develop`).
- **Цель и затронутые ID:** `LIB-01`, `LIB-08`, `LIB-10`.
- **Существенные границы:** перевод сохранения тегов медиатеки в `tageditor` на единый индексатор `ChangeTrack` и удаление запасного SQL-пути/старых обработчиков сохранения; изменения затрагивают `tageditor`, `organizer`, `api/handlers` и тесты SQLite.

## Фактическая реализация (в рабочем дереве)

- `internal/features/tageditor/save_tags.go`: одиночное сохранение в `MUSIC_DIR` обязательно вызывает `s.trackIndex.ChangeTrack` (при `s.trackIndex == nil` возвращает ошибку до изменения файлов); staging (`isTmp`) записывается без обновления SQLite; `BatchSaveTags` проверяет `s.organizer.HasTrackChanger()` (`internal/services/organizer/organizer.go`).
- Удалены запасная SQL-запись тегов из `internal/features/tageditor/repository.go`, устаревшие обработчики `internal/api/handlers/tag_save_handlers.go` и старые тесты (`tag_handlers_test.go`, `challenger_stress_test.go`).
- Добавлены тесты `internal/features/tageditor/index_consistency_test.go` и `internal/db/tag_editor_persistence_test.go`, обновлены `internal/features/tageditor/feature_test.go` и `internal/features/tageditor/interfaces.go`.

## Оставшаяся приёмка и интеграция

1. Выделить только файлы этой задачи в отдельную ветку/worktree от актуальной `develop` (без смешивания с другими незакоммиченными задачами).
2. Проверить равенство индекса до и после одиночного сохранения, пакетного переноса с коллизией, частичного пакета, `ScanAll`, отказов SQL и восстановления pending, а также неизменность SQLite при правке staging.
3. По матрице `testing.md` прогнать `go test -v ./...`, целевые `-race` (`tageditor`, `organizer`, `scanner`, `api`, `db` — отдельно зафиксировать поведение `TestSQLite_HighConcurrencyWAL`, если не меняется), `TestOpenAPIRoutes` и сборку `bin/music-manager`.
4. Проверить актуальность [архитектуры библиотеки и индекса](../../architecture/library-and-index.md) и оформить PR в `develop`.

[Исторический контекст (`f99429a`)](https://github.com/kex1tu/music_service/blob/f99429aee15d69a6ad43ba4098b2922dc7ffdab5/PROGRESS.md)
