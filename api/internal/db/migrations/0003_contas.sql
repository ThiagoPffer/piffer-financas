-- FIN-0004: contas, histórico de saldos e cotações.
CREATE TABLE conta (
    id           INTEGER PRIMARY KEY,
    nome         TEXT NOT NULL,
    tipo         TEXT NOT NULL CHECK (tipo IN ('corrente','investimento','nao_liquido','beneficio')),
    moeda        TEXT NOT NULL DEFAULT 'BRL' CHECK (moeda IN ('BRL','USD')),
    soma_total   INTEGER NOT NULL DEFAULT 1,
    ordem        INTEGER NOT NULL DEFAULT 0,
    arquivada_em TEXT,
    criada_em    TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now'))
);
CREATE UNIQUE INDEX conta_nome ON conta(nome COLLATE NOCASE);

-- Valor em centavos da moeda da conta. Um registro por conta e data.
CREATE TABLE saldo (
    id        INTEGER PRIMARY KEY,
    conta_id  INTEGER NOT NULL REFERENCES conta(id) ON DELETE RESTRICT,
    data      TEXT NOT NULL,              -- AAAA-MM-DD
    valor     INTEGER NOT NULL,
    origem    TEXT NOT NULL DEFAULT 'manual' CHECK (origem IN ('manual','importado')),
    criado_em TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now')),
    UNIQUE (conta_id, data)
);
CREATE INDEX saldo_data ON saldo(data);

-- Cotação PTAX de venda em décimos de milésimo de real (5,5012 -> 55012).
CREATE TABLE cotacao (
    moeda    TEXT NOT NULL,
    data     TEXT NOT NULL,
    valor_e4 INTEGER NOT NULL,
    fonte    TEXT NOT NULL DEFAULT 'PTAX/BCB',
    PRIMARY KEY (moeda, data)
);
