# Развертывание и эксплуатация

## Состав окружения

```text
GitHub Pages / static hosting: каталог web/
Deplexo: Go API из Dockerfile
Supabase/PostgreSQL: отдельная managed база и schema migrations
GitHub Actions: проверки и публикация по настроенным workflows
```

Успешный `Go CI` после push в `main` запускает `Deploy backend to Deplexo`. Workflow проверяет, что протестированный коммит по-прежнему находится на вершине `main`.

## Настройки Deplexo

В окружении приложения Deplexo задайте:

- `DATABASE_URL` — закрытая строка подключения к PostgreSQL с SSL.
- `JWT_SECRET` — случайный секрет длиной не менее 32 байт.
- `ALLOWED_ORIGINS=https://q1est.github.io` — origin GitHub Pages без пути `/IS_ej/`.
- `PORT` — порт HTTP-сервера. Для контейнера по умолчанию используется `8080`.

В GitHub Actions переменная `DEPLEXO_APP_ID` хранит UUID приложения, а секрет `DEPLEXO_API_KEY` используется для запуска и проверки статуса выкладки. `DATABASE_URL` и `JWT_SECRET` хранятся в Deplexo.

## Проверка выкладки

1. В Actions откройте `Go CI` для нужного SHA в `main`, затем соответствующий запуск `Deploy backend to Deplexo`.
2. Убедитесь, что шаг `Deploy and verify the tested commit` выполнен успешно. Он сверяет SHA выкладки в Deplexo, проверяет готовность API и CORS для `https://q1est.github.io`.
3. Откройте [публичный health check](https://elzhur-api.de.deplexo.com/healthz). При готовности API возвращает HTTP 200 и `{"status":"ok"}`.
4. Если Deplexo подтвердил успех, а проверка готовности сразу после выкладки упала, дождитесь ответа `/healthz` и повторите упавшее задание. Workflow может использовать уже созданную выкладку для того же SHA.

Netrun использовался до перехода на Deplexo. Workflow `Sync backend to Netrun` отключён. [Инструкция Netrun](../deploy/netrun/README.md) сохранена для истории.

## GitHub Pages frontend

Frontend — статические файлы. API base URL находится в `web/config.js`; при публикации Pages подставляет в него `https://elzhur-api.de.deplexo.com` из GitHub Actions variable `NETRUN_API_URL`. Имя переменной сохранено для совместимости с текущим workflow Pages. После деплоя:

1. Убедиться, что Pages build успешен.
2. Проверить загруженный `web/config.js`, что в bundle указан только публичный HTTPS API endpoint.
3. Проверить точный CORS origin на backend.
4. Открыть сайт в гостевой сессии и проверить отсутствие Console errors.
5. В QA environment проверить вход/роли, не используя production записи без согласованного тестового аккаунта.

## Порядок выпуска

1. Review diff; не включать локальные `.env`, токены, реальные выгрузки или тестовые персональные данные.
2. Запустить Go tests/vet, JS tests, миграционные/интеграционные проверки на disposable базе.
3. Проверить функциональные кейсы `docs/functional-testing.md`.
4. Сверить commit/branch и CI result. Учесть, что `main` может автоматически деплоить.
5. Применить миграции отдельным согласованным этапом по процедуре `database.md` — не считать deploy приложения применением SQL.
6. Проверить API health, CORS, login/refresh, основные чтения и безопасный QA smoke.
7. Проверить deployment logs, метрики ошибок и rollback plan.

## Health и диагностика

- `GET /healthz` делает ping к PostgreSQL и сообщает доступность приложения/БД.
- 401: проверьте session expiration, Authorization header и активность пользователя.
- 403: сверяйте principal roles, школьный scope, class/subject assignment и permissions.
- `criteria_incomplete`: проверьте количество criteria в школе; не создавайте их вручную без проверенного Excel/schema шаблона.
- Attendance SQL/table errors: проверьте, применена ли миграция `attendance_records` в целевой БД.
- Не отображаются таблицы: проверьте Network запросы admin resources/users/invites/audit и backend логи; успешный health check не гарантирует, что все таблицы созданы.
- CORS: origin должен точно совпадать, включая схему и домен, но не включать path.

Логи перед отправкой необходимо очистить от access/refresh tokens, email, имён, табельных номеров, DSN и ученических данных.

## Rollback

Rollback приложения и schema rollback — разные операции. Версию образа можно откатить по процедуре платформы, если предыдущая версия совместима с текущей схемой. Не делайте `db reset` для rollback. Для миграций подготовьте отдельный migration-specific rollback/forward-fix план и восстановление backup; destructive restore требует явного согласования.


## Запуск после сна бесплатного сервера

Frontend перед первым обращением к API проверяет `GET /healthz`, ожидая JSON `{"status":"ok"}`. Проверки выполняются с паузами в пределах 60 секунд, максимум 10 секунд на попытку. Временные 5xx, сетевые ошибки и HTML-страница запуска не считаются готовностью. Ответы 400/401/403/404 останавливают ожидание с сообщением о проверке адреса API и доступа.

Если проверка длится более 500 мс, появляется экран ожидания; после запуска открывается нужная страница. При неудаче доступна кнопка «Повторить подключение». Введённые данные на текущей странице сохраняются. Параллельные запросы используют один цикл проверки; после 30 секунд без успешных запросов готовность проверяется заново. Постоянных фоновых пингов нет.

Запросы приложения отправляются после готовности сервера; сетевые ошибки при сохранении не приводят к автоматическому повтору записи. Ошибки авторизации обрабатываются прежним механизмом обновления токена. Ключ Deplexo используется в GitHub Actions. Если API не становится доступным, проверьте состояние приложения и логи выкладки в кабинете Deplexo.
