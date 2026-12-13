# FIN-0003 — Cliente Windows

## Feito
- Projeto Wails v2.17 + Svelte 5 (TypeScript, Vite 8) em `client/`. Fonte IBM Plex Sans embutida (sem Google Fonts) e tokens visuais dos wireframes.
- Back Go do cliente:
  - `apiclient`: HTTPS com certificado de cliente `.p12` (mTLS), token Bearer, erros tipados (offline, certificado, credenciais, bloqueio).
  - Configuração em `%APPDATA%\piffer-financas`; senha do `.p12` e token no cofre do sistema (Gerenciador de Credenciais).
  - Métodos expostos ao front: status, servidor, certificado, entrar/retomar/sair, sair de todas, alterar senha e `Requisicao` genérica para as próximas telas.
  - 401 em chamada autenticada apaga o token e emite `sessao:expirada`.
- Telas:
  - Login conforme wireframe: tentativas restantes, bloqueio com contagem regressiva, "Manter conectado", indicador de certificado/servidor, Entrar desativado sem conexão com link para Configurações.
  - Menu lateral com as 7 seções; as que ainda não existem mostram em qual FIN chegam.
  - Configurações: Acesso (alterar senha, sair de todas), Este dispositivo (importar `.p12`, validade, impressão digital), Servidor (endereço, situação, latência, versão). Acessível também antes do login.
  - Sessão expirada volta ao login e reabre a última tela.
- Ícone próprio; CI gera o `.exe` como artefato.

## Ajustes na API (feitos na FIN-0002)
- Sessão de 7 dias, `tentativas_restantes`, troca de senha, sair de todas e último login.

## Pendente para outras FINs
- Cards "Último backup" (FIN-0009) e "Cotação do dólar" (FIN-0004) de Configurações.

## Verificação
- `go test` (mTLS com CA de teste, `.p12` com senha errada, offline, fluxo do app com retomada e expiração) e `svelte-check` sem erros.
- `.exe` gerado por cross-compile (`wails build -platform windows/amd64`). Telas conferidas em navegador com back simulado. Não foi executado num Windows real.
