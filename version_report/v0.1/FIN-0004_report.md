# FIN-0004 — Contas e saldos

## Feito
- Migration `0003_contas`: `conta` (corrente, investimento, não-líquido, benefício; BRL/USD; soma no total; arquivamento), `saldo` (um registro por conta e data, origem manual/importado) e `cotacao`.
- API: CRUD de contas, histórico de saldos com variação, registro em lote, série mensal por conta, `/api/patrimonio` (totais atual e do mês anterior + série de 12 meses) e `/api/cotacoes/usd`.
- PTAX de venda do BCB (serviço Olinda) com cache no banco, no máximo uma consulta por hora; sem cotação do dia usa a última.
- Cliente:
  - Início: total líquido, variação no mês, não-líquido, dólar convertido, aviso de saldos desatualizados (7 dias) e gráfico de 12 meses.
  - Contas e saldos: grupos Líquido / Não-líquido / Moeda estrangeira e benefícios, nova conta, contas arquivadas.
  - Registrar saldos (modal): todas as contas numa data, diferença e totais ao vivo, campo em branco mantém o anterior.
  - Histórico da conta: saldo atual, variação no mês e em 12 meses, gráfico (3m/12m/ano/tudo), editar/excluir registros, editar/arquivar/excluir conta.
  - Configurações: card de cotação do dólar.

## Decisões
- Conta em dólar fica fora do total líquido (como na planilha, que mostra o dólar à parte).
- Benefício (VA/VR) não entra no Registrar saldos: o saldo virá do fluxo na FIN-0007.
- Excluir conta só sem histórico; com histórico, arquivar. Conta arquivada sai dos totais a partir da data de arquivamento.

## Pendente para outras FINs
- Início: resultado do mês, acumulado no ano e cards de fluxo, faturas, VA/VR e recorrências (FIN-0005 a 0007).

## Verificação
- Testes Go de contas, saldos, totais, séries, arquivamento, PTAX (BCB simulado, cache e falha) e HTTP.
- Testes do front para formatação e leitura de valores.
- Telas conferidas com a API real local e os saldos da planilha modelo: total líquido R$ 98.412,00 e não-líquido R$ 99.362,00, iguais à planilha.
- A consulta real ao BCB não foi testada (host bloqueado no ambiente de desenvolvimento).
