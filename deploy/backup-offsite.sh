#!/usr/bin/env bash
# Copia os backups diários do SQLite para fora da VPS com rclone e confere a cópia.
# Cron do host (depois do backup das 03:00):
#   30 3 * * * FIN_RCLONE_DESTINO=gdrive:piffer-financas/backup /srv/piffer-financas/deploy/backup-offsite.sh >> /var/log/financas-backup.log 2>&1
# Pré-requisito: "rclone config" com um remoto (ex.: Google Drive) e a variável
# FIN_RCLONE_DESTINO, ex.: gdrive:piffer-financas/backup
#
# O resultado vai para $DIR/offsite-status.json, que a API lê e o cliente mostra em
# Configurações > Servidor. Com FIN_ALERTA_URL (ex.: https://ntfy.sh/<tópico-secreto>),
# uma falha também é enviada por POST para essa URL.
set -euo pipefail

DIR="${FIN_BACKUP_HOST_DIR:-/srv/piffer-financas/backup}"
DESTINO="${FIN_RCLONE_DESTINO:?defina FIN_RCLONE_DESTINO, ex.: gdrive:piffer-financas/backup}"
MANTER_DIAS="${FIN_RCLONE_MANTER_DIAS:-60}"
ALERTA="${FIN_ALERTA_URL:-}"
STATUS="$DIR/offsite-status.json"
ultimo=""

json() { python3 -c 'import json,sys; print(json.dumps(sys.argv[1]))' "$1" 2>/dev/null || printf '"%s"' "${1//\"/\'}"; }

# Mantém o último sucesso entre execuções (para o cliente saber há quanto tempo não há cópia).
ultimo_ok_anterior() {
  [[ -f "$STATUS" ]] || return 0
  grep -o '"ultimo_ok": *"[^"]*"' "$STATUS" | head -n1 | sed 's/.*: *"\(.*\)"/\1/' || true
}

gravar() { # ok erro
  local agora ok="$1" erro="${2:-}" ultimo_ok
  agora="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
  ultimo_ok="$(ultimo_ok_anterior)"
  [[ "$ok" == true ]] && ultimo_ok="$agora"
  {
    printf '{"quando":"%s","ok":%s,"arquivo":%s,"destino":%s' "$agora" "$ok" "$(json "$(basename "${ultimo:-}")")" "$(json "$DESTINO")"
    [[ -n "$erro" ]] && printf ',"erro":%s' "$(json "$erro")"
    [[ -n "$ultimo_ok" ]] && printf ',"ultimo_ok":"%s"' "$ultimo_ok"
    printf '}\n'
  } > "$STATUS.tmp" && chmod 644 "$STATUS.tmp" && mv "$STATUS.tmp" "$STATUS"
}

falhar() {
  local msg="$1"
  echo "$(date -Is) ERRO: $msg" >&2
  gravar false "$msg" || true
  if [[ -n "$ALERTA" ]]; then
    curl -fsS -m 20 -H "Title: piffer-financas: backup externo falhou" -d "$msg" "$ALERTA" >/dev/null || echo "$(date -Is) alerta não enviado" >&2
  fi
  exit 1
}
trap 'falhar "erro inesperado na linha $LINENO"' ERR

ultimo="$(ls -1t "$DIR"/financas-*.db 2>/dev/null | head -n1 || true)"
[[ -n "$ultimo" ]] || falhar "nenhum backup em $DIR"
# Falha se o backup mais recente tiver mais de 26 h (o da API não rodou).
[[ -z "$(find "$ultimo" -mmin +1560)" ]] || falhar "backup mais recente está velho: $(basename "$ultimo")"

rclone copy "$DIR" "$DESTINO" --include 'financas-*.db' --max-age 48h || falhar "rclone copy falhou para $DESTINO"
# Confere tamanho e hash do backup mais recente no destino (hash quando o remoto suporta).
rclone check "$DIR" "$DESTINO" --one-way --include "$(basename "$ultimo")" 2>/tmp/fin-rclone-check.log \
  || falhar "cópia externa não confere: $(tail -n1 /tmp/fin-rclone-check.log)"
rclone delete "$DESTINO" --include 'financas-*.db' --min-age "${MANTER_DIAS}d" || echo "$(date -Is) aviso: limpeza do destino falhou" >&2

gravar true
echo "$(date -Is) ok: $(basename "$ultimo") -> $DESTINO (conferido)"
