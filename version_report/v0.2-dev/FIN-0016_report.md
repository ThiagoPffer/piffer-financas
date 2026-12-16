# FIN-0016 — Deploy automatizado

## Imagem no GHCR
- Workflow `imagem`: a cada push na master (em `api/`) e a cada tag `v*`, roda os testes e publica `ghcr.io/thiagopffer/piffer-financas-api` com as tags `latest`, `sha-xxxxxxx` e `vX.Y`. A versão (`git describe`) vai para o `/api/health`.
- `docker-compose.yml` usa a imagem (`FIN_TAG`, padrão `latest`) e mantém o `build` para gerar localmente.
- `deploy/atualizar.sh`: `git pull`, `docker compose pull`, `up -d`, espera o health e mostra a versão antes e depois. `FIN_TAG=v0.x` fixa uma versão ou volta para uma anterior.
- O pacote nasce privado no GHCR: deixar público ou `docker login ghcr.io` na VPS com token `read:packages` (no `deploy/README.md`).

## Cópia externa do backup
- `deploy/backup-offsite.sh` confere a cópia (`rclone check` do backup mais recente) e grava `backup/offsite-status.json` em toda execução, também nas falhas (o último sucesso é mantido).
- Alerta: a API expõe o status em `GET /api/backup` (`externo`, com `atrasado` após 36 h sem cópia conferida) e o cliente destaca em Configurações > Servidor. `FIN_ALERTA_URL` (opcional, ex.: ntfy) recebe um POST em cada falha.
- Script testado com um rclone falso: sucesso, falha no check e diretório sem backup.

## Não validado daqui
- A publicação no GHCR só roda depois do merge na master (o workflow não roda em PR para não publicar imagem de branch).
- `atualizar.sh` e o cron dependem da VPS.

Captura (back simulado): `screenshots/fin-0016-backup-externo.png`.
