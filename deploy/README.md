# Deploy na VPS

API em Docker atrás do nginx global da VPS. O nginx termina o HTTPS e exige o certificado do dispositivo (mTLS); a API só escuta em `127.0.0.1:8081` e confere de novo o certificado (cabeçalhos do nginx) e o login.

## 1. Primeira instalação

```bash
sudo git clone https://github.com/ThiagoPffer/piffer-financas.git /srv/piffer-financas
cd /srv/piffer-financas
sudo mkdir -p pki backup
sudo chown 65532:65532 pki backup        # usuário nonroot do container
sudo chmod 755 pki                       # o nginx lê ca.crt e crl.pem daqui
VERSION=$(git describe --tags --always) sudo -E docker compose up -d --build
sudo docker compose exec api api set-password -login thiago   # pede a senha (mín. 10 caracteres)
sudo docker compose exec api api pki init                     # cria a CA dos dispositivos
```

## 2. nginx

1. Crie o DNS `financas.thpiffer.cloud` apontando para a VPS (ou ajuste o nome no arquivo).
2. Copie `deploy/nginx/financas.conf` para `/etc/nginx/sites-available/`, ligue em `sites-enabled` e ajuste `server_name` e o certificado HTTPS (`sudo certbot certonly --nginx -d financas.thpiffer.cloud`).
3. `sudo nginx -t && sudo nginx -s reload`.

Sem certificado de dispositivo, o nginx responde 400 antes de chegar na API.

## 3. Certificados por dispositivo

```bash
sudo docker compose exec api api pki emitir -nome notebook-thiago   # mostra o caminho do .p12 e a senha (uma vez)
sudo docker compose exec api api pki listar
sudo docker compose exec api api pki revogar -nome notebook-thiago  # a API recusa na hora
sudo nginx -s reload                                                 # o nginx passa a recusar no handshake
```

O `.p12` fica em `/srv/piffer-financas/pki/emitidos/`. Leve-o ao dispositivo (pendrive, scp) e importe em **Configurações > Este dispositivo**, com a senha mostrada na emissão. Apague o `.p12` da VPS depois de instalar.

`ca.key` nunca sai da VPS. Faça cópia dela junto com o backup off-site: sem ela, é preciso emitir todos os certificados de novo.

## 4. Backup

- A API grava uma cópia do banco (`VACUUM INTO`) todo dia às `FIN_BACKUP_HORA` (padrão 03:00, horário de Brasília) em `/srv/piffer-financas/backup`, mantendo `FIN_BACKUP_MANTER` cópias (padrão 14). Se o último backup tem mais de 24 h ao iniciar, roda um minuto depois.
- Fora da VPS: configure o `rclone` no host (`rclone config`) e o cron:
  ```
  30 3 * * * FIN_RCLONE_DESTINO=gdrive:piffer-financas/backup /srv/piffer-financas/deploy/backup-offsite.sh >> /var/log/financas-backup.log 2>&1
  ```
- No cliente, **Configurações > Servidor** mostra o último backup e tem **Baixar cópia do banco** (salva no PC).
- Restaurar: pare a API, copie o arquivo do backup para o volume como `financas.db` e suba de novo:
  ```bash
  sudo docker compose stop api
  sudo docker compose cp -a backup/financas-AAAAMMDD-HHMMSS.db api:/data/financas.db
  sudo docker compose start api
  ```

## 5. Sincronização com o Google Sheets

A API lê a planilha "Finanças (cloud)" a cada `FIN_SHEETS_INTERVALO` (padrão 15 min) e reaplica a importação quando ela muda. Por enquanto, o sistema só lê a planilha e não escreve nada nela.

