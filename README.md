<div align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="frontend/src/assets/branding/logo-horizontal-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset=".github/branding/logo-horizontal-light.svg">
    <img src=".github/branding/logo-horizontal-light.svg" width="400" alt="Music Service — Signal M">
  </picture>
  <h1>Music Service</h1>
  <p><strong>Your music. Your library. Your server.</strong></p>
  <p>Self-hosted платформа для загрузки, организации, аудита и управления музыкальной коллекцией.</p>
  <p>
    <a href="https://github.com/kex1tu/music_service/actions/workflows/ci.yml?query=branch%3Amain"><img src="https://github.com/kex1tu/music_service/actions/workflows/ci.yml/badge.svg?branch=main" alt="CI main"></a>
    <a href="go.mod"><img src="https://img.shields.io/badge/Go-1.26-00ADD8?style=flat-square&amp;logo=go&amp;logoColor=white" alt="Go 1.26"></a>
    <a href="frontend/package.json"><img src="https://img.shields.io/badge/React-19-087EA4?style=flat-square&amp;logo=react&amp;logoColor=white" alt="React 19"></a>
    <a href="frontend/package.json"><img src="https://img.shields.io/badge/TypeScript-5.9-3178C6?style=flat-square&amp;logo=typescript&amp;logoColor=white" alt="TypeScript 5.9"></a>
  </p>
  <p>
    <a href="docs/database/README.md"><img src="https://img.shields.io/badge/SQLite-WAL-376B91?style=flat-square&amp;logo=sqlite&amp;logoColor=white" alt="SQLite WAL"></a>
    <a href="compose.yaml"><img src="https://img.shields.io/badge/Docker-Compose-2496ED?style=flat-square&amp;logo=docker&amp;logoColor=white" alt="Docker Compose"></a>
    <a href="docs/api/openapi/openapi.yaml"><img src="https://img.shields.io/badge/OpenAPI-3.0.3-54852B?style=flat-square&amp;logo=openapiinitiative&amp;logoColor=white" alt="OpenAPI 3.0.3"></a>
    <img src="https://img.shields.io/badge/Platform-Linux-555555?style=flat-square&amp;logo=linux&amp;logoColor=white" alt="Linux">
    <img src="https://img.shields.io/badge/Deployment-Self--hosted-555555?style=flat-square" alt="Self-hosted">
  </p>
  <p>
    <a href="#возможности">Возможности</a> ·
    <a href="#скриншоты">Скриншоты</a> ·
    <a href="#основные-пользовательские-сценарии">Сценарии</a> ·
    <a href="#быстрый-запуск">Быстрый запуск</a> ·
    <a href="#архитектура">Архитектура</a> ·
    <a href="#документация">Документация</a>
  </p>
  <table>
    <tr>
      <td align="center"><h3>6</h3>Функциональных областей</td>
      <td align="center"><h3>25</h3>Таблиц БД</td>
      <td align="center"><h3>17</h3>Версия схемы</td>
    </tr>
    <tr>
      <td align="center"><h3>2</h3>Способа установки</td>
      <td align="center"><h3>1</h3>Go-бинарник</td>
      <td align="center"><h3>2</h3>Роли пользователей</td>
    </tr>
  </table>
</div>

## О проекте

**Music Service** — персональный музыкальный сервер с общей файловой медиатекой и многопользовательским веб-интерфейсом. Он объединяет получение музыки, обработку аудио, управление метаданными, проверку коллекции и мониторинг релизов. Музыка остаётся на вашем сервере, а не в облачном хранилище приложения.

В отличие от отдельного загрузчика или редактора тегов, сервис охватывает весь процесс: от ссылки на релиз и подбора аудио до проверенного импорта в структурированную коллекцию.

**Основные инженерные решения:** модульный монолит Go, встроенный React SPA, реляционная SQLite с единой актуальной схемой v17, персистентная очередь, изолированный staging и серверные проверки прав. Отдельный сервер frontend и внешний сервер БД для штатной установки не нужны.

