# FIN-0001 — Estrutura base

## Feito
- Módulo Go em `api/` (Go 1.26), servidor `net/http` com roteamento nativo, log JSON (`slog`), recuperação de panic e desligamento gracioso.
- SQLite via `modernc.org/sqlite` (Go puro, sem CGO): WAL, `foreign_keys` ligado, `busy_timeout`, 1 conexão.
- Migrations SQL embutidas no binário (`internal/db/migrations`), aplicadas em ordem na subida e registradas em `schema_migrations`. Primeira: `app_config` (chave/valor).
- `GET /api/health` (verifica o banco) e formato padrão de erro `{error, message}`.
- Configuração por ambiente: `FIN_ADDR`, `FIN_DB_PATH`, `FIN_LOG_LEVEL`.
- Dockerfile multi-stage (imagem final distroless, usuário não-root, volume `/data`, healthcheck via `api -healthcheck`) e `docker-compose.yml` sem publicar porta.
- CI no GitHub Actions: vet, testes e build da imagem.
- Removida do summary a seção "Pontos a conferir na planilha real" (defeitos da cópia modelo).

## Verificação
- Testes: migrations idempotentes, health e 404.
- Binário rodando na imagem distroless: health 200 e healthcheck OK. O build completo do Dockerfile não rodou no ambiente de desenvolvimento (sem acesso de rede no build); fica coberto pelo CI.
