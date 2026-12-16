# FIN-0018 — Requisições repetidas no histórico da conta

Defeito relatado pelo Thiago: a tela de histórico de uma conta chamava a API sem parar.

## Causa
- Não era polling. O `$effect` da tela chamava `carregar()`, que lê `registros.length` antes do primeiro `await` (para manter a quantidade já paginada). O Svelte 5 registrou `registros` como dependência do efeito; como `carregar()` reatribui `registros`, o efeito rodava de novo a cada resposta: loop de 3 requisições (conta, saldos, série).
- Medido com o back Go simulado (30 ms por chamada): 340 requisições em 3,5 s antes da correção; 3 depois.

## Correção
- O efeito depende só de `contaId` e `recarregar` e chama `carregar()` dentro de `untrack`.
- As demais telas com `$effect` (Início, Contas, Fluxo, Cartões, Compra, Lançamento) foram revisadas: nenhuma lê, antes do `await`, um estado que ela mesma reatribui.

## WebSockets
- Não adotados: o sistema não tem requisito de tempo real (um usuário, dados mudam por ação dele ou pela sincronização periódica). O problema era um laço reativo, que continuaria existindo com WebSockets.
