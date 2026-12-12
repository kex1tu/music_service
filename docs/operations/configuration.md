# Конфигурация

Обязательны `SECRET_KEY` длиной от 32 символов и путь к локальной SQLite базе. `ADMIN_PASSWORD_HASH` используется только для первоначального bootstrap администратора; HTTP-сервер не использует его для входа. Для текущего формата авторизации значение должно содержать префикс `mm-sha256-bcrypt-v1:` и быть получено через `go run ./cmd/passwordhash`. Старый bcrypt-хеш без префикса отклоняется. Настройки окружения привязаны к экземпляру сервиса. Посмотрите [пример](../../.env.example), [код конфигурации](../../internal/config/config.go) и [процедуру bootstrap](../../cmd/server/bootstrap.go).

До первого запуска сервиса создайте первого администратора:

```sh
music-manager bootstrap-admin --email admin@example.com
```

Команда должна запускаться с тем же `DATABASE_PATH` и `ADMIN_PASSWORD_HASH`, которые будут использоваться сервисом. Хеш создаётся командой `go run ./cmd/passwordhash`, которая читает пароль из stdin и печатает значение с префиксом `mm-sha256-bcrypt-v1:`. Bootstrap отказывает, если в базе уже есть хотя бы один пользователь. После успешного bootstrap `ADMIN_PASSWORD_HASH` больше не нужен для runtime и может быть удалён из окружения.

| Параметр | Значение по умолчанию или назначение |
| --- | --- |
| HOST, PORT | 127.0.0.1 и 8010 |
| MUSIC_DIR, TMP_DIR | music_library и tmp_downloads |
| DATABASE_PATH | data/library.db, локальная ФС |
| ADMIN_PASSWORD_HASH | хеш `mm-sha256-bcrypt-v1:` первого администратора; только bootstrap |
| SESSION_TTL, SESSION_COOKIE_NAME | 604800 секунд и music_manager_session |
| SESSION_COOKIE_SECURE | false; включить для установки с HTTPS |
| MAX_CONCURRENT_DOWNLOADS | 2 |
| RADAR_SCAN_INTERVAL_HOURS | 24 часа |
| CENSOR_CLOUD_ENABLED, CENSOR_CLOUD_DAILY_SECONDS | false и 0; отдельная настройка облачного этапа |

`ADMIN_LOGIN` устарел и не используется. Регистрация пользователей открыта; публичный API назначает только роль `user`. Подтверждение email, SMTP и восстановление пароля пока не реализованы.

Учётные данные провайдеров, прокси и ограничения задаются через окружение. Проверяйте эффективную конфигурацию каждого сервера отдельно.
Поиск метаданных MusicBrainz использует публичный анонимный API `/ws/2` и не требует `MUSICBRAINZ_USER_TOKEN`, `MUSICBRAINZ_CLIENT_ID`, `MUSICBRAINZ_CLIENT_SECRET` или `MUSICBRAINZ_REDIRECT_URI`. Клиент отправляет описательный `User-Agent` и ограничивает запросы к MusicBrainz API интервалом не менее одной секунды; кэшированные ответы не создают повторных сетевых запросов. Изображения Cover Art Archive загружаются с отдельного хоста.

