# KEX-40 — открытая регистрация и многопользовательская модель доступа

Статус: реализация в feature-ветке, PR #69. Технический план утверждён владельцем проекта 11 декабря 2026 года.

## Цель

Добавить аккаунты и две роли, сохранив общую музыкальную библиотеку и не предоставляя обычным пользователям возможности менять опубликованные файлы или глобальное состояние сервиса.

## Принятые решения

- SQLite остаётся единственной БД.
- Публичная регистрация создаёт только роль `user`.
- Первый администратор создаётся одноразовым bootstrap до запуска HTTP-сервера.
- Сессия идентифицирует пользователя по UUID; актуальная роль загружается из БД на каждом запросе.
- Все пользователи читают и слушают общую медиатеку.
- Все пользователи могут загружать музыку; задания и staging принадлежат конкретному пользователю.
- Только администратор может редактировать опубликованные теги, перемещать/удалять файлы и выполнять глобальные операции.
- Email verification, SMTP, password reset и плейлисты в объём не входят.

## Последовательность

1. Migration 017, users repository и безопасный bootstrap.
2. DB-backed login/register/me и HMAC-сессии.
3. Downloader ownership и фильтрация очереди.
4. Защита всех staging path aliases.
5. Admin RBAC на всех изменяющих маршрутах.
6. No-merge user import, защита тегов/обложек/sidecars и SSRF guard для CoverURL.
7. React account UI и role-aware controls.
8. OpenAPI, generated TypeScript API types и документация.
9. Полная приёмка и независимое read-only security review.

## Критерии приёмки

- Нельзя создать admin через регистрацию, подменить owner ID или прочитать чужой job/staging path.
- User видит только собственные задания, а admin — все.
- User не может изменить опубликованные теги, удалить/переместить файл или запустить глобальную операцию.
- User import принимает только собственный READY/PARTIAL_READY job и только его converted tracks.
- При совпадении имени или содержимого импорт не перезаписывает существующие аудио, теги, обложки и sidecars.
- Все HTTP aliases защищены одинаково; OpenAPI отражает реальные методы и ответы.
- Go tests, race, frontend build/typecheck, React/Vite Playwright с mocked API и `verify.sh full` проходят без пропуска обязательных suites. Playwright не поднимает production Go server; backend ownership/RBAC/SQLite проверяются Go integration tests.

## Ограничения интеграции

Работа ведётся в `feat/KEX-40-multiplayer-access` (текущее имя ветки: `kex-40-otkritaya-rehistraciya-i-mnogopolzovatelskaya-model`). Изменения не вливаются в `develop` и не разворачиваются в production без отдельного разрешения владельца. Независимое ревью должно быть read-only и отдельно проверить все route aliases, ownership checks и import collision behavior.