1. No [Google Cloud Console](https://console.cloud.google.com/), crie um projeto (ou use um existente) e ative a **Google Drive API**.
2. Em *IAM e administrador > Contas de serviço*, crie uma conta de serviço sem papéis. Depois, em *Chaves > Adicionar chave > JSON*, baixe o arquivo.
3. Na VPS:
   ```bash
   sudo mkdir -p /srv/piffer-financas/segredos
   sudo mv ~/conta-servico.json /srv/piffer-financas/segredos/google.json
   sudo chmod 644 /srv/piffer-financas/segredos/google.json   # o container roda como nonroot
   # o valor é o CAMINHO do arquivo dentro do container (./segredos é montado em /segredos), não o conteúdo do JSON
   echo 'FIN_GOOGLE_CREDENCIAIS=/segredos/google.json' | sudo tee -a /srv/piffer-financas/.env
   VERSION=$(git describe --tags --always) sudo -E docker compose up -d
   ```
4. A **Google Drive API** precisa estar ativa no projeto da conta de serviço (sem ela, o Drive responde 403 `accessNotConfigured`).
5. No Google Sheets, compartilhe a planilha com o e-mail da conta de serviço (`...@...iam.gserviceaccount.com`) como **Leitor**.
6. Teste o acesso antes de ligar a sincronização (não grava nada no banco da API):
   ```bash
   sudo docker compose exec api api conferir -planilha 'https://docs.google.com/spreadsheets/d/<id>/edit'
   ```
   Mostra a conta de serviço, o nome e a versão da planilha, e confere o TOTAL de todos os meses numa importação de teste.
7. No cliente, faça a primeira importação pelo assistente. As escolhas feitas ali (cartões, contas, o que não importar) passam a valer em cada sincronização.
8. Em Configurações > Google Sheets, cole o link da planilha, ligue a sincronização e use "Sincronizar agora" para testar.

A cada mudança na planilha, os lançamentos, compras e recorrências **importados** são substituídos. O que foi lançado à mão no sistema não muda, mas uma edição feita no sistema num lançamento importado se perde na sincronização seguinte.

## 6. Validação em uso real (FIN-0014)

Roteiro para a primeira subida. Marque cada item ao concluir.

**VPS**
- [ ] `curl -s http://127.0.0.1:8081/api/health` responde `ok` e a versão esperada.
- [ ] `curl -sk https://financas.thpiffer.cloud/api/health` **sem** certificado: o nginx recusa (400).
- [ ] `api pki emitir -nome pc-thiago` gera o `.p12`; copiar para o PC e apagar da VPS.
- [ ] `client_max_body_size` do nginx comporta 16 MB (importação do `.xlsx`).

**Windows**
- [ ] Baixar o `.exe` do artefato do CI (workflow `client`) e abrir sem instalar nada além dele.
- [ ] Configurações > Este dispositivo: importar o `.p12` com a senha; o status do servidor fica verde.
- [ ] A senha do `.p12` e o token aparecem no Gerenciador de Credenciais (Credenciais do Windows, `piffer-financas`).
- [ ] Fechar e abrir o app: entra sem pedir o `.p12` de novo ("manter conectado").

**Importação**
- [ ] Antes de importar no sistema, conferir a planilha: `api conferir -arquivo planilha.xlsx` (ou `-planilha <link>`). O esperado é `divergentes: 0`.
- [ ] Importar pelo assistente e conferir que o resultado também mostra 0 divergências.

Conferência da planilha real feita em 2026-12-16 (export do Google Sheets): 53 meses de 2023-08 a 2027-12, **0 divergências** depois das correções da FIN-0014. Diferença esperada: o ACUMULADO de 2024 no sistema não soma o "Acumulado" de 2023 que a planilha leva para janeiro (o sistema calcula o acumulado de cada ano).

## 7. Atualizar

```bash
cd /srv/piffer-financas && sudo git pull
VERSION=$(git describe --tags --always) sudo -E docker compose up -d --build
```

As migrations rodam sozinhas ao iniciar.

## Variáveis

| Variável | Padrão | Uso |
|---|---|---|
| `FIN_EXIGIR_MTLS` | `false` (compose: `true`) | Recusa requisições sem `X-Client-Verify: SUCCESS` do nginx (exceto `/api/health`). |
| `FIN_BACKUP_DIR` | vazio (imagem: `/backup`) | Onde ficam as cópias; vazio desativa. |
| `FIN_BACKUP_HORA` | `03:00` | Horário diário (Brasília). |
| `FIN_BACKUP_MANTER` | `14` | Quantas cópias guardar. |
| `FIN_PKI_DIR` | `./pki` (imagem: `/pki`) | CA, CRL e `.p12` emitidos. |
| `FIN_GOOGLE_CREDENCIAIS` | vazio | **Caminho** do arquivo JSON da conta de serviço do Google, como o container o vê (ex.: `/segredos/google.json`), não o conteúdo do JSON. Vazio desativa a sincronização. |
| `FIN_SHEETS_INTERVALO` | `15m` | De quanto em quanto tempo verificar a planilha (mínimo `1m`). |
| `FIN_PORTA` (compose) | `8081` | Porta em 127.0.0.1 usada pelo nginx. |
