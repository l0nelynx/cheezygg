# CheezyGG

CheezyGG is a Steam balance top-up service with Platega payment processing and GreenGamePay fulfillment. It provides a customer-facing storefront, account management, order tracking, and an operator console for pricing, provider status, retries, and refunds.

## Features

- Steam login validation and real-time RUB-to-USD quotes through GreenGamePay.
- Guest quotes with authenticated checkout and order history.
- Platega payment links, authenticated callbacks, and payment status polling.
- Asynchronous fulfillment using a PostgreSQL-backed job queue.
- Balance reservations with a configurable 90% provider capacity limit.
- Runtime commission settings managed from the operator console.
- Saved Steam accounts, password management, and role-based administration.
- Manual retry, review, funding alerts, and two-step refund confirmation.
- Mock and live provider modes.
- Health checks, structured logging, audit events, and graceful shutdown.

## Stack

- Go 1.26
- PostgreSQL 18
- React, TypeScript, and Vite
- Docker Compose
- Nginx reverse proxy

## Order flow

1. GreenGamePay validates the Steam login and returns the current quote.
2. CheezyGG calculates the customer price and stores an immutable quote snapshot.
3. PostgreSQL serializes the capacity check and reserves the provider balance.
4. Platega creates the payment transaction.
5. A verified callback or payment poll confirms the transaction.
6. The background worker creates and pays the GreenGamePay order.
7. Orders requiring intervention are moved to the operator queue without repeating uncertain side effects.

## Local development

Create the local environment file:

```bash
cp .env.example .env
```

Create the shared proxy network once, then start the application:

```bash
docker network create backend-network
docker compose -f docker-compose.yml -f docker-compose.local.yml up --build
```

Open [http://localhost:8080](http://localhost:8080). The example configuration uses mock providers, including a development-only payment confirmation page.

`POSTGRES_PASSWORD` must match the password embedded in `DATABASE_URL`. The local override exposes the application on port `8080` and PostgreSQL on port `55432`.

## Production deployment

The base Compose file pulls the same application image for both the `migrate` and `cheezygg` services:

```text
ghcr.io/${GHCR_USERNAME}/cheezygg:${CHEEZYGG_TAG}
```

Set `GHCR_USERNAME` in `.env` using lowercase characters. The public image produced by this repository is available as:

```text
ghcr.io/l0nelynx/cheezygg:latest
```

Pull and deploy the current image:

```bash
docker compose pull
docker compose up -d
```

The production Compose file does not publish application or database ports. Connect Nginx to `backend-network` and proxy requests to `http://cheezygg:8080`. An example configuration is available in [`deploy/nginx.cheezygg.conf`](deploy/nginx.cheezygg.conf).

Live mode requires:

- `PROVIDER_MODE=live`
- an external HTTPS `PUBLIC_BASE_URL`
- `COOKIE_SECURE=true`
- Platega merchant credentials
- GreenGamePay credentials
- Telegram operator notification credentials
- a strong session secret and database password

Platega callbacks must use a publicly reachable HTTPS endpoint. `PUBLIC_BASE_URL` is the external customer URL, not the internal Docker address.

## Configuration

| Variable | Purpose |
| --- | --- |
| `GHCR_USERNAME` | GitHub account or organization that owns the container image |
| `CHEEZYGG_TAG` | Container image tag, such as `latest` or a release version |
| `DATABASE_URL` | PostgreSQL connection string used by the application and migrations |
| `POSTGRES_PASSWORD` | PostgreSQL container password; must match `DATABASE_URL` |
| `PUBLIC_BASE_URL` | Public HTTPS origin used for payment return and callback URLs |
| `PROVIDER_MODE` | `mock` or `live` |
| `SESSION_SECRET` | Application session secret |
| `BOOTSTRAP_ADMIN_EMAIL` | Email of the idempotently created initial operator account |
| `BOOTSTRAP_ADMIN_PASSWORD` | Initial operator password |
| `MARKUP_BPS` | Initial percentage commission in basis points |
| `FIXED_FEE_KOPECKS` | Initial fixed commission in kopecks |

Commission environment variables are bootstrap defaults. Values saved through the operator console are stored in PostgreSQL, take effect immediately for new quotes, and are not overwritten during restart. Existing quotes and orders retain their original price snapshot.

See [`.env.example`](.env.example) for the complete configuration reference.

## Runtime commands

The container contains a single binary with three commands:

```text
cheezygg serve
cheezygg migrate
cheezygg healthcheck
```

Docker Compose runs migrations before starting the application. Health endpoints are available at `/health/live` and `/health/ready`.

## Testing

```bash
go test ./...
go test -race ./...
go vet ./...

cd frontend
npm ci
npm run typecheck
npm run build
```

Build the production image locally:

```bash
docker build -t cheezygg:local .
```

GitHub Actions runs Go tests, vet, the frontend build, and the container build. Trusted pushes to the default branch and version tags publish the minimal runtime image to GHCR.

## Project layout

- `cmd/cheezygg` — process entry point, migrations, HTTP server, and background worker.
- `internal/app` — application services and order workflows.
- `internal/providers` — Platega, GreenGamePay, Telegram, and mock adapters.
- `internal/store` — PostgreSQL repositories, reservations, jobs, and audit storage.
- `internal/httpserver` — JSON API, authentication, CSRF protection, webhooks, and SPA delivery.
- `internal/migrations` — embedded Goose migrations.
- `frontend` — React customer and operator interfaces.
- `deploy` — reverse proxy configuration examples.

Money is stored in integer minor units. Passwords use Argon2id, session tokens are stored as SHA-256 hashes, and all administrative mutations require authenticated operator access and CSRF validation.
