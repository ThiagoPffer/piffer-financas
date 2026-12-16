# FIN-0014 — Implantação e validação em uso real

A subida na VPS e o teste no Windows dependem do Thiago (acesso à VPS e ao PC). Esta implementação entrega as ferramentas e o roteiro, e a conferência da planilha real, que foi possível daqui.

## Conferência da planilha real
- Planilha "Finanças (cloud)" exportada do Google Sheets em 2026-12-16: 6 abas, 2023-08 a 2027-12, 53 meses com TOTAL.
- Antes: 4 divergências, todas de leitura:
  - 2024-01 (R$ 4.273,00): linha "Acumulado" (saldo de 2023 levado para janeiro) dentro do `SUM` do TOTAL. O sistema já ignorava a linha; a conferência agora desconta do TOTAL da planilha as linhas totalizadoras que a fórmula do TOTAL inclui, com aviso.
  - 2024-06 a 08 (R$ 39,95): "Fatura Itaú CLICK" digitada à mão, sem fórmula, contada duas vezes (lançamento + fatura calculada). Agora a linha "Fatura X" com o mesmo nome e valor do TOTAL do detalhamento é tratada como a linha da fatura.
- Depois: **0 divergências** nos 53 meses.
- Diferença esperada: o ACUMULADO de 2024 no sistema não inclui o acumulado de 2023 (regra: totais calculados pelo sistema).

## Ferramentas
- `api conferir -arquivo x.xlsx`: importa num banco temporário com as escolhas propostas e lista divergências por ano. Sai com erro se houver divergência.
- `api conferir -planilha <link>`: o mesmo, baixando pelo Google com `FIN_GOOGLE_CREDENCIAIS` (testa conta de serviço, Drive API e compartilhamento, que nunca foram testados contra o Google real).
- `importacao.EscolhasPadrao`: aceita a proposta da análise como está.

## Documentação
- `FIN_GOOGLE_CREDENCIAIS` descrito como caminho do JSON (não o conteúdo) no README de deploy e no código; Drive API como pré-requisito.
- Roteiro de validação em `deploy/README.md` (seção 6): VPS, Windows (`.p12`, Gerenciador de Credenciais) e importação.

## Pendente com o Thiago
- Executar o roteiro da seção 6 na VPS e no PC.
- Rodar `api conferir -planilha` com a conta de serviço real.
