# FIN-0005 — Lançamentos e visão mensal

## Feito
- Migration `0004_lancamentos`: lançamento com valor com sinal, data, competência, conta (opcional) e origem.
- API: CRUD de lançamentos; visão mensal (entradas, saídas, TOTAL, ACUMULADO NO ANO e bloco VA/VR com GASTOS, TOTAL e SALDO); grade anual no formato da planilha; exportação `.xlsx` (excelize).
- Cliente:
  - Fluxo mensal: seletor de ano e mês, indicadores, tabela com busca e filtro por origem, bloco VA/VR.
  - Fluxo anual (grade): linha por descrição × 12 meses, TOTAL, ACUMULADO NO ANO, bloco VA/VR recolhível, clique no mês abre o detalhe, exportar `.xlsx` (salva pelo diálogo do Windows).
  - Novo/editar lançamento (modal): saída/entrada, descrição, valor, data, competência (acompanha a data até ser alterada), conta, "Salvar e novo", excluir com confirmação.
  - Início: resultado do mês, acumulado no ano e card do fluxo do mês com VA/VR.

## Decisões
- Conta do lançamento é opcional, porque a planilha não registra conta por linha e a importação (FIN-0008) não terá essa informação.
- SALDO do VA/VR é acumulado desde o primeiro lançamento (atravessa os anos), não reinicia em janeiro como na planilha anual. [Suposição] É o saldo real do cartão; ajustar se preferir por ano.
- Linhas da grade agrupadas por descrição (sem diferenciar maiúsculas), na ordem da primeira aparição no ano.

## Pendente para outras FINs
- Linhas de fatura calculadas e compras no cartão (FIN-0006).
- "Repetir todo mês" no lançamento, origem Recorrência e valores previstos em itálico na grade (FIN-0007).

## Verificação
- Testes Go com os valores do modelo (TOTAL de janeiro, acumulado, VA/VR, competência diferente da data, saldo do VA atravessando o ano, `.xlsx` legível) e HTTP.
- Telas conferidas com a API real local.
