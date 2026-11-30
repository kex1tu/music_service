# Деплой

Схема выпуска и доставки: **рабочая ветка от `develop` → PR в `develop` → release PR из `develop` в `main` → отдельный запуск деплоя**.

Действующий GitHub Actions ([`deploy.yml`](../../.github/workflows/deploy.yml)) выполняет:
- на `pull_request` в `develop` и `main` — прогон тестов (`test`);
- на `push` в `main` — прогон тестов и статическую сборку Linux amd64 бинарника с загрузкой артефакта (`test` → `build`), **без автоматической установки на серверы**;
- на ручной запуск `workflow_dispatch` — разрешено **только для ветки `main`** и с явным выбором цели (`nl_music`, `server2` или `all`): сначала выполняются проверки и сборка, затем установка через [`scripts/deploy.sh`](../../scripts/deploy.sh) с проверкой SHA256.

Переход на обновлённый workflow становится действующим после его попадания в `main`. Перед запуском проверяйте фактические настройки конкретной цели. Сценарий canary и продвижения описан отдельно как предложение.

[Workflow](../../.github/workflows/deploy.yml) · [Скрипт](../../scripts/deploy.sh) · [Порядок работы](../development/contributing.md) · [План canary](../plans/backlog/ci-cd.md)
