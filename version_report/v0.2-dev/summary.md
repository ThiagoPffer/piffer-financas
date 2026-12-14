# v0.2 — Resumo

Estado na v0.1: API Go + SQLite em Docker na VPS, atrás do nginx com mTLS por dispositivo e login. Cliente Windows (Wails + Svelte) com contas e saldos, fluxo mensal e anual, cartões e faturas, compras parceladas, recorrências, VA/VR, importação da planilha e backup diário.

Objetivo da v0.2: colocar a v0.1 em uso real e fechar as lacunas encontradas nele.

## Roadmap

### FIN-0010 — Ajustes do teste local
- Importação: ignorar linhas totalizadoras; renomear e desconsiderar cartões; vincular a contas da própria importação; filtro de recorrências.
- Login com situação do servidor em destaque; menu fixo; hover nas listas; excluir no fluxo mensal; modo escuro.
- implementada (FIN-0010)

### FIN-0011 — Implantação e validação em uso real
- Subir na VPS seguindo `deploy/README.md`; emitir certificado do PC Windows.
- Testar o `.exe` num Windows real (instalação do `.p12`, Gerenciador de Credenciais).
- Importar a planilha real e conferir os TOTAIS de todos os anos.

### FIN-0012 — Dispositivos e certificados no cliente
- Lista de dispositivos em Configurações (emitidos, último acesso, revogados).
- Aviso de certificado perto do vencimento.

### FIN-0013 — Deploy automatizado
- Publicar a imagem pelo CI (GHCR) e atualizar a VPS com um comando.
- Verificação da cópia externa do backup (rclone) com alerta em caso de falha.

### FIN-0014 — Ajustes de importação e recorrências
- Dia do lançamento recorrente vindo da planilha (hoje usa o dia padrão).
- Revisar sugestões de recorrência após a importação (aceitar/descartar em lote).

## Melhorias futuras

### Aplicativo móvel
- App de celular reaproveitando o front Svelte (ex.: Capacitor) e a mesma API; certificado próprio por dispositivo. Telas derivadas dos wireframes do desktop.

### Integração com o Google Sheets
- Sincronização nas duas direções com a planilha real: lançamentos feitos no Sheets entram no sistema e vice-versa.

### Planejamento financeiro
- Teto de gastos (por mês e por descrição/categoria) com alerta ao se aproximar do limite.
- Projeção de gastos com base nos meses anteriores, somada às parcelas e recorrências já comprometidas.

### Outras
- 2FA (TOTP) no login.
- Categorias e relatórios.
- Conciliação entre saldos e fluxo.
- Importação de extratos (OFX).
