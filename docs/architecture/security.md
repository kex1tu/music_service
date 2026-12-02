# Сессии и безопасность файлов

Сессия администратора подписана HMAC-SHA256, пароль проверяется через bcrypt. Имя и срок cookie задаёт конфигурация. Cookie использует HttpOnly и SameSite=Strict, флаг Secure включается настройкой.

Разрешение путей выполняет PathSandbox. Файловый слой safefs удерживает ссылку на открытый корень, а mediaexec передаёт файловые дескрипторы медиапроцессам. Каталоги медиатеки и временных файлов имеют отдельные границы.

Источники: [auth](../../internal/core/auth/), [sandbox](../../internal/core/sandbox/), [safefs](../../internal/core/safefs/), [mediaexec](../../internal/core/mediaexec/).
