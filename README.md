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
- Start the Vite dev server: `npm run dev` (listens on `http://acme.localhost:80`; proxies `/api` and `/openapi` to `http://localhost:8080`)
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

Authenticated office APIs are namespaced under `/api/office`: `/api/office/business-lines`, `/api/office/customers` (list, create, detail, update, state transitions, and `/api/office/customers/:id/bank-accounts` list/create/update/close), `/api/office/api-keys`, and `/api/office/audit`. Business line endpoints support list (`GET`), create (`POST`), rename (`PATCH /api/office/business-lines/:id` with optional `expected_updated_at`), and state transitions (`PATCH /api/office/business-lines/:id/state` with `active`/`archived`); active names are unique per company case-insensitively, and the last active business line cannot be archived. Business lines are managed in the office SPA under `Settings → Business Lines` (`/office/settings/business-lines`), while the header selector shows only active lines. All office endpoints require a session; mutations additionally require CSRF. `PATCH /api/office/customers/:id` and `PATCH /api/office/customers/:id/bank-accounts/:accountID` support partial updates: omitted fields stay unchanged, `null` or an empty string clears optional fields, and optional `expected_updated_at` enables optimistic concurrency (a stale value returns `409 conflict`). Customer updates accept partial nested `company`/`individual` objects; an omitted `name` is preserved, while `null` or an empty `name` re-derives it from the resulting details. Bank account create/update/close mutations are recorded in the audit log with `entity_type=bank_account` under the customer root entity. Archived customers are read-only: profile and bank-account mutations return `409 archived`; archiving means the company stops working with the customer (logical deletion) — the record stays visible in history, audit, and the external API, but becomes read-only, so unarchive to edit. Archiving closes all its active bank accounts (`valid_to` = archive time, recorded in audit as `bank_account.closed`); unarchive does not reopen them (accounts are created anew after restore). `PATCH /api/office/customers/:id/state` remains allowed for archived customers (this is the unarchive path), and email/tax_id uniqueness applies to active customers only, so an archived customer does not block creating a new one with the same email/tax_id (unarchive fails with `409 email_taken`/`409 tax_id_taken` when an active customer has taken them in the meantime). `GET /api/office/audit` requires a session and returns the company's audit history newest first, with optional filters by `root_entity_type`/`root_entity_id` and `entity_type`/`entity_id` (both fields of a pair must be provided), `limit`/`offset` pagination (default `limit=20`, max `100`), and a resolved `actor_label` per entry.

API keys are managed through `/api/office/api-keys` and in the office SPA under `Settings → API Keys` (`/office/settings/api-keys`). `GET /api/office/api-keys` returns the company's keys (metadata only, never the secret or hash) and `available_scopes`; `POST /api/office/api-keys` accepts `{"name": "...", "scopes": ["customers:read"], "expires_at": "...", "business_line_id": "..."}` (expiry and business line optional) and returns `201` with the key metadata and a one-time `secret`; `POST /api/office/api-keys/:id/revoke` soft-revokes a key idempotently. A `null`/omitted `business_line_id` leaves the key company-wide, while a provided value must reference a business line of the same company and is immutable afterwards. Key names are trimmed and limited to 100 characters; scopes are normalized (trimmed, deduplicated, sorted) against the starter registry `customers:read` and `customers:write`; an `expires_at` must be in the future. Keys are opaque tokens formatted as `ps_live_<key_id>_<secret>` (16 lowercase hex characters for `key_id`, 32 random bytes base64url for `secret`). Only `SHA-256(full token)` is stored in the database, and the full token is shown once in the create response. `ps_test_*` is reserved for a future sandbox. Both key creation and revocation are recorded in the audit log as `api_key.created` and `api_key.revoked`, and audit entries with an `api_key` actor resolve their label to the key name.

### External API v1

The external API lives under `/api/external/v1` on tenant hosts. `GET /api/external/v1/customers/{id}` requires scope `customers:read` and returns the direct customer object (no wrapper; same fields as office customer detail, including archived customers). `POST /api/external/v1/customers` requires scope `customers:write` and creates an active customer, returning `201 Created` with the direct customer object, `Cache-Control: no-store`, and a `Location: /api/external/v1/customers/{id}` header. `PATCH /api/external/v1/customers/{id}` requires scope `customers:write` and partially updates a customer, returning `200 OK` with the direct customer object and `Cache-Control: no-store`: omitted fields stay unchanged, `null` or an empty string clears optional fields, an omitted `name` is preserved while `null` or an empty `name` re-derives it from the resulting details, and optional `expected_updated_at` enables optimistic concurrency (a stale value returns `409 conflict`). At most one of `company` or `individual` may be provided; when neither is provided the update is dispatched by the stored customer kind, and a mismatched details object returns `422 invalid_kind`. Archived customers are read-only and return `409 archived`. External requests authenticate with `Authorization: Bearer ps_live_<key_id>_<secret>`; the company is resolved from the tenant subdomain and the key must belong to that company. Revoked, expired, mismatched or cross-company keys are rejected with `401 unauthorized` and a `WWW-Authenticate: Bearer` header; missing scopes return `403 insufficient_scope`.

