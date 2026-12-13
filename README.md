# piffer-financas

Sistema de finanças pessoais. Roadmap e relatórios em `version_report/`.

## API (`api/`)

Go + SQLite (driver `modernc.org/sqlite`, sem CGO).

```bash
cd api
go test ./...
go run ./cmd/api            # escuta em :8080, banco em ./data/financas.db
curl localhost:8080/api/health
```

Variáveis: `FIN_ADDR` (padrão `:8080`), `FIN_DB_PATH` (padrão `./data/financas.db`), `FIN_LOG_LEVEL` (`debug|info|warn|error`).

Migrations: arquivos `api/internal/db/migrations/NNNN_nome.sql`, aplicados em ordem na subida e registrados em `schema_migrations`. Nunca editar uma migration já aplicada; criar outra.

### Docker

```bash
docker compose up -d --build
```

A porta não é publicada no host; o acesso externo passa pelo nginx (FIN-0009).
