#!/usr/bin/env bash
# Copia os backups diários do SQLite para fora da VPS com rclone.
# Cron do host (depois do backup das 03:00):
#   30 3 * * * /srv/piffer-financas/deploy/backup-offsite.sh >> /var/log/financas-backup.log 2>&1
# Pré-requisito: "rclone config" com um remoto (ex.: Google Drive) e a variável
# FIN_RCLONE_DESTINO, ex.: gdrive:piffer-financas/backup
set -euo pipefail

DIR="${FIN_BACKUP_HOST_DIR:-/srv/piffer-financas/backup}"
DESTINO="${FIN_RCLONE_DESTINO:?defina FIN_RCLONE_DESTINO, ex.: gdrive:piffer-financas/backup}"
MANTER_DIAS="${FIN_RCLONE_MANTER_DIAS:-60}"

ultimo="$(ls -1t "$DIR"/financas-*.db 2>/dev/null | head -n1 || true)"
if [[ -z "$ultimo" ]]; then
  echo "$(date -Is) nenhum backup em $DIR" >&2
  exit 1
fi
# Falha se o backup mais recente tiver mais de 26 h (o da API não rodou).
if [[ -n "$(find "$ultimo" -mmin +1560)" ]]; then
  echo "$(date -Is) backup mais recente está velho: $ultimo" >&2
  exit 1
fi

rclone copy "$DIR" "$DESTINO" --include 'financas-*.db' --max-age 48h
rclone delete "$DESTINO" --include 'financas-*.db' --min-age "${MANTER_DIAS}d"
echo "$(date -Is) ok: $(basename "$ultimo") -> $DESTINO"
