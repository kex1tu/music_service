# Архитектура аккаунтов и авторизации

SQLite migration 017 создаёт `users` с UUID, уникальным нормализованным email, bcrypt-хешем пароля, ролью и временными метками. В `download_jobs` добавляется nullable `owner_user_id` с внешним ключом и индексом. Старые задания с NULL owner доступны только администратору до одноразового bootstrap, который назначает их первому admin.

Публичная регистрация создаёт исключительно роль `user`. Bootstrap использует существующий серверный bcrypt hash и не принимает пароль или роль из публичного HTTP API. Если таблица пользователей уже содержит запись, bootstrap отказывает.

Сессионный токен содержит UUID пользователя и подписывается HMAC-SHA256. Middleware проверяет подпись и срок действия, затем загружает актуальные email и роль из SQLite на каждом защищённом запросе. Роль не считается доверенной частью токена. Cookie остаётся HttpOnly и SameSite=Strict, Secure включается при HTTPS.

Downloader задаёт owner ID из principal в request context. Списки, сводки и операции с конкретным job ограничиваются владельцем; admin имеет обзор всех заданий. FileManager и TagEditor проверяют владельца при каждом доступе к staging-пути, включая чтение и распознавание аудио.

Обычный пользователь может импортировать только собственные готовые задания из точного каталога `tmp_downloads/{jobID}/converted`. Импорт использует no-merge collision policy: идентичные аудиофайлы также получают отдельное имя, теги опубликованного файла не переписываются, существующие обложки и sidecars сохраняются. Импорт в существующий альбом и backfill остаются административными операциями.

См. [auth middleware](../../internal/core/auth/auth.go), [accounts repository](../../internal/features/accounts/repository.go), [migration 017](../../internal/db/migration_017_accounts.go), [bootstrap](../../cmd/server/bootstrap.go).