## Возможности

<table>
  <tr>
    <td width="33%" valign="top"><strong>Downloader</strong><br>Треки, альбомы и плейлисты; пакет ссылок, очередь, подбор источников и конвертация.</td>
    <td width="33%" valign="top"><strong>Music Library</strong><br>Файловая навигация, поиск, индексация и организация коллекции.</td>
    <td width="33%" valign="top"><strong>Tag Editor</strong><br>ID3v2.4, обложки, тексты песен и массовое редактирование.</td>
  </tr>
  <tr>
    <td valign="top"><strong>Library Audit</strong><br>Дубликаты, неполные альбомы, проблемы тегов, путей и обложек.</td>
    <td valign="top"><strong>Release Radar</strong><br>Отслеживание дискографий, поиск новых и отсутствующих релизов.</td>
    <td valign="top"><strong>Multi-user Access</strong><br>Аккаунты, роли, персональные загрузки и общая медиатека.</td>
  </tr>
</table>

<details>
<summary><strong>Подробнее о функциональности</strong></summary>

- **Загрузчик:** предварительная проверка треклиста и наличия треков в медиатеке, выявление кандидатов на улучшение качества по битрейту, ручной выбор аудиоисточника, прогресс очереди и отдельных задач. Сводный прогресс взвешивается по числу треков, а не усредняется по задачам; доступны общая и пользовательская сводки. Пока размер треклиста неизвестен, задача временно получает вес 1. Также доступны повтор заданий, анализ исходного аудио, конвертация в MP3 320 kbps CBR / 44,1 кГц (стерео) и безопасная повторная загрузка с отдельным подтверждением замены существующих файлов.
- **Медиатека:** поиск папок и просмотр треков, автоматическое обновление индекса, сопоставление с внешними каталогами, перемещение и удаление с проверкой полномочий.
- **Редактор:** staging и массовое редактирование, поиск обложек, LRC/TXT, распознавание при наличии внешнего инструмента, пакетное переименование.
- **Аудит:** проверка комплектности альбомов, тегов, путей, обложек и текстов, безопасное исправление дубликатов, дозагрузка треков, анализ цензурированных версий.
- **Радар:** периодическое сканирование каталогов, список отсутствующих релизов, просмотр треклистов, постановка релиза в очередь администратором.
- **Аккаунты:** вход и регистрация, разграничение ролей, изоляция чужих заданий, импорт с защитой существующих файлов.

</details>

## Скриншоты

Реальный интерфейс Music Service на момент съёмки (до обновления фирменного стиля Signal M). Нажмите на изображение, чтобы открыть оригинал.

| Downloader | SoundCloud |
| :---: | :---: |
| [![Очередь загрузок](.github/screenshots/downloads.webp)](.github/screenshots/downloads.webp) | [![Поиск SoundCloud](.github/screenshots/soundcloud.webp)](.github/screenshots/soundcloud.webp) |
| Управление заданиями и аудиоисточниками | Поиск и выбор музыки |

| Music Library | Tag Editor |
| :---: | :---: |
| [![Файловая медиатека](.github/screenshots/library.webp)](.github/screenshots/library.webp) | [![Редактор тегов](.github/screenshots/tag-editor.webp)](.github/screenshots/tag-editor.webp) |
| Навигация по коллекции | Проверка и редактирование метаданных |

| Library Audit | Release Radar |
| :---: | :---: |
| [![Аудит медиатеки](.github/screenshots/audit.webp)](.github/screenshots/audit.webp) | [![Радар релизов](.github/screenshots/radar.webp)](.github/screenshots/radar.webp) |
| Сводка качества и категории проблем | Новые релизы и состояние сканирования |

## Основные пользовательские сценарии

