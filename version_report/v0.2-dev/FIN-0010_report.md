# FIN-0010 — Ajustes do teste local

Ajustes pedidos depois do primeiro teste da v0.1 na máquina local.

## Importação
- Linhas totalizadoras não viram lançamento:
  - rótulos de total, saldo, acumulado e diferença;
  - tudo depois do TOTAL do bloco de movimentações;
  - fórmulas que somam ou combinam células (`SOMA`, `B10-B12`).
- Fórmula só com números (`=100+50`) ou que copia uma célula (`=D10`) continua sendo lançamento.
- As linhas ignoradas aparecem em "Pontos de atenção". O ACUMULADO NO ANO não entra no aviso, porque é esperado.
- Cartões:
  - podem ser renomeados;
  - podem ser desmarcados. O cartão desmarcado não é criado e as compras dele não entram. A linha da fatura no fluxo vira lançamento comum, para o TOTAL dos meses antigos não mudar.
- Conta pagadora e conta dos lançamentos podem ser contas da própria importação, ainda não cadastradas (`conta_nome`).
- Revisão:
  - filtros Todas, Recorrências, Avulsos, Cartão e Não importadas;
  - opção "Não importar" por descrição.
- Saldos, totais e acumulados continuam calculados pelo sistema. O TOTAL da planilha serve só para conferir a importação no fim.

## Interface
- Login: a situação do servidor fica acima dos campos, com ações "Configurar servidor" e "Tentar de novo". Campos desativados ficam cinza.
- O menu lateral fica fixo; só o conteúdo rola. Corrigido também o conteúdo que era cortado em vez de rolar.
- Destaque ao passar o mouse nas linhas de todas as tabelas.
- Fluxo mensal:
  - "Excluir" na coluna Ações, com confirmação na própria linha;
  - o filtro "Recorrência" inclui os meses importados ligados a uma recorrência.
- Modo escuro em Configurações > Aparência (Claro, Escuro ou Igual ao Windows), salvo no dispositivo. As cores fixas viraram variáveis de tema.

## Verificação
- Testes Go novos:
  - totalizadores (rótulo, fórmula e depois do TOTAL);
  - cartão desconsiderado, cartão renomeado, conta da própria importação e descrição ignorada.
- svelte-check sem erros. vitest passou, com teste do tema.
- Planilha modelo importada com um cartão renomeado e outro desmarcado: TOTAL igual à planilha nos 12 meses.
- Telas conferidas nos temas claro e escuro.
