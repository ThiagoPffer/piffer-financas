# FIN-0015 — Dispositivos e certificados no cliente

## API
- Migration `0011`: coluna `ultimo_acesso` em `dispositivo`, gravada pelo middleware de mTLS (no máximo a cada 5 min por certificado).
- `GET /api/dispositivos`: certificados com situação (ativo, revogado, expirado), último acesso e `atual`.
- `POST /api/dispositivos/{id}/revogar`: revoga outro dispositivo e regera a CRL. O certificado em uso não pode ser revogado por aqui (409). A API recusa na hora; o nginx, depois do `nginx -s reload`.
- Serial do nginx normalizado (maiúsculo, sem zeros à esquerda) em um só lugar.

## Cliente
- Configurações > Dispositivos: lista os ativos (revogados e expirados ficam atrás de um link), marca "este dispositivo" e revoga com confirmação em dois passos.
- Aviso de vencimento do certificado deste dispositivo (30 dias ou menos, ou vencido): faixa no topo do app e em Configurações > Este dispositivo. Calculado a partir do `.p12` local, funciona mesmo sem servidor.

## Testes
- API: lista, último acesso, `atual` com zero à esquerda no serial, revogar o próprio (409), revogar outro (204, depois 403), revogar de novo (409).
- Front: `avisoCertificado` (sem aviso, perto, amanhã, vencido).
- Capturas com o back simulado: `screenshots/fin-0015-configuracoes.png`, `screenshots/fin-0015-aviso-certificado.png`.

## Observação
- Na simulação, "Este dispositivo > Nome" aparece vazio também na master. Não reproduzido com o back real; conferir no teste da FIN-0014.