| Сценарий и цель | Роль | Действия и результат | Ограничения |
| --- | --- | --- | --- |
| 1. Получить доступ | Гость | Введите email и пароль для регистрации или входа. Форму проверяет React, данные повторно проверяет Go. При успехе браузер получает cookie сессии и доступ к защищённым функциям. | Регистрация создаёт только `user`. Пароль при регистрации — 8–72 символа Unicode, email после нормализации — до 254 байт UTF-8. |
| 2. Загрузить музыку | user, admin | Вставьте ссылку. После проверки адреса preflight уточняет релиз и треклист. При необходимости выберите треки. Задание попадает в очередь. Если нет аудио, выберите источник в задании. Сервис скачает и конвертирует треки, запишет теги и поместит файлы в staging. | Для пакета проверяется весь список, затем ссылки отправляются в очередь без отдельного диалога preflight для каждой. Недоступный источник может остановить загрузку. |
| 3. Опубликовать релиз | user, admin | Откройте готовое задание в редакторе staging, проверьте теги и обложку, подтвердите импорт. Organizer разместит файлы в медиатеке, Scanner обновит индекс SQLite. | Для user доступны только свои задания, без слияния и перезаписи опубликованных файлов. |
| 4. Найти и послушать запись | user, admin | Найдите папку по имени исполнителя или альбома, откройте её, выберите трек, запустите воспроизведение и проверьте метаданные. | В корне поиск идёт по папкам. Менять опубликованные теги может только admin. |
| 5. Устранить дубликат | admin | Откройте аудит, выберите группу дубликатов, проверьте записи и подтвердите, какую оставить. После исправления проверьте файлы и обновлённый индекс. | При изменении состава группы обновите результаты и проверьте выбор заново. |
| 6. Разобрать новые релизы | admin | Откройте релиз в радаре, изучите треклист и отправьте релиз в очередь либо скройте его. Сервис сохраняет задание и квитанцию загрузки либо статус `ignored`. | Скрытие доступно для новых релизов. Постановка в очередь ещё не означает импорт. |

## Жизненный цикл музыки

```mermaid
flowchart TD
    A["Music source · ссылка"] --> B["Resolver · метаданные и треклист"]
    B --> C["Download queue · задача"]
    C --> D{"Есть аудиоисточник?"}
    D -->|Нет| E["Ручной выбор источника"]
    E --> C
    D -->|Да| F["yt-dlp · получение аудио"]
    F --> G["FFprobe / FFmpeg · анализ и MP3"]
    G --> H["Staging · теги и обложки"]
    H --> I["Подтверждённый импорт · Organizer"]
    I --> J["Music library · файлы"]
    I --> K["Scanner · индекс SQLite"]
    J --> L["Audit · контроль качества"]
    K --> L
    K --> M["Radar · поиск отсутствующих релизов"]
    M -.->|Загрузка администратором| C
```

Каталожные ссылки не обязательно содержат пригодный аудиопоток. В этом случае пользователь выбирает источник перед загрузкой. Готовые файлы остаются в staging до подтверждённого импорта; индекс обновляется после файловых операций. [Подробности загрузчика](docs/architecture/downloads.md) · [Медиатека и индекс](docs/architecture/library-and-index.md).

## Поддерживаемые источники

Аудиоисточник и каталог метаданных — разные понятия. Сервис может использовать данные одного поставщика и получать аудио из другого.

| Прямой источник аудио | Что поддерживается |
| --- | --- |
| YouTube / YouTube Music | Видео, треки и плейлисты через yt-dlp |
| SoundCloud | Публичные треки, сеты и плейлисты через yt-dlp |
| Bandcamp | Публичные треки и альбомы через yt-dlp |

| Каталог / интеграция | Реализованное назначение |
| --- | --- |
| Deezer | Треклисты, дискографии, обложки и метаданные |
| Яндекс Музыка | Метаданные треков, альбомов и плейлистов; аудио подбирается отдельно |
| iTunes / Apple Music | Получение дискографии по ссылке на артиста; не источник аудио |
| MusicBrainz | Каталог исполнителей и релизов |
| Shazam | Распознавание аудио при наличии необязательного инструмента |

