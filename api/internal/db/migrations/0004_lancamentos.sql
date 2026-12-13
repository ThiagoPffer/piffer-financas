-- FIN-0005: lançamentos do fluxo mensal.
CREATE TABLE lancamento (
    id          INTEGER PRIMARY KEY,
    descricao   TEXT NOT NULL,
    valor       INTEGER NOT NULL,            -- centavos; positivo = entrada, negativo = saída
    data        TEXT NOT NULL,               -- AAAA-MM-DD
    competencia TEXT NOT NULL,               -- AAAA-MM: mês em que entra no fluxo
    conta_id    INTEGER REFERENCES conta(id) ON DELETE RESTRICT,
    origem      TEXT NOT NULL DEFAULT 'manual' CHECK (origem IN ('manual','recorrencia','importado')),
    criado_em   TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now')),
    alterado_em TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now'))
);
CREATE INDEX lancamento_competencia ON lancamento(competencia);
CREATE INDEX lancamento_conta ON lancamento(conta_id);
