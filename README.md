# CheezyGG

MVP сервиса пополнения Steam через Platega и GreenGamePay. Проект рассчитан на изучение Go: HTTP-слой использует стандартную библиотеку, SQL выполняется через `pgx`, внешние API изолированы интерфейсами.

## Быстрый запуск

```powershell
Copy-Item .env.example .env
docker compose -f docker-compose.yml -f docker-compose.local.yml up --build
```

Для Compose добавьте в `.env` отдельный `POSTGRES_PASSWORD` с тем же значением, которое указано в `DATABASE_URL`. В production базовый Compose не публикует порты; Nginx должен быть подключён к внешней сети `backend-network` и проксировать на `http://cheezygg:8080`.

Откройте <http://localhost:8080>: форма расчёта пополнения доступна сразу, без регистрации. Для сохранения Steam-логина, быстрых повторных платежей и участия в акциях создайте аккаунт; checkout заказа выполняется после входа. React/Vite SPA работает через same-origin `/api/v1`; в mock-режиме ссылка оплаты ведёт на `/dev/payments/...`, после подтверждения worker выполнит mock-пополнение.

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

Суммы хранятся в копейках. Лимит доступного баланса рассчитывается как 90% текущего баланса GreenGamePay минус активные резервы; проверка сериализуется PostgreSQL advisory lock.

## Совместимость пользователей

`users.email`, `users.password_hash`, `password_updated_at`, `email_verified_at` и `is_banned` совместимы с `xray-vpn-bot`. Пароли используют Argon2id PHC (`m=19456,t=2,p=1`), поэтому существующий хеш можно проверить без сброса пароля. Сессии и роли CheezyGG отдельные.
