# FIN-0002 — Autenticação da API

## Feito
- Migration `0002_auth`: `usuario` (linha única), `sessao` (hash SHA-256 do token) e `tentativa_login`.
- Senha com bcrypt (custo 12, mínimo 10 caracteres); comparação feita mesmo sem usuário cadastrado, para não revelar isso pelo tempo de resposta.
- Token aleatório de 256 bits; só o hash fica no banco. Expiração deslizante de 7 dias sem uso (conforme wireframe de Configurações).
- Bloqueio: 5 falhas seguidas em 15 min bloqueiam o login por 15 min (429 + `Retry-After` e `bloqueado_ate`); o 401 informa `tentativas_restantes`, usado na tela de login. Persistido no banco, sobrevive a reinício.
- Rotas: `POST /api/auth/login`, `POST /api/auth/logout`, `POST /api/auth/logout-all`, `POST /api/auth/senha`, `GET /api/auth/me` (login, último login, validade da sessão); middleware `Bearer` nas rotas protegidas.
- Subcomando `api set-password -login <x>` (senha sem eco no terminal ou via stdin); trocar a senha encerra todas as sessões.

## Decisões
- O bloqueio é global (não por IP): com usuário único e mTLS na frente, só dispositivos autorizados chegam à API.
- Sem cadastro de usuário via API: o usuário é criado pelo subcomando, dentro da VPS. A troca de senha pela API exige a senha atual e segue o mesmo bloqueio.

## Verificação
- Testes de serviço (login, token adulterado, expiração, logout, troca de senha com e sem senha atual, sair de todas, bloqueio e tentativas restantes) e de HTTP (401/400/429, fluxo completo).
