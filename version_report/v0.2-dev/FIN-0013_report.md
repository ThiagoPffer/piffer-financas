# FIN-0013 — Seletor de meses e histórico de importações

Ajustes pedidos pelo Thiago no teste da v0.2.

## Fluxo mensal
- Os 12 botões de mês ocupam a largura toda, em partes iguais. Em telas estreitas (até 640 px) viram duas linhas de 6.

## Histórico de importações
- Cada importação concluída fica gravada na tabela `importacao` (migração 0010), tanto pelo assistente quanto pela sincronização com o Google Sheets.
- Registro: data e hora, origem (arquivo ou sheets), nome do arquivo ou da planilha, se substituiu a anterior, período lido, número de divergências e o resultado completo (contadores, divergências mês a mês e avisos da leitura).
- Verificações da sincronização sem mudança na planilha não entram no histórico, porque não importam nada.
- Importações que falharam não entram; as falhas da sincronização continuam no registro próprio dela.

## API
- `GET /api/importacao/historico`: lista, mais recente primeiro (até 100).
- `GET /api/importacao/historico/{id}`: detalhe com o resultado.
- `POST /api/importacao` aceita `nome_arquivo` e devolve `avisos` e `historico_id`.

## Cliente
- "Importar planilha" ganhou a visão "Histórico", ao lado de "Nova importação": lista à esquerda e detalhe à direita, com a tabela de divergências (planilha, sistema, diferença e link para o mês).
- O resumo do fim do assistente tem o botão "Ver no histórico" e passa a mostrar os avisos da leitura.