Data access is scoped by a shared `access.Scope` with the tenant company id and the API key's optional business line. A company-wide key can read any customer of the tenant; a line-scoped key uses a database query constrained by `company_id` and `business_line_id`, and returns `404 not_found` for customers from another business line. Creating a customer always takes `business_line_id` from the request body (required): a line-scoped key must send its own line, otherwise the create is rejected with `403 insufficient_scope`; a company-wide key may target any line of the company, and a line that does not belong to the company is rejected by the repository with `422 invalid_business_line_id`. Requests without a valid API key never reach the handler. All responses under `/api/external/` (successes and errors) include `Cache-Control: no-store`.

Errors use RFC 9457 `application/problem+json` with required `type`, `title`, `status`, `detail`, `instance` (request path without query), `code`, and `request_id`, plus optional `errors[]` items (`code`, `detail`, optional `pointer`/`parameter`/`header`). Problem `type` is `<BASE_URL>/problems/<code>`; stable codes are `unauthorized`, `insufficient_scope`, `not_found`, `invalid_request`, `internal_error`, `archived`, `conflict`, `email_taken`, `tax_id_taken`, and the `422 invalid_*` family (`invalid_name`, `invalid_email`, `invalid_tax_id`, `invalid_country_code`, `invalid_kind`, `invalid_business_line_id`). A malformed customer id returns `400 invalid_request`, missing or invalid credentials `401`, missing scope `403`, an unknown or out-of-scope customer `404`, unexpected failures `500 internal_error`, duplicate `email`/`tax_id` on create or update `409 email_taken`/`tax_id_taken`, updating an archived customer `409 archived`, a stale `expected_updated_at` `409 conflict`, and invalid create/update fields `422 invalid_*`; malformed JSON and missing required create fields (kind, details, `business_line_id`, `company.legal_name`, `individual.first_name`/`last_name`) return `400 invalid_request` with `errors[]`. Unknown request body fields are ignored. Path-aware tenant resolution, panic recovery, and unmatched routes also return `application/problem+json` for `/api/external` paths with the same `request_id`; office, join, and docs errors keep their existing formats.

Request IDs come from the incoming `X-Request-ID` header only when it is non-empty, at most 128 characters, and matches `[A-Za-z0-9._-]`; otherwise the server generates a UUIDv7. The value is always returned in the `X-Request-ID` response header and in problem `request_id` fields, and a request-scoped `slog` logger carries `request_id`. Do not truncate or UUID-validate incoming ids: nginx ids are 32 hex characters. Configure nginx to overwrite the client header with its own id:

```nginx
proxy_set_header X-Request-ID $request_id;
```

### OpenAPI and API docs

The canonical OpenAPI 3.0.3 contract is the single bundled file `api/openapi/v1/openapi.yaml` (embedded into the binary and validated with `kin-openapi` at startup; the derived JSON is cached in memory). The same docs and spec routes are served on both the tenant host (interactive Swagger UI) and the platform host (read-only, `supportedSubmitMethods: []`):

- `GET /openapi` redirects to `/openapi/docs`
- `GET /openapi/docs` serves the Swagger UI page (tenant hosts require an active tenant; no session, CSRF, API key, or CORS is involved)
- `GET /openapi/docs/assets/*` serves the vendored UI files and `docs.js`
- `GET /openapi/v1/openapi.yaml` returns the canonical YAML
- `GET /openapi/v1/openapi.json` returns the derived JSON

On tenant hosts the docs page rewrites `servers` to the current origin plus `/api/external/v1` so Try it out targets the current tenant, and shows a warning that Try it out uses real `ps_live_*` keys (use dedicated keys: `customers:read` for reads, `customers:write` for creating or updating customers, with a short expiry; `ps_test_*` sandbox keys are not implemented yet). On the platform host the `servers` template (`https://{tenant}.{domain}/api/external/v1`, defaults `acme`/`platform.example`) is shown as-is. Swagger UI is served from the pinned `swagger-ui-dist` 5.36.0 assets vendored in `internal/web/openapiassets/` (including `LICENSE`/`NOTICE`); no CDN or external requests are used, and `persistAuthorization: false` with `validatorUrl: null` disables authorization persistence and external schema validation. The HTML page sets a strict Content-Security-Policy (inline script is not used; configuration is passed via `data-*` attributes to `docs.js`), `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer`, and `Cache-Control: no-cache`. Spec responses use `Cache-Control: public, max-age=300` and are validated/embedded without ETag or 304 handling. In development the Vite server proxies `/openapi` to the Go server, so docs work under `http://acme.localhost/openapi/docs`. Lint the contract with `npx --yes @redocly/cli@2.99.0 lint --config .redocly.yaml api/openapi/v1/openapi.yaml`.

## License

[MIT](LICENSE)
