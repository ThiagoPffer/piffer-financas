-- FIN-0006: cartões, compras e parcelas.
CREATE TABLE cartao (
    id             INTEGER PRIMARY KEY,
    nome           TEXT NOT NULL,
    dia_fechamento INTEGER NOT NULL CHECK (dia_fechamento BETWEEN 1 AND 31),
    dia_vencimento INTEGER NOT NULL CHECK (dia_vencimento BETWEEN 1 AND 31),
    conta_id       INTEGER REFERENCES conta(id) ON DELETE RESTRICT, -- conta pagadora
    arquivado_em   TEXT,
    criado_em      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now'))
);
CREATE UNIQUE INDEX cartao_nome ON cartao(nome COLLATE NOCASE);

-- Compra no cartão; valor_total < 0 é gasto, > 0 é estorno/crédito.
CREATE TABLE compra (
    id              INTEGER PRIMARY KEY,
    cartao_id       INTEGER NOT NULL REFERENCES cartao(id) ON DELETE RESTRICT,
    descricao       TEXT NOT NULL,
    data            TEXT NOT NULL,           -- AAAA-MM-DD
    valor_total     INTEGER NOT NULL,
    parcelas        INTEGER NOT NULL CHECK (parcelas BETWEEN 1 AND 72),
    primeira_fatura TEXT NOT NULL,           -- AAAA-MM
    origem          TEXT NOT NULL DEFAULT 'manual' CHECK (origem IN ('manual','importado')),
    criado_em       TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now'))
);
CREATE INDEX compra_cartao ON compra(cartao_id);

-- Parcelas geradas a partir da compra; recriadas quando a compra muda.
CREATE TABLE parcela (
    id        INTEGER PRIMARY KEY,
    compra_id INTEGER NOT NULL REFERENCES compra(id) ON DELETE CASCADE,
    n         INTEGER NOT NULL,
    valor     INTEGER NOT NULL,
    fatura    TEXT NOT NULL,                 -- AAAA-MM: mês de vencimento da fatura
    UNIQUE (compra_id, n)
);
CREATE INDEX parcela_fatura ON parcela(fatura);
