# FIN-0011 — Leitura da planilha real

Corrige a importação da planilha real, cujo layout muda de um ano para outro. Antes, 2023 a 2025 entravam vazios e 2026 saía desalinhado.

## Mudanças
- **Meses:** cada mês é achado pelo nome na linha 1, em qualquer coluna. O valor fica na coluna seguinte. Isso cobre os anos com 2 colunas por mês e os anos com uma coluna de marcação antes (2026).
- **Anos sem título de bloco (2023 a 2025):** as linhas logo abaixo do mês são lidas como movimentações.
- **Bloco "Plano orçamentário":** é ignorado.
- **Linha "Fatura X" que aponta para um item do detalhamento, e não para o TOTAL:** continua ligada à fatura. O sistema usa o total da fatura e mostra um aviso.
- **Histórico da aba Saldos:** os registros "dd/mm/aaaa: R$ x" (ou "$x" na conta em dólar) entram como saldos nas datas certas. Na análise aparece quantos registros antigos cada conta tem.
- **Rótulo "ACUMULADO" sozinho:** é tratado como totalizador esperado, assim como "ACUMULADO NO ANO".

## Planilha real (Finanças.xlsx, 2023-08 a 2027-12)
- Resultado: 53 meses, 1.188 lançamentos, 790 compras em 4 cartões, 33 registros de saldo e 9 recorrências sugeridas.
- O TOTAL bate com a planilha em 48 meses. Os 5 restantes divergem por diferenças na própria planilha:
  - **2024-01:** a linha "Acumulado" (R$ 4.273,00, que é o saldo de 2023) foi ignorada como totalizador.
  - **2024-06 a 2024-08:** a fatura "itaú click" não tem linha no fluxo. Desmarcar o cartão na importação faz o TOTAL bater.
  - **2025-07:** a linha "Fatura Itaú GPA" aponta para "Gasolina (Junho)" (−534,72), e não para o TOTAL da fatura (−2.298,40).

## Verificação
- Teste Go com os layouts por ano: 2023 sem títulos; 2026 com 3 colunas, plano orçamentário, VA/VR e fatura ligada por um item; histórico de saldos em R$ e em $.
- Teste de sondagem com a planilha real, fora do repositório.
- `svelte-check` sem erros.
