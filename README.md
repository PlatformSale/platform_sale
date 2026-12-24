# PlatformSale

Open-source multi-tenant ERP


## Stack

- **Language:** Go 1.27
- **HTTP:** Gin
- **Database:** PostgreSQL 19
- **Background jobs:** river (Postgres-backed job queue)

## Development

The project is developed inside a Dev Container that bundles Go, PostgreSQL and the job queue for isolation.

1. Open this directory in VS Code.
2. Run **"Reopen in Container"**.
3. The container sets up `DB_HOST`/`DB_PORT`/`DB_USER`/`DB_PASSWORD`/`DB_NAME` for PostgreSQL automatically.

### Project structure

```
cmd/            entrypoints (api server, worker, ...)
internal/       application code (not importable from outside)
```

## License

[MIT](LICENSE)
