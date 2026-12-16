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

### Contas e saldos

Valores sempre em centavos inteiros, na moeda da conta. Datas `AAAA-MM-DD`.

- `GET/POST /api/contas`, `GET/PATCH/DELETE /api/contas/{id}` (excluir só sem histórico; senão `PATCH {"arquivada":true}`)
- `GET /api/contas/{id}/saldos?limit&offset`, `GET /api/contas/{id}/serie?meses=N` (0 = desde o primeiro registro)
- `POST /api/saldos` `{"data","saldos":[{"conta_id","valor"}]}` (substitui o registro do mesmo dia), `PATCH/DELETE /api/saldos/{id}`
- `GET /api/patrimonio`: totais atuais, do fim do mês anterior e série de 12 meses
- `GET /api/cotacoes/usd`: PTAX de venda do BCB (cache diário; usa a última disponível em fim de semana/feriado)

Totais como na planilha: líquido = corrente + investimento em BRL; não-líquido à parte; dólar à parte (convertido pela PTAX só para exibição); contas com `soma_total=false` ficam fora.

### Lançamentos e fluxo

- `POST /api/lancamentos`, `GET/PUT/DELETE /api/lancamentos/{id}` — `{"descricao","valor","data","competencia","conta_id"}`; valor positivo = entrada, negativo = saída; competência (`AAAA-MM`) padrão = mês da data.
- `GET /api/fluxo/{ano}/{mes}`: lançamentos, entradas, saídas, TOTAL, ACUMULADO NO ANO e bloco VA/VR (GASTOS, TOTAL, SALDO acumulado).
- `GET /api/fluxo/{ano}`: grade da planilha (linha por descrição × 12 meses); `GET /api/fluxo/{ano}/xlsx` exporta.
- Lançamentos em conta de benefício ficam fora do TOTAL do mês.

### Cartões e faturas

- `GET/POST /api/cartoes`, `PUT/DELETE /api/cartoes/{id}` — `{"nome","dia_fechamento","dia_vencimento","conta_id"}`; cartão com compras só pode ser arquivado.
- `POST /api/compras`, `GET/PUT/DELETE /api/compras/{id}` — `{"cartao_id","descricao","data","valor_total","parcelas"}`; valor negativo = compra, positivo = estorno. `POST /api/compras/simulacao` mostra as parcelas sem gravar.
- `GET /api/cartoes/{id}/faturas/{AAAA-MM}`: itens, total e parcelas comprometidas nos 6 meses seguintes. `GET /api/faturas/{AAAA-MM}`: resumo de todos os cartões.
- Competência da fatura = mês do vencimento. Compra até o dia do fechamento entra na fatura que fecha naquele mês; centavos do arredondamento vão para a 1ª parcela.
- O total de cada fatura aparece no fluxo como a linha calculada "Fatura {cartão}" (origem `fatura`), na data do vencimento.

### Recorrências

- `GET/POST /api/recorrencias`, `GET/PUT/DELETE /api/recorrencias/{id}` — `{"descricao","valor","conta_id","dia","variavel","inicio","fim"}`; na edição, `a_partir_de` (AAAA-MM, não antes do mês atual) define desde quando a mudança vale.
- `POST /api/recorrencias/{id}/pausar`, `/reativar`, `/encerrar` (`{"fim"}` opcional, padrão mês atual). `GET /api/recorrencias/proximas?limite=5`.
- Os meses são gerados como lançamentos (origem `recorrencia`) até dezembro do ano seguinte. Lançamento editado à mão fica `ajustado` e não é sobrescrito; excluído à mão não volta.
- `previsto` = lançamento de recorrência não ajustado ou fatura, com data futura (itálico cinza no cliente).

### Importação da planilha

- `POST /api/importacao/analise` — `{"arquivo": "<xlsx em base64>"}`: lê as abas Saldos e "Fluxo AAAA" e devolve a proposta (contas, cartões, como cada descrição vai entrar). Não grava nada.
- `POST /api/importacao` — mesmo arquivo mais as escolhas (`data_saldos`, `contas`, `cartoes`, `beneficio`, `descricoes`, `substituir`). Em `descricoes`, `dia` (1 a 31) define o dia do mês de uma recorrência; sem ele, vale o dia das datas "(dd/mm)" da planilha ou o dia 1. O resultado traz `recorrencias_criadas`, que o assistente usa para manter ou descartar em lote (reaplicando a importação com `substituir`). Grava tudo numa transação e confere o TOTAL de cada mês com a planilha. Reimportar exige `"substituir": true` (apaga só o que veio da importação anterior).
- `GET /api/importacao/historico` e `GET /api/importacao/historico/{id}` — importações já feitas (pelo assistente ou pela sincronização), com contadores, divergências e avisos.
- Linhas "Fatura X" que apontam para o TOTAL do detalhamento viram a linha calculada do cartão (cartão desconsiderado: vira lançamento comum); linhas totalizadoras (TOTAL, SALDO, DIFERENÇA, fórmulas de soma e o que vem depois do TOTAL) são ignoradas; itens "Descrição n/N" viram compras parceladas; descrições presentes nos últimos 3+ meses seguidos são sugeridas como recorrência.
- `api conferir -arquivo planilha.xlsx` (ou `-planilha <link>` com `FIN_GOOGLE_CREDENCIAIS`): importa num banco temporário, com as escolhas propostas, e lista as divergências de TOTAL por ano. Não toca no banco da API.
- Linha "Fatura X" digitada à mão (sem fórmula) com o mesmo valor do TOTAL do detalhamento é tratada como a linha da fatura. Linhas totalizadoras dentro do `SUM` do TOTAL (ex.: "Acumulado" do ano anterior) são descontadas na conferência.
- Corpo de até 16 MB (no nginx, `client_max_body_size` precisa comportar isso).

### Backup e certificados

- `GET /api/backup`: último backup e cópias guardadas; `POST /api/backup` roda agora; `GET /api/backup/arquivo[?nome=]` baixa uma cópia (padrão: a mais recente).
- `api pki init|emitir|listar|revogar|crl`: CA dos dispositivos, `.p12` por dispositivo e CRL para o nginx. A API também recusa seriais revogados (cabeçalho `X-Client-Serial` do nginx).

### Docker e deploy

```bash
docker compose up -d --build
```

A porta só é publicada em `127.0.0.1:8081`; o acesso externo passa pelo nginx com mTLS. Passo a passo da VPS (nginx, certificados, backup off-site, restauração): [deploy/README.md](deploy/README.md).

## Cliente Windows (`client/`)

Wails v2 + Svelte 5 (TypeScript). O back Go do cliente faz as chamadas HTTPS com o certificado do dispositivo (mTLS); o front nunca fala direto com a rede.

```bash
go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.2
cd client
wails dev                                   # desenvolvimento (no Windows)
wails build -platform windows/amd64         # gera build/bin/piffer-financas.exe
```

O CI publica o `.exe` como artefato de cada build.

- Configuração em `%APPDATA%\piffer-financas\config.json` (endereço da API, nome do dispositivo, última tela).
- Certificado `.p12` copiado para `%APPDATA%\piffer-financas\dispositivo.p12`; a senha dele e o token ("manter conectado") ficam no Gerenciador de Credenciais do Windows.
- Primeiro uso: na tela de login, **Configurações** → informar o endereço da API e importar o `.p12`.
- Para testar contra a API local sem TLS, o endereço `http://localhost:8080` é aceito.
