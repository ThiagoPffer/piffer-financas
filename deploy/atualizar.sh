#!/usr/bin/env bash
# Atualiza a API na VPS com a imagem publicada pelo CI.
#   sudo /srv/piffer-financas/deploy/atualizar.sh            # última da master (latest)
#   sudo FIN_TAG=v0.2 /srv/piffer-financas/deploy/atualizar.sh  # versão específica (ou voltar para uma anterior)
# FIN_TAG também pode ficar fixo no .env do projeto.
set -euo pipefail

cd "${FIN_PROJETO:-/srv/piffer-financas}"
PORTA="${FIN_PORTA:-8081}"

versao() { curl -fsS -m 5 "http://127.0.0.1:$PORTA/api/health" 2>/dev/null | sed -n 's/.*"version":"\([^"]*\)".*/\1/p'; }

antes="$(versao || true)"
echo "Versão atual: ${antes:-fora do ar}"

git pull --ff-only            # compose, nginx e scripts
docker compose pull api       # imagem do GHCR
docker compose up -d api

echo -n "Aguardando a API"
for _ in $(seq 1 30); do
  if depois="$(versao)" && [[ -n "$depois" ]]; then
    echo; echo "Atualizada: ${antes:-?} -> $depois"
    docker image prune -f --filter "label=org.opencontainers.image.source" >/dev/null || true
    exit 0
  fi
  echo -n "."; sleep 2
done
echo
echo "A API não respondeu em 60 s. Logs:" >&2
docker compose logs --tail 50 api >&2
echo "Para voltar: sudo FIN_TAG=<versão anterior> $0" >&2
exit 1