Доступность зависит от прав, региона, состояния внешнего API, cookies и доступности конкретного аудио.

## Быстрый запуск

### Требования

Linux, Go 1.26, Node.js 24, pnpm 11.25, yt-dlp, FFmpeg и FFprobe с libmp3lame; для YouTube — поддерживаемый JS runtime и EJS. Node.js и pnpm нужны только для сборки и разработки.

```bash
git clone -b main https://github.com/kex1tu/music_service.git
cd music_service
cp .env.example .env
mkdir -p music_library tmp_downloads data
openssl rand -hex 32
```

Запишите сгенерированный ключ в `SECRET_KEY` файла `.env` и проверьте `MUSIC_DIR=music_library`, `TMP_DIR=tmp_downloads`, `DATABASE_PATH=data/library.db`. Каталоги должны быть доступны на запись пользователю приложения.

### Сборка production

```bash
bash scripts/build-production.sh
```

Скрипт устанавливает frontend-зависимости по lockfile, выполняет проверки, собирает React и статический Go-бинарник с тегом `production`, затем проверяет запуск. Артефакт: `bin/music-manager`.

### Первый администратор

Только для новой базы с пустой таблицей пользователей. Используйте Bash, собственный email и пароль из 8–72 символов.

```bash
read -r -s -p "Admin password: " ADMIN_PASSWORD
printf '\n'
if ADMIN_PASSWORD_HASH="$(printf '%s' "$ADMIN_PASSWORD" | go run ./cmd/passwordhash)"; then
  ADMIN_PASSWORD_HASH="$ADMIN_PASSWORD_HASH" \
    ./bin/music-manager bootstrap-admin --email admin@example.com
fi
unset ADMIN_PASSWORD ADMIN_PASSWORD_HASH
```

Хеш не нужен в постоянном окружении. При обновлении работающего сервиса повторный bootstrap не требуется. После успешного создания администратора запустите приложение.

```bash
./bin/music-manager
```

Откройте **http://127.0.0.1:8010**. Для внешнего доступа настройте HTTPS reverse proxy и `SESSION_COOKIE_SECURE=true`.

## Архитектура

```mermaid
flowchart TD
    U["Browser · React / TypeScript"] <-->|"HTTP API"| R["Go · Chi / проверка сессии на защищённых маршрутах"]
    R --> D["Downloader · HTTP handlers / очередь / workers"]
    R --> L["FileManager / TagEditor"]
    R --> A["Audit"]
    R --> F["Radar"]
    R --> H["Accounts"]
    R --> Y["Lyrics"]
    D --> S["Services · resolver / yt-dlp / FFmpeg / staging"]
    L --> O["Services · organizer / scanner / ID3"]
    A --> O
    F --> C["Catalog aggregation"]
    Y --> LY["Services · lyrics"]
    LY --> FS
    LY --> X
    D --> DB[("SQLite · DAL / repositories")]
    L --> DB
    A --> DB
    F --> DB
    H --> DB
    O --> DB
    O --> FS["Music library / staging"]
    S --> FS
    S --> X["Внешние источники и каталоги"]
    C --> X
```

| Слой | Ответственность |
| --- | --- |
| React SPA | Маршруты, UI, состояние запросов, формы, диалоги |
| HTTP API | Chi, валидация, сессии, RBAC, маршрутизация |
| Feature modules | Прикладные сценарии и HTTP-обработчики |
| Services | Общие алгоритмы загрузки, тегов, индексации, поиска |
| DAL / Repository | SQL, транзакции и сохранение состояния |
| Core | Авторизация, файловая песочница, SafeFS, mediaexec |

**Почему модульный монолит?** Один процесс упрощает установку, обновление и локальную координацию файловых операций, при этом ответственность разделена по модулям. React обслуживается из того же origin, что и API; типы HTTP-контрактов генерируются из OpenAPI.

