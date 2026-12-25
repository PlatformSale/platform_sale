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

## Development

The project is developed inside a Dev Container that bundles Go, PostgreSQL and the job queue for isolation.

1. Open this directory in VS Code.
2. Run **"Reopen in Container"**.
3. The container sets up `DB_HOST`/`DB_PORT`/`DB_USER`/`DB_PASSWORD`/`DB_NAME` for PostgreSQL automatically.

### Commands

Run from the Dev Container:

- Apply migrations: `go run ./cmd/migrate` (applies both application and River migrations)
- Roll back the last migration: `go run ./cmd/rollback` (use `-steps N` to roll back more)
- Start the HTTP server and River worker: `go run ./cmd/server`
- Regenerate database code after changing SQL: `go tool sqlc generate`
- Run tests: `go test ./...` (PostgreSQL integration tests use `DB_*` and are skipped when `DB_HOST` is unset)
- Run linter: `golangci-lint run ./...`

Configuration is read from environment variables: `DB_HOST`, `DB_PORT` (default `5432`), `DB_USER`, `DB_PASSWORD`, `DB_NAME`, `DB_SSLMODE` (default `disable`), `DB_LOG_QUERIES` (default `false`; set to `true` to log SQL queries with arguments, intended for local development). When stderr is a terminal, server logs are colorized and multiline values such as SQL are printed as indented blocks; set `NO_COLOR=1` to disable colors.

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

## License

[MIT](LICENSE)
