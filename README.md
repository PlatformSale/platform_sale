# PlatformSale

Open-source multi-tenant ERP


## Stack

- **Language:** Go 1.27
- **HTTP:** Gin
- **Database:** PostgreSQL 19
- **Database access:** pgx/v5 + sqlc
- **Migrations:** golang-migrate (SQL files embedded into the binary)
- **Background jobs:** river (Postgres-backed job queue)

## Development

The project is developed inside a Dev Container that bundles Go, PostgreSQL and the job queue for isolation.

1. Open this directory in VS Code.
2. Run **"Reopen in Container"**.
3. The container sets up `DB_HOST`/`DB_PORT`/`DB_USER`/`DB_PASSWORD`/`DB_NAME` for PostgreSQL automatically.

### Commands

Run from the Dev Container:

- Apply migrations: `go run ./cmd/migrate`
- Roll back the last migration: `go run ./cmd/rollback` (use `-steps N` to roll back more)
- Regenerate database code after changing SQL: `go tool sqlc generate`
- Run tests: `go test ./...` (PostgreSQL integration tests use `DB_*` and are skipped when `DB_HOST` is unset)
- Run linter: `golangci-lint run ./...`

Configuration is read from environment variables: `DB_HOST`, `DB_PORT` (default `5432`), `DB_USER`, `DB_PASSWORD`, `DB_NAME`, `DB_SSLMODE` (default `disable`).

## License

[MIT](LICENSE)