HTTP-обработчики авторизации, регистрации и сессий находятся в `internal/features/accounts/`, а API текстов песен — в `internal/features/lyrics/`. `internal/api/router.go` отвечает за сборку маршрутов и middleware; остальные функциональные модули также регистрируют собственные HTTP-обработчики. Очередь и workers находятся в `internal/features/downloader/`, общие сервисы — в `internal/services/`.

[Архитектура приложения](docs/architecture/README.md) · [Backend](docs/architecture/backend.md) · [Frontend](docs/architecture/frontend.md) · [HTTP API](docs/architecture/http-api.md).

## База данных

SQLite хранит не сами аудиофайлы, а индекс медиатеки и самостоятельное состояние приложения: аккаунты, очередь, радар, настройки и результаты аудита.

| Характеристика | Реализация |
| --- | --- |
| СУБД | SQLite, локальный файл |
| Драйвер | Pure Go modernc.org/sqlite, database/sql |
| Схема | 25 прикладных таблиц, версия 17 |
| Целостность | PK, FK, UNIQUE, CHECK и транзакции |
| Журналирование | WAL, busy_timeout, foreign_keys=ON |
| Инициализация | Единый DDL v17 для пустой БД. Иные версии отклоняются, миграций нет |
| Индексация | Явные индексы, нормализованные поисковые поля |
| Доступ | Явный SQL через DAL и репозитории модулей, без ORM |

### Упрощённая ER-диаграмма

