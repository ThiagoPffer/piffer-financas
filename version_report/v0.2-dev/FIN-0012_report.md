# FIN-0012 — Sincronização Google Sheets → sistema

A API lê a planilha do Google Sheets periodicamente e reaplica a importação quando ela muda. Por enquanto o sistema só lê a planilha e não escreve nela (decisão do Thiago em 2026-12-14).

## Como funciona
- **Acesso:** conta de serviço do Google com permissão só de leitura no Drive (`drive.readonly`). A planilha é compartilhada com o e-mail dela como Leitor. O JSON da conta fica na VPS e é apontado por `FIN_GOOGLE_CREDENCIAIS`. O cliente do Drive foi escrito em Go puro (JWT RS256), sem dependência nova.
- **Download:** a cada `FIN_SHEETS_INTERVALO` (padrão 15 min), a API compara a versão da planilha no Drive com a última aplicada. Só exporta o .xlsx quando ela mudou.
- **Aplicação:**
  - A exportação passa pelo mesmo leitor da FIN-0011 e entra com as escolhas salvas na última importação feita pelo assistente (cartões, contas, o que não importar).
  - Lançamentos, compras e recorrências importados são substituídos. O que foi lançado à mão fica.
  - O saldo atual entra na data do dia.
- **Registro:** cada execução fica em `sincronizacao`. As verificações sem mudança não acumulam: fica só a mais recente.

## API
- `GET /api/sincronizacao`: disponibilidade, e-mail da conta de serviço, intervalo, configuração, última verificação e última mudança aplicada.
- `PUT /api/sincronizacao` `{"planilha": "<link ou id>", "ativa": true}`.
- `POST /api/sincronizacao/executar`: sincroniza na hora, mesmo sem mudança na planilha.
- `POST /api/importacao` passa a salvar as escolhas para a sincronização.

## Cliente
- Configurações tem um card "Google Sheets" com:
  - link da planilha e chave de sincronização automática;
  - botão "Sincronizar agora";
  - e-mail com que a planilha deve ser compartilhada;
  - situação da última verificação e da última mudança aplicada.

## Deploy
- `docker-compose.yml` monta `./segredos` como somente leitura e repassa `FIN_GOOGLE_CREDENCIAIS` e `FIN_SHEETS_INTERVALO`.
- `/segredos/` está no `.gitignore`.
- O passo a passo do Google Cloud está em `deploy/README.md`, seção 5.

## Limitações
- Uma edição feita no sistema num lançamento importado se perde na sincronização seguinte. A escrita no Sheets está em "Melhorias futuras".
- Não foi testada contra o Google de verdade, porque não há conta de serviço neste ambiente. Os testes usam um servidor falso que imita o token e o Drive.

## Verificação
- Testes Go:
  - cliente do Drive: assinatura do JWT, reaproveitamento e renovação do token, export, 404/403 como "sem acesso", link ou id da planilha;
  - serviço: sem credenciais, sem planilha, sem escolhas, primeira sincronização, versão igual sem download, mudança substituindo importados e mantendo os manuais, erro registrado;
  - HTTP.
- `svelte-check` sem erros. Card conferido na tela.
