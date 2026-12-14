# Конфигурация

Обязательны `SECRET_KEY` длиной от 32 символов и путь к локальной SQLite базе. `ADMIN_PASSWORD_HASH` используется только для первоначального bootstrap администратора; HTTP-сервер не использует его для входа. Для текущего формата авторизации значение должно содержать префикс `mm-sha256-bcrypt-v1:` и быть получено через `go run ./cmd/passwordhash`. Старый bcrypt-хеш без префикса отклоняется. Настройки окружения привязаны к экземпляру сервиса. Посмотрите [пример](../../.env.example), [код конфигурации](../../internal/config/config.go) и [процедуру bootstrap](../../cmd/server/bootstrap.go).

До первого запуска сервиса создайте первого администратора:

```sh
music-manager bootstrap-admin --email admin@example.com
```

Команда должна использовать тот же `DATABASE_PATH`, `MUSIC_DIR`, `TMP_DIR` и `SECRET_KEY`, что и сервис. Передайте `ADMIN_PASSWORD_HASH` только в окружение bootstrap-команды. Хеш создаётся командой `go run ./cmd/passwordhash`, которая читает пароль из stdin и печатает значение с префиксом `mm-sha256-bcrypt-v1:`. Bootstrap отказывает, если в базе уже есть хотя бы один пользователь. После успешного bootstrap `ADMIN_PASSWORD_HASH` больше не нужен для runtime и может быть удалён из окружения.

| Параметр | Значение по умолчанию или назначение |
| --- | --- |
| HOST, PORT | 127.0.0.1 и 8010 |
| MUSIC_DIR, TMP_DIR | music_library и tmp_downloads |
| DATABASE_PATH | data/library.db, локальная ФС |
| ADMIN_PASSWORD_HASH | хеш `mm-sha256-bcrypt-v1:` первого администратора; только bootstrap |
| SESSION_TTL, SESSION_COOKIE_NAME | 604800 секунд и music_manager_session |
| SESSION_COOKIE_SECURE | false; включить для установки с HTTPS |
| MAX_CONCURRENT_DOWNLOADS | 2 |
| YTDLP_COOKIES_PATH | cookies.txt; необязательный файл |
| YTDLP_TMP_DIR | необязательная директория распаковки автономного yt-dlp |
| DEEZER_PROXY, YANDEX_MUSIC_PROXY | необязательные прокси |
| UNCENSORED_CANDIDATES_LIMIT, UNCENSORED_PREFER_YEAR | 10 и 2023; ранжирование SoundCloud |
| UNCENSORED_DISTRIBUTORS | список дистрибьюторов для ранжирования |
| RADAR_SCAN_INTERVAL_HOURS | 24 часа |
| CENSOR_CLOUD_ENABLED, CENSOR_CLOUD_DAILY_SECONDS | false и 0; отдельная настройка облачного этапа |

`ADMIN_LOGIN` устарел и не используется. Регистрация пользователей открыта; публичный API назначает только роль `user`. Подтверждение email, SMTP и восстановление пароля пока не реализованы.

Шаблоны [.env.example](../../.env.example) и [.env.docker.example](../../.env.docker.example) содержат используемые настройки обычного и контейнерного запуска. Параметры старого frontend, отдельного сканера, torrent transport, Spotify credentials и прежней настройки конкурентности не являются рабочими параметрами текущего runtime. Поля `DEBUG` и `UNCENSORED_CACHE_TTL_HOURS` ещё читаются в Config, но активных потребителей не найдено; поэтому их нет в шаблонах. Учётные данные провайдеров, прокси и ограничения задаются через окружение. Проверяйте эффективную конфигурацию каждого сервера отдельно.
Поиск метаданных MusicBrainz использует публичный анонимный API `/ws/2` и не требует `MUSICBRAINZ_USER_TOKEN`, `MUSICBRAINZ_CLIENT_ID`, `MUSICBRAINZ_CLIENT_SECRET` или `MUSICBRAINZ_REDIRECT_URI`. Клиент отправляет описательный `User-Agent` и ограничивает запросы к MusicBrainz API интервалом не менее одной секунды; кэшированные ответы не создают повторных сетевых запросов. Изображения Cover Art Archive загружаются с отдельного хоста.
