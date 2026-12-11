# Деплой

Схема выпуска и доставки: **рабочая ветка от `develop` → PR в `develop` → release PR из `develop` в `main` → отдельный ручной запуск деплоя**.

После интеграции KEX-33 [CI](../../.github/workflows/ci.yml) проверяет PR в `develop` и `main`, push в эти ветки и отдельные ручные запуски. Рабочие ветки без PR не запускают CI. Ни одно событие CI не устанавливает бинарник на сервер.

`scripts/build-production.sh` после сборки запускает `scripts/smoke-production-binary.sh` на итоговом артефакте во временном окружении: проверяются React root/deep links/assets, `/downloads` content negotiation, auth login/logout, Legacy handoff и `FRONTEND_PRIMARY=legacy` rollback. Production-файлы и пользовательские данные не затрагиваются.

Для frontend rollback без отката всего релиза задать `FRONTEND_PRIMARY=legacy` в service environment (`.env`, загружаемый приложением из рабочего каталога) и перезапустить `music-manager.service`. Это переключает только основной UI route на Legacy; API, сессии и данные не изменяются. React остаётся доступен на `/app/*`, пока assets встроены. Это операционная инструкция, а не разрешение на production deploy в рамках KEX-16.

[Manual Deploy](../../.github/workflows/deploy.yml) разрешён только по `workflow_dispatch` из `main`, с явным выбором цели `nl_music`. Сервер `server2` выведен из эксплуатации; старые варианты в скрипте и проекте canary не являются разрешением на их использование. Перед выпуском общий [workflow проверки](../../.github/workflows/verify.yml) запускает проверки и собирает бинарник, фиксирует commit и SHA256. Deploy скачивает артефакт этого запуска, проверяет SHA256 и только затем вызывает [scripts/deploy.sh](../../scripts/deploy.sh). Очередь деплоя отдельная, текущий выпуск не отменяется новым CI.

Ручной запуск нового workflow доступен после его попадания в ветку по умолчанию `main`. Пока изменения находятся только в `develop`, действующая конфигурация выпуска в `main` не меняется. Не запускать старые цели. Перед разрешённым выпуском проверить настройки сервера и обязательные статусы PR. Canary и продвижение описаны отдельно как предложение.

[Проверки](../development/testing.md) · [Порядок работы](../development/contributing.md) · [План canary](../plans/backlog/ci-cd.md)
