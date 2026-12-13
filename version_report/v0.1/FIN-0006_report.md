# FIN-0006 — Cartões, faturas e parcelamento

## Feito
- Migration `0005_cartoes`: cartão (fechamento, vencimento, conta pagadora, arquivado), compra e parcela.
- API:
  - CRUD de cartões (com compras só arquiva) e de compras; alterar uma compra regera todas as parcelas.
  - Simulação de parcelas sem gravar.
  - Fatura por cartão e competência (período, vencimento, situação aberta/fechada, itens, total, parcelas comprometidas nos 6 meses seguintes) e resumo de todos os cartões.
  - Fluxo: linha calculada "Fatura {cartão}" por competência, na data do vencimento e na conta pagadora; entra no TOTAL (ou no bloco VA/VR, se a conta for de benefício).
- Cliente:
  - Cartões e faturas: lista de cartões com a fatura do mês, navegação entre faturas, itens com parcela n/N, comprometido, cadastro/edição/arquivamento de cartão.
  - Compra no cartão (modal): parcelas com prévia das faturas geradas, estorno/crédito, editar e excluir.
  - Fluxo: linhas de fatura só leitura com "Ver fatura", filtro por origem Fatura, botão "+ Compra no cartão".
  - Início: card "Faturas do mês".

## Decisões
- Competência da fatura = mês do vencimento. Compra no dia do fechamento entra na fatura que fecha naquele dia. Se o vencimento é menor ou igual ao fechamento, vence no mês seguinte ao fechamento.
- Dia de fechamento/vencimento maior que o último dia do mês usa o último dia.
- Centavos do arredondamento vão para a 1ª parcela.
- Valor negativo = compra, positivo = estorno, igual aos lançamentos.
- `primeira_fatura` pode ser informada para forçar a fatura inicial (será usada pela importação, FIN-0008).

## Verificação
- Testes Go das regras (fechamento, virada de ano, fim de mês, arredondamento), do store e HTTP, incluindo a linha de fatura no fluxo.
- Telas conferidas com a API real local, com dois cartões e compras parceladas: totais da fatura e do fluxo batem.
