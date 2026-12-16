# FIN-0017 — Ajustes de importação e recorrências

## Dia do lançamento recorrente
- A planilha real não traz o dia dos lançamentos: nenhuma coluna de data, e "(dd/mm)" aparece só em 3 linhas de VA. A coluna extra de 2026 tem caixas de seleção (verdadeiro/falso), não dias.
- Por isso, o dia vem de duas fontes, nesta ordem: escolha do usuário (`dia` na escolha da descrição) e dia mais frequente nas datas "(dd/mm)" da descrição. Sem nenhuma das duas, vale o dia 1.
- O dia vale para a recorrência (meses futuros) e para os lançamentos importados dela que não têm data.
- A escolha do dia fica salva com as demais e vale também na sincronização com o Sheets.

## Revisão em lote após a importação
- O resultado da importação traz `recorrencias_criadas`. O assistente mostra a lista com "manter", dia do mês, "Manter todas" e "Descartar todas".
- "Aplicar revisão" reaplica a mesma importação com as escolhas revistas (`substituir`): as descartadas viram avulsas, sem meses futuros, e as mantidas recebem o dia. A operação é atômica, não toca no que foi lançado à mão e registra uma entrada no histórico.
- Testado contra a planilha real com a API local: 9 sugeridas, Condomínio descartada, Financiamento no dia 5, resultado com 8 recorrências e 0 divergências nas duas importações.

## Base
- Empilhada sobre a FIN-0014 (usa `EscolhasPadrao`).

Captura (API local com a planilha real): `screenshots/fin-0017-revisar-recorrencias.png`.