```mermaid
erDiagram
    artists ||--o{ albums : primary_artist
    artists ||--o{ tracks : track_artist
    albums ||--o{ tracks : contains
    albums ||--o{ album_artists : credits
    artists ||--o{ album_artists : credited
    tracks ||--o{ track_genres : has
    genres ||--o{ track_genres : classifies
    users o|--o{ download_jobs : owns
    artists o|--o{ download_jobs : references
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
        INTEGER artist_id FK
        INTEGER album_id FK
        TEXT file_path UK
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

Диаграмма показывает часть физических связей. Отношения M:N реализованы через промежуточные таблицы, а владелец задания — nullable FK. Полная модель также включает каталог радара, квитанции загрузок, индексационные операции и историю аудита.

| 25 таблиц | 20 внешних ключей | 48 явных индексов | 13 триггеров |
| :---: | :---: | :---: | :---: |

Статистика относится к чистой схеме версии 17, создаваемой непосредственно через db.Open; старые экземпляры могут содержать дополнительные исторические индексы. Системная sqlite_sequence не входит в число таблиц.

**Почему SQLite?** Для одного экземпляра сервиса локальная реляционная БД обеспечивает целостность и удобное резервирование без отдельного DB-сервера. WAL допускает параллельное чтение с записью, при этом писатели сериализуются. Не все данные восстанавливаются пересканированием: аккаунты, очередь и история аудита требуют резервной копии.

[Схема](docs/database/schema.md) · [Полные ER-диаграммы](docs/database/erd.md) · [Связи](docs/database/relationships.md) · [Инициализация БД](docs/database/README.md#инициализация-схемы) · [Индексы и поиск](docs/database/indexes-and-search.md).

## Безопасность

Права проверяются на backend независимо от того, скрывает ли React кнопки административных действий.

| Операция | user | admin |
| --- | :---: | :---: |
| Чтение общей медиатеки | Да | Да |
| Создание загрузок | Да | Да |
| Просмотр, повтор и удаление заданий | Свои | Все |
| Работа со staging | Свои задания | Все |
| Импорт | Свой, без слияния | По правилам операции |
| Изменение опубликованных тегов | Нет | Да |
| Удаление и перемещение опубликованных файлов | Нет | Да |
| Backfill и исправления аудита | Нет | Да |
| Управление общей очередью и радаром | Нет | Да |

- **Authentication:** пароль предварительно хешируется SHA-256 с разделением контекста, затем bcrypt; сессия подписана HMAC-SHA256. Cookie HttpOnly, SameSite=Strict, Secure при прямом TLS или `SESSION_COOKIE_SECURE=true`.
- **Сессия:** приоритет у непустой cookie, также поддерживается `Authorization: Bearer <token>`. Токен в URL игнорируется. HTTP-лог приложения исключает строку запроса. Выход удаляет cookie, копия токена действует до истечения TTL (по умолчанию 7 суток).
- **Лимиты:** вход — 5 попыток за 15 минут на пару IP и email, регистрация — 3 в час на IP. За прокси проверьте [доверенный адрес и журналы](docs/architecture/deployment.md#проверка-входа-за-reverse-proxy).
- **Authorization:** роль берётся из SQLite, владельца задания задаёт сервер. Чужие задания недоступны; регистрация создаёт только user.
- **Filesystem:** PathSandbox, дескрипторные операции SafeFS и mediaexec защищают границы MUSIC_DIR и staging. No-merge импорт обычного пользователя не перезаписывает существующие записи.
- **Deployment:** непривилегированный процесс, секреты вне Git, ограничения systemd или контейнера.

[Аккаунты и RBAC](docs/architecture/accounts.md) · [Безопасность файлов](docs/architecture/security.md).

## Технологический стек

| Область | Технологии и назначение |
| --- | --- |
| Backend | Go 1.26, Chi — HTTP и прикладные модули |
| Frontend | React 19, TypeScript 5.9, Vite — SPA |
| UI | Tailwind CSS 4, Radix UI, Lucide |
| State / routing | TanStack Query, React Router |
| Tables / lists | TanStack Table, TanStack Virtual |
| Database | SQLite WAL, modernc.org/sqlite |
| Audio | yt-dlp, FFmpeg, FFprobe, ID3v2.4 |
| API contracts | OpenAPI 3.0.3, openapi-typescript |
| Quality | Go Test, Vitest, Playwright, axe |
| Infrastructure | GitHub Actions, Linux, systemd, Docker Compose |

Точные зависимости: [go.mod](go.mod) и [frontend/package.json](frontend/package.json).

## Развёртывание и конфигурация

```mermaid
flowchart TD
    U["Browser"] --> P["HTTPS reverse proxy · optional for local use"]
    P --> S{"Способ запуска"}
    S -->|"systemd · основной"| G["Linux service"]
    S -->|"Docker Compose · альтернативный"| C["Single container"]
    G --> B["Go binary + embedded React"]
    C --> B
    B --> DB[("Local SQLite")]
    B --> M["MUSIC_DIR"]
    B --> T["Staging"]
    B --> X["yt-dlp / FFmpeg / FFprobe"]
```

Два варианта — альтернативы, а не два экземпляра на одной базе. Production frontend уже встроен в бинарник; Node.js в runtime не требуется.

| | systemd / binary | Docker Compose |
| --- | --- | --- |
| Назначение | Штатный production | Дополнительная установка |
| Сборка | scripts/build-production.sh | Dockerfile, локальный image |
| Runtime | Go + установленные media tools | Один непривилегированный контейнер |
| Данные | Каталоги хоста | Постоянные bind mounts |
| Конфигурация | .env | .env.docker |

<details>
<summary><strong>Docker Compose — установка и запуск</strong></summary>

Поддерживаемая платформа: Linux amd64, Docker Engine, BuildKit и Compose v2.

```bash
cp .env.docker.example .env.docker
mkdir -p data music_library tmp_downloads
id -u
id -g
openssl rand -hex 32
```

В `.env.docker` задайте SECRET_KEY, PUID/PGID владельца каталогов (не root), пути хранения и `APP_PORT=127.0.0.1:8010` для локального доступа. При других UID/GID обеспечьте соответствующие права записи. Не размещайте SQLite на сетевой ФС.

```bash
docker compose --env-file .env.docker config --quiet
docker compose --env-file .env.docker build
```

При пустой таблице users создайте администратора. Если на хосте есть Go 1.26:

```bash
read -r -s -p "Admin password: " ADMIN_PASSWORD
printf '\n'
if ADMIN_PASSWORD_HASH="$(printf '%s' "$ADMIN_PASSWORD" | go run ./cmd/passwordhash)"; then
  ADMIN_PASSWORD_HASH="$ADMIN_PASSWORD_HASH" \
    docker compose --env-file .env.docker run --rm --no-deps \
    -e ADMIN_PASSWORD_HASH music-service bootstrap-admin --email admin@example.com
