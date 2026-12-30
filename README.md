# PlatformSale

Open-source multi-tenant ERP


## Stack

- **Language:** Go 1.27
- **HTTP:** Gin
- **Database:** PostgreSQL 19
- **Database access:** pgx/v5 + sqlc
- **Migrations:** golang-migrate (SQL files embedded into the binary)
- **Background jobs:** river (Postgres-backed job queue)
- **i18n:** go-i18n with embedded YAML catalogs split by namespace in `internal/platform/i18n/locales` (`<namespace>.<lang>.yaml`, default language: `en`)
- **Frontend:** React 19 + TypeScript, Vite, Ant Design, Vitest (SPA under `web/office`, served at `/office/`)

## Development

The project is developed inside a Dev Container that bundles Go, PostgreSQL and the job queue for isolation.

1. Open this directory in VS Code.
2. Run **"Reopen in Container"**.
3. The container sets up `DB_HOST`/`DB_PORT`/`DB_USER`/`DB_PASSWORD`/`DB_NAME` for PostgreSQL automatically.

### Commands

Root Makefile shortcuts:

- Start the development environment: `make start` (applies migrations and runs the Go server and Vite dev server; Ctrl-C stops both)
- Build production assets and the server binary: `make build` (builds `web/office` and `bin/platform-sale` with embedded assets)

Run from the Dev Container:

- Apply migrations: `go run ./cmd/migrate` (applies both application and River migrations)
- Reset the development database: `make db-reset` (or `go run ./cmd/db-reset`). Requires `APP_ENV=development`, a `DB_NAME` ending with `_development`, and typing the exact database name to confirm. Stop the Go server and River worker first. Permanently deletes all objects and data in schema `public`, including River jobs and migration history, then reapplies application and River migrations. Other schemas are not reset. The schema reset is transactional, but migrations run after it commits; if migrations fail, fix the cause and run `go run ./cmd/migrate`.
- Roll back the last migration: `go run ./cmd/rollback` (use `-steps N` to roll back more)
- Start the HTTP server and River worker: `go run ./cmd/server`
- Regenerate database code after changing SQL: `go tool sqlc generate`
- Run tests: `go test ./...` (PostgreSQL integration tests use `DB_*` and are skipped when `DB_HOST` is unset)
- Run linter: `golangci-lint run ./...`

Frontend (from `web/office`, Node.js 24):

- Install dependencies: `npm ci`
- Start the Vite dev server: `npm run dev` (listens on `http://acme.localhost:80`; proxies `/api` to `http://localhost:8080`)
- Run frontend tests: `npm test`
- Typecheck: `npm run typecheck`
- Build assets into `internal/web/dist/office` for embedding into the Go binary: `npm run build`

In development `PLATFORM_DOMAIN` is `localhost`, so tenant hosts look like `acme.localhost`. The office SPA is available at `/office/`, its login page at `/office/login`. The embedded production build is produced by running `npm run build` (or `npm --prefix web/office ci && npm --prefix web/office run build`) before `go build`; without it the server returns 503 for `/office/` while `/api` keeps working.

Configuration is read from environment variables: `DB_HOST`, `DB_PORT` (default `5432`), `DB_USER`, `DB_PASSWORD`, `DB_NAME`, `DB_SSLMODE` (default `disable`), `DB_LOG_QUERIES` (default `false`; set to `true` to log SQL queries with arguments, intended for local development). When stderr is a terminal, server logs are colorized and multiline values such as SQL are printed as indented blocks; set `NO_COLOR=1` to disable colors.

`APP_ENV=development` enables the destructive `db-reset` command and is set by the Dev Container. Rebuild the container after changing its configuration to pick up this variable. The Makefile does not set it automatically; this guard and the confirmation do not replace checking that `DB_*` points to the intended development database.

The HTTP server additionally reads:

- `HTTP_ADDR` (default `:8080`)
- `HTTP_READ_HEADER_TIMEOUT` (default `5s`)
- `HTTP_READ_TIMEOUT` (default `15s`)
- `HTTP_WRITE_TIMEOUT` (default `30s`)
- `HTTP_IDLE_TIMEOUT` (default `60s`)
- `PLATFORM_DOMAIN` (required) — the main domain used for company subdomains and host-based routing
- `BASE_URL` (default `https://<PLATFORM_DOMAIN>`) — public URL used to build confirmation links
- `TOKEN_SECRET` (required, at least 32 bytes) — signing key for confirmation tokens and CSRF cookies
- `TOKEN_SECRET_OLD` (optional) — previous signing key accepted during rotation
- `COOKIE_SECURE` (default `true`) — set to `false` for local plain-HTTP development

