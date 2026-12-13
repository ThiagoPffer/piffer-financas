# v0.1 — Resumo

Sistema de finanças pessoais que substitui a planilha atual (abas "Saldos" e "Fluxo AAAA"). Na v0.1 o objetivo é levar o que existe na planilha para o sistema, eliminando cópias manuais (parcelas e despesas fixas).

## Decisões

- **Arquitetura:** API Go + SQLite na VPS (container Docker); clientes nunca acessam o banco, só a API.
- **Cliente:** executável Windows com Wails + front Svelte. Sem front web público.
- **Acesso:** nginx global da VPS (já existente) com HTTPS e certificado de cliente (mTLS) por dispositivo; API com login/token como 2ª camada. Porta da API não publicada, só acessível pelo nginx.
- **Dados:** lançamentos como registros (não grade mês × linha); totais, "GASTOS", "SALDO" VA e "ACUMULADO NO ANO" calculados pela API. Valores em centavos inteiros.
- **Entidades:** Conta (corrente, investimento, não-líquido, benefício VA/VR, moeda), Saldo (histórico por data), Cartão (fechamento/vencimento, conta pagadora), Lançamento (competência, valor com sinal, origem, parcela n/N), Recorrência.
- **Backup:** cópia diária do arquivo SQLite para fora da VPS.

## Roadmap

### FIN-0001 — Estrutura base
- implementada (FIN-0001)
- Projeto Go (API REST JSON), SQLite, migrations, Dockerfile.

### FIN-0002 — Autenticação da API
- implementada (FIN-0002)
- Login de usuário único, token de sessão, limite de tentativas.

### FIN-0003 — Cliente Windows
- implementada (FIN-0003)
- Projeto Wails + Svelte com tela de login e consumo da API.

### FIN-0004 — Contas e saldos
- implementada (FIN-0004)
- Cadastro de contas; histórico de saldos; total líquido e não-líquido; conversão de conta em dólar (cotação PTAX/BCB).

### FIN-0005 — Lançamentos e visão mensal
- implementada (FIN-0005)
- CRUD de lançamentos; visão mensal no formato da planilha com TOTAL e ACUMULADO NO ANO.

### FIN-0006 — Cartões, faturas e parcelamento
- Cartões e faturas por competência; compra parcelada gera as N parcelas automaticamente; total da fatura entra no fluxo do mês.
- implementada (FIN-0006)

### FIN-0007 — Recorrências e VA/VR
- Lançamentos fixos mensais gerados automaticamente; VA/VR como conta de benefício (recarga, gastos, saldo).
- implementada (FIN-0007)

### FIN-0008 — Importação da planilha
- Importar todos os anos (desde 2023) a partir do .xlsx exportado.
- implementada (FIN-0008)

### FIN-0009 — Deploy e restrição de acesso
- Container na VPS atrás do nginx; mTLS (emissão/revogação de certificados por dispositivo); backup diário do SQLite.
- implementada (FIN-0009)

## Melhorias futuras

### Aplicativo móvel
- App de celular reaproveitando o front Svelte (ex.: Capacitor) e a mesma API; certificado próprio por dispositivo.

### Outras
- 2FA (TOTP) no login.
- Categorias e relatórios.
- Conciliação entre saldos e fluxo.
- Importação de extratos (OFX).
- Projeção dos meses seguintes com parcelas já comprometidas.

