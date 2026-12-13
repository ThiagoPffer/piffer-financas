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

### Usuário e login

Usuário único. Para criar ou trocar a senha (encerra todas as sessões):

```bash
go run ./cmd/api set-password -login thiago                       # local
docker compose run --rm api set-password -login thiago            # no container
```

- `POST /api/auth/login` `{"login","senha","dispositivo"}` → `{"token","expira_em"}`
- Demais rotas (exceto `/api/health`): header `Authorization: Bearer <token>`.
- `POST /api/auth/logout`, `POST /api/auth/logout-all`, `GET /api/auth/me`.
- `POST /api/auth/senha` `{"senha_atual","senha_nova"}`: troca a senha e encerra as outras sessões.
- Sessão expira após 7 dias sem uso. Senha errada → 401 com `tentativas_restantes`; 5 falhas seguidas em 15 min bloqueiam por 15 min (429 com `Retry-After` e `bloqueado_ate`).

### Docker

```bash
docker compose up -d --build
```

A porta não é publicada no host; o acesso externo passa pelo nginx (FIN-0009).
