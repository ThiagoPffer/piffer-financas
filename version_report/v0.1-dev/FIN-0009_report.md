# FIN-0009 — Deploy e restrição de acesso

## Feito
- Deploy: `docker-compose.yml` publica a API só em `127.0.0.1:8081`, com volumes `pki/` e `backup/` no host; `deploy/nginx/financas.conf` com HTTPS, `ssl_verify_client on`, CRL e `client_max_body_size 20m`; passo a passo em `deploy/README.md`.
- mTLS por dispositivo (`api pki`):
  - `init` cria a CA (ECDSA P-256, 10 anos) e a CRL; `emitir` gera o `.p12` com senha aleatória (2 anos); `listar`; `revogar` regera a CRL.
  - Dispositivos registrados no banco (migration `0008_deploy`).
  - API exige `X-Client-Verify: SUCCESS` do nginx (`FIN_EXIGIR_MTLS`) e recusa serial revogado mesmo antes do reload do nginx. `/api/health` fica livre para o healthcheck.
- Backup diário: `VACUUM INTO` às 03:00 (Brasília), mantém 14 cópias, registra cada execução; roda ao iniciar se o último tem mais de 24 h. Rotas de status, execução manual e download.
- Fora da VPS: `deploy/backup-offsite.sh` (rclone, cron do host) e botão "Baixar cópia do banco" no cliente.
- Cliente: "Último backup" no card Servidor de Configurações.

## Decisões
- O nginx valida o certificado; a API confere de novo pelos cabeçalhos. Processos locais da VPS conseguem forjar o cabeçalho na porta 127.0.0.1, por isso o login continua obrigatório.
- CRL com validade de 5 anos (o nginx recusa CRL vencida) e regerada a cada revogação.
- [Suposição] Subdomínio `financas.thpiffer.cloud` e nginx instalado no host (não em container). Se o nginx global for container, trocar `127.0.0.1:8081` por uma rede Docker compartilhada.
- [Suposição] Destino off-site via rclone (ex.: Google Drive), a configurar na VPS.

## Verificação
- Testes Go: CA, emissão (cadeia e `.p12` legível pelo cliente), revogação e CRL assinada; backup, retenção e cópia legível; middleware mTLS; comandos `api pki`.
- nginx 1.24 local com a configuração do repositório: sem certificado = 400; com certificado = API responde; cabeçalho forjado sem certificado = 400; revogado antes do reload = 403 da API; depois do reload = 400 no handshake.
