# FIN-0008 — Importação da planilha

## Feito
- Leitura do .xlsx (excelize, valores em cache das fórmulas):
  - Aba Saldos: blocos "Total líquido", "Total não-líquido" e "Dólar"; tipo sugerido pelo nome (CDB, RDC, LCI… = investimento).
  - Abas "Fluxo AAAA": pares de colunas por mês; blocos VA/VR, Movimentações financeiras e "Fatura X - detalhamento", localizados pelos rótulos (não por linha fixa).
  - "(dd/mm) Descrição" usa a data informada; valores zero ou vazios são ignorados.
- API: análise sem gravar e importação em uma transação, com conferência do TOTAL de cada mês contra a planilha.
  - Linha do fluxo com fórmula apontando para o TOTAL do detalhamento = fatura do cartão (vira a linha calculada).
  - "Base n/N" = compra parcelada; parcelas observadas mantêm o valor da planilha; parcelas fora do período importado usam o valor mais comum (prevê as futuras).
  - Descrição nos últimos 3+ meses seguidos = recorrência sugerida; os meses importados ficam ligados a ela (futuros aparecem como previstos).
  - Contas e cartões já cadastrados são reaproveitados pelo nome; reimportar exige "substituir" e apaga só o que veio da importação.
- Cliente: assistente Arquivo → Contas e cartões → Revisar → Importar, como no wireframe. Escolha do .xlsx pelo diálogo do Windows (até 10 MB).
- Removida a tela provisória "Em breve": todas as telas do menu existem.

## Decisões
- A planilha não guarda o dia das linhas: lançamentos e recorrências importados entram no dia 1 (ajustável depois).
- Saldos importados recebem a data escolhida no assistente (padrão: hoje), porque a aba Saldos é uma foto do momento.
- Os 4 "pontos a conferir" da planilha modelo não são tratados, conforme combinado.

## Pendente para outras FINs
- FIN-0009: no nginx, `client_max_body_size` de pelo menos 16m na rota da API (a planilha vai em base64).

## Verificação
- Testes Go com planilha gerada no formato real (blocos, fórmula da fatura, parcelas, data na descrição, reimportação) e HTTP.
- Planilha modelo importada num banco vazio: 9 contas, 108 lançamentos, 18 compras, 9 recorrências, TOTAL igual à planilha nos 12 meses.