The company registration flow lives under `/join` on the platform domain (`/join/welcome`, `/join/confirm`). Confirmation emails are queued in River and sent by the worker started in `cmd/server`; the email sender currently writes them to the application log.

Tenant hosts serve the office SPA at `/office/` and the auth API under `/api/auth/*` (`request-link`, `verify-link`, `me`, `logout`). Login links point to `/office/login#token=...`; the page submits the token explicitly after the user clicks the confirmation button. API requests use `credentials: "same-origin"` and send the CSRF token from the `__Host-csrf` cookie (or `csrf` when `COOKIE_SECURE=false`) in `X-CSRF-Token`.

Authenticated office APIs are namespaced under `/api/office`: `/api/office/business-lines`, `/api/office/customers` (list, create, detail, update, state transitions, and `/api/office/customers/:id/bank-accounts` list/create/update/close), `/api/office/api-keys`, and `/api/office/audit`. Business line endpoints support list (`GET`), create (`POST`), rename (`PATCH /api/office/business-lines/:id` with optional `expected_updated_at`), and state transitions (`PATCH /api/office/business-lines/:id/state` with `active`/`archived`); active names are unique per company case-insensitively, and the last active business line cannot be archived. Business lines are managed in the office SPA under `Settings → Business Lines` (`/office/settings/business-lines`), while the header selector shows only active lines. All office endpoints require a session; mutations additionally require CSRF. `PATCH /api/office/customers/:id` and `PATCH /api/office/customers/:id/bank-accounts/:accountID` support partial updates: omitted fields stay unchanged, `null` or an empty string clears optional fields, and optional `expected_updated_at` enables optimistic concurrency (a stale value returns `409 conflict`). Customer updates accept partial nested `company`/`individual` objects; an omitted `name` is preserved, while `null` or an empty `name` re-derives it from the resulting details. Bank account create/update/close mutations are recorded in the audit log with `entity_type=bank_account` under the customer root entity. `GET /api/office/audit` requires a session and returns the company's audit history newest first, with optional filters by `root_entity_type`/`root_entity_id` and `entity_type`/`entity_id` (both fields of a pair must be provided), `limit`/`offset` pagination (default `limit=20`, max `100`), and a resolved `actor_label` per entry.

API keys are managed through `/api/office/api-keys` and in the office SPA under `Settings → API Keys` (`/office/settings/api-keys`). `GET /api/office/api-keys` returns the company's keys (metadata only, never the secret or hash) and `available_scopes`; `POST /api/office/api-keys` accepts `{"name": "...", "scopes": ["customers:read"], "expires_at": "...", "business_line_id": "..."}` (expiry and business line optional) and returns `201` with the key metadata and a one-time `secret`; `POST /api/office/api-keys/:id/revoke` soft-revokes a key idempotently. A `null`/omitted `business_line_id` leaves the key company-wide, while a provided value must reference a business line of the same company and is immutable afterwards. Key names are trimmed and limited to 100 characters; scopes are normalized (trimmed, deduplicated, sorted) against the starter registry `customers:read` and `customers:write`; an `expires_at` must be in the future. Keys are opaque tokens formatted as `ps_live_<key_id>_<secret>` (16 lowercase hex characters for `key_id`, 32 random bytes base64url for `secret`). Only `SHA-256(full token)` is stored in the database, and the full token is shown once in the create response. `ps_test_*` is reserved for a future sandbox. Both key creation and revocation are recorded in the audit log as `api_key.created` and `api_key.revoked`, and audit entries with an `api_key` actor resolve their label to the key name.

The tenant subdomain reserves `/api/external/v1` for the external API; no external business endpoints are registered yet. Future external requests authenticate with `Authorization: Bearer ps_live_<key_id>_<secret>` on the tenant host (the company is resolved from the tenant subdomain, and the key must belong to that company), and required scopes are enforced from the key's scopes (`insufficient_scope` when missing). Revoked, expired, mismatched or cross-company keys are rejected with `401 unauthorized` and a `WWW-Authenticate: Bearer` header.

## License

[MIT](LICENSE)
