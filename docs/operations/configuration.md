# Конфигурация

Обязательны `SECRET_KEY` длиной от 32 символов и `ADMIN_PASSWORD_HASH` в формате bcrypt. Настройки окружения привязаны к экземпляру сервиса. Посмотрите [пример](../../.env.example) и [код конфигурации](../../internal/config/config.go).

| Параметр | Значение по умолчанию или назначение |
| --- | --- |
| HOST, PORT | 127.0.0.1 и 8010 |
| MUSIC_DIR, TMP_DIR | music_library и tmp_downloads |
| DATABASE_PATH | data/library.db, локальная ФС |
| ADMIN_LOGIN | admin |
| SESSION_TTL, SESSION_COOKIE_NAME | 604800 секунд и music_manager_session |
| SESSION_COOKIE_SECURE | false; включить для установки с HTTPS |
| FRONTEND_PRIMARY | `react` по умолчанию; `legacy` переключает основной `/` на Legacy без пересборки |
| MAX_CONCURRENT_DOWNLOADS | 2 |
| RADAR_SCAN_INTERVAL_HOURS | 24 часа |
| CENSOR_CLOUD_ENABLED, CENSOR_CLOUD_DAILY_SECONDS | false и 0; отдельная настройка облачного этапа |

Учётные данные провайдеров, прокси и ограничения задаются через окружение. Для параметров интеграций используйте комментарии в шаблоне. Проверяйте эффективную конфигурацию каждого сервера отдельно.