fi
unset ADMIN_PASSWORD ADMIN_PASSWORD_HASH
```

Без Go на хосте можно выполнить passwordhash в отдельном Go-контейнере, подключив только необходимые исходники и модульные файлы. Подробная инструкция сохранена в [руководстве Docker](docs/operations/docker.md).

После успешного bootstrap (или если администратор уже создан):

```bash
docker compose --env-file .env.docker up -d
docker compose --env-file .env.docker ps
```

Данные хранятся вне контейнера. Для cookies используйте [compose.cookies.yaml](compose.cookies.yaml) с read-only mount; не включайте секреты в image. Не открывайте HTTP напрямую в интернет.

</details>

<details>
<summary><strong>Systemd, reverse proxy и обновление</strong></summary>

Штатная служба описана в [music-manager.service](music-manager.service), единый процесс выпуска — [scripts/deploy.sh](scripts/deploy.sh). Сервис работает от отдельного пользователя, читает .env, запускает production-бинарник и применяет ограничения systemd. Пути и права должны соответствовать реальному окружению. Reverse proxy завершает TLS и передаёт `/music-assets/*` без изменения URI. Перед обновлением сохраните резервную копию БД; обычный релиз не сбрасывает данные и не создаёт администратора повторно. Ручной Deploy в GitHub Actions не является автоматическим следствием CI.

</details>

### Основные параметры

| Переменная | Назначение |
| --- | --- |
| MUSIC_DIR / MUSIC_HOST_DIR | Постоянная коллекция |
| TMP_DIR / STAGING_HOST_DIR | Буфер загрузок |
| DATABASE_PATH / DATA_HOST_DIR | Локальная SQLite / её host-каталог |
| SECRET_KEY | Секрет подписи сессии, минимум 32 символа |
| HOST, PORT / APP_PORT | HTTP bind / опубликованный порт |
| TRUSTED_PROXY_IP | IP непосредственного доверенного прокси. Только от него принимается крайний правый IP в X-Forwarded-For. Без настройки используется адрес соединения |
| SESSION_TTL, SESSION_COOKIE_SECURE | Время жизни сессии, HTTPS cookie |
| MAX_CONCURRENT_DOWNLOADS | Число workers, по умолчанию 2 |
| RADAR_SCAN_INTERVAL_HOURS | Интервал сканирования, по умолчанию 24 часа |
| YTDLP_COOKIES_PATH / YTDLP_COOKIES_FILE | Необязательный файл cookies |
| CENSOR_CLOUD_ENABLED | Облачный анализ цензуры, по умолчанию false |

Полные шаблоны: [.env.example](.env.example) · [.env.docker.example](.env.docker.example). [Архитектура развёртывания](docs/architecture/deployment.md).

## Структура репозитория

```text
music_service/
├── cmd/                  # Server и утилиты
├── internal/
│   ├── api/              # Chi router, middleware и HTTP-контракты
│   ├── config/           # Конфигурация
│   ├── core/             # Auth, sandbox, SafeFS, mediaexec
│   ├── features/         # Прикладные модули и их HTTP-обработчики
│   │   ├── accounts/     # Аккаунты, сессии и авторизация
│   │   ├── downloader/  # Preflight, SQLite-очередь и workers
│   │   ├── filemanager/ # Операции с файлами медиатеки
│   │   ├── tageditor/   # ID3, обложки, staging и импорт
│   │   ├── audit/       # Аудит и исправления
│   │   ├── radar/       # Мониторинг релизов
│   │   └── lyrics/      # HTTP API текстов песен
│   ├── services/         # Общие resolver, media, staging, scanner и organizer
│   ├── db/               # SQLite, DAL и schema.sql v17
│   └── id3/              # Метаданные MP3
├── frontend/             # React SPA и browser tests
├── web/                  # Embedded production assets
├── docs/                 # Техническая документация
├── scripts/              # Build, verify, smoke и deploy
├── .github/              # CI/CD и материалы README
├── Dockerfile
├── compose.yaml
├── go.mod
└── music-manager.service
```

## Тестирование и CI/CD

GitHub Actions запускает проверку PR и push для main/develop. CI и ручной Deploy переиспользуют workflow проверки; деплой требует отдельного запуска.

| Уровень | Что проверяется |
| --- | --- |
| Backend | Go unit / integration tests, race detector, SQLite schema initialization |
| HTTP | Реальные маршруты Go, OpenAPI и согласованность generated types |
| Frontend | Typecheck, ESLint, Vitest, Playwright и axe |
| Файловая безопасность | Traversal, symlink, коллизии и восстановление операций |
| Production | Embedded assets, запуск бинарника, Docker Compose smoke |
| Инфраструктура | Проверки скриптов, OpenAPI, секретов и workflow |

<details>
<summary><strong>Команды локальных проверок</strong></summary>

```bash
go test ./...
go test -race ./...
pnpm --dir frontend install --frozen-lockfile
pnpm --dir frontend typecheck
pnpm --dir frontend lint
pnpm --dir frontend test
bash scripts/build-production.sh
```

Браузерные проверки требуют установленного Chromium для Playwright. Внешние провайдеры в автоматических сценариях заменены заглушками или синтетическими источниками. Зелёный CI не доказывает доступность каждого музыкального сервиса и не заменяет проверку production.

</details>

[Диаграмма CI и ручного выпуска](docs/architecture/deployment.md#проверки-и-выпуск) · [CI workflow](.github/workflows/ci.yml) · [Reusable verify](.github/workflows/verify.yml) · [Результаты Actions](https://github.com/kex1tu/music_service/actions).

## Документация

| Документ | Что внутри |
| --- | --- |
| [Архитектура](docs/architecture/README.md) | Компоненты, frontend/backend, загрузки, аудит, радар, безопасность |
| [База данных](docs/database/README.md) | Схема, связи, ограничения, индексы и жизненный цикл данных |
| [ER-диаграммы](docs/database/erd.md) | Полная модель данных |
| [OpenAPI](docs/api/openapi/openapi.yaml) | HTTP-контракт с отдельными Path Item и схемами |
| [Развёртывание](docs/architecture/deployment.md) | Сборка, runtime, выпуск и восстановление |
| [Docker Compose](docs/operations/docker.md) | Установка, конфигурация и резервирование контейнера |

## Ограничения и условия использования

- Работа с внешними источниками зависит от доступности API, авторизации, региона и изменений провайдеров; прямое скачивание из каталога не гарантируется.
- Конвертация в MP3 320 kbps не улучшает качество исходного аудио. Метрики кодека и частотного среза помогают оценивать источник, но не восстанавливают утраченные данные.
- SQLite рассчитана на локальное хранение и один экземпляр приложения; резервное копирование должно учитывать WAL и служебное состояние.
- Регистрация не включает SMTP, подтверждение email и восстановление пароля. Облачный аудит и акустическое распознавание зависят от отдельной настройки.
- Torrent transport и глобальный музыкальный плеер не реализованы. Возможности интерфейса и каталогов ограничены текущими контрактами.

Используйте Music Service для материалов, на загрузку и обработку которых у вас есть необходимые права, с соблюдением условий внешних сервисов. Лицензия проекта отдельно не определена; открытый доступ к исходному коду не означает разрешение на их свободное распространение или переработку.

---

<div align="center"><strong>Music Service</strong> · Your music. Your library. Your server.</div>
