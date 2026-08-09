# CheezyGG

MVP сервиса пополнения Steam через Platega и GreenGamePay. Проект рассчитан на изучение Go: HTTP-слой использует стандартную библиотеку, SQL выполняется через `pgx`, внешние API изолированы интерфейсами.

## Быстрый запуск

```powershell
Copy-Item .env.example .env
docker compose -f docker-compose.yml -f docker-compose.local.yml up --build
```

Оба сервиса `migrate` и `cheezygg` запускаются из одного образа с разными командами. Local override собирает `cheezygg:local` один раз через сервис `cheezygg`; базовый production Compose скачивает `ghcr.io/${GHCR_USERNAME}/cheezygg:${CHEEZYGG_TAG}`. GitHub username и тег задаются в `.env`, значение username указывайте в lowercase.

Для Compose добавьте в `.env` отдельный `POSTGRES_PASSWORD` с тем же значением, которое указано в `DATABASE_URL`. В production базовый Compose не публикует порты; Nginx должен быть подключён к внешней сети `backend-network` и проксировать на `http://cheezygg:8080`.

Production-обновление образа:

```powershell
docker compose pull
docker compose up -d
```

Если GHCR package приватный, перед этим выполните `docker login ghcr.io`; публичный package скачивается без авторизации.

Откройте <http://localhost:8080>: форма расчёта пополнения доступна сразу, без регистрации. Для сохранения Steam-логина, быстрых повторных платежей и участия в акциях создайте аккаунт; checkout заказа выполняется после входа. React/Vite SPA работает через same-origin `/api/v1`; в mock-режиме ссылка оплаты ведёт на `/dev/payments/...`, после подтверждения worker выполнит mock-пополнение.

В операторской панели комиссия меняется без перезапуска: процент и фиксированная часть сохраняются в PostgreSQL и сразу используются для новых расчётов. `MARKUP_BPS` и `FIXED_FEE_KOPECKS` задают только начальные значения при первом запуске; уже сохранённые оператором настройки при рестарте не перезаписываются. Созданные quotes и заказы хранят собственный снимок цены.

Проверки без Docker:

```powershell
$env:GOSUMDB = "off"
go test ./...
go test -race ./...
go vet ./...
```

Для live-режима задайте `PROVIDER_MODE=live`, публичный `PUBLIC_BASE_URL`, ключи Platega/GreenGamePay и Telegram. Callback Platega должен быть публичным HTTPS endpoint.

`PUBLIC_BASE_URL` — внешний URL сайта (`https://pay.example.ru`), а не Docker-адрес. Go внутри контейнера слушает `HTTP_ADDR=:8080`; `COOKIE_SECURE=true` и live требуют HTTPS.

## Структура

- `cmd/cheezygg` — запуск HTTP-сервера, миграций и фонового worker.
- `internal/app` — прикладные сценарии регистрации, quote, checkout, callback и fulfillment.
- `internal/providers` — mock и HTTP-клиенты внешних API.
- `internal/store` — PostgreSQL-репозитории и транзакции резервирования.
- `internal/httpserver` — JSON API, cookie-сессии, CSRF, SPA fallback и health/webhook routes.
- `frontend` — React/Vite интерфейс с dark design system, кабинетом и операторской панелью.
- `deploy/nginx.cheezygg.conf` — пример reverse proxy для внешней сети.
- `.github/workflows/ci.yml` — тесты, кешируемая сборка минимального образа и публикация в GHCR для основной ветки и тегов `v*`.

Суммы хранятся в копейках. Лимит доступного баланса рассчитывается как 90% текущего баланса GreenGamePay минус активные резервы; проверка сериализуется PostgreSQL advisory lock.

## Совместимость пользователей

`users.email`, `users.password_hash`, `password_updated_at`, `email_verified_at` и `is_banned` совместимы с `xray-vpn-bot`. Пароли используют Argon2id PHC (`m=19456,t=2,p=1`), поэтому существующий хеш можно проверить без сброса пароля. Сессии и роли CheezyGG отдельные.
