# FIN-0007 — Recorrências e VA/VR

## Feito
- Migration `0006_recorrencias`: recorrência, vigências (`recorrencia_versao`), meses excluídos (`recorrencia_pulo`); lançamento ganha `recorrencia_id`, `recorrencia_mes` e `ajustado`.
- API:
  - CRUD de recorrências; pausar, reativar e encerrar; próximas recorrências.
  - Geração dos meses como lançamentos (origem `recorrencia`) até dezembro do ano seguinte, a cada leitura do fluxo e após cada mudança.
  - Mudança com "aplicar a partir de": vale do mês escolhido em diante; meses passados e ajustados à mão não mudam. Mudanças futuras ficam agendadas.
  - Lançamentos e grade anual informam `previsto` (recorrência não ajustada ou fatura, com data futura).
- Cliente:
  - Tela Recorrências: lista com conta, dia, valor (≈ se variável), vigência, situação e mudança agendada; edição com "aplicar mudança a partir de", pausar, encerrar, excluir.
  - Novo lançamento: "Repetir todo mês" com dia e "até" (sem fim ou mês), cria a recorrência.
  - Fluxo mensal e grade: previstos em itálico cinza; editar um mês gerado avisa que só aquele mês muda.
  - Início: card "Próximas recorrências".
- VA/VR: recarga como recorrência em conta de benefício; gastos e saldo já vinham do bloco VA/VR (FIN-0005).

## Decisões
- Meses gerados ficam gravados (não são calculados na hora), para TOTAL, ACUMULADO e exportação funcionarem igual aos lançamentos manuais.
- Excluir um mês gerado marca o mês para não voltar. Excluir a recorrência apaga só os meses previstos; passados e ajustados ficam no fluxo.
- Reativar volta a gerar a partir do mês atual; os meses pausados ficam vazios.
- Dia 29 a 31 em mês curto usa o último dia do mês.
- [Suposição] Horizonte de geração: até dezembro do ano seguinte. Suficiente para a grade do próximo ano.

## Verificação
- Testes Go: geração, previsto, ajuste manual preservado, mudança no passado recusada, vigência agendada, mês excluído não volta, pausar/reativar, encerrar, grade com previstos, benefício fora do TOTAL, HTTP.
- Telas conferidas com a API real local, incluindo "Repetir todo mês" pelo modal.
