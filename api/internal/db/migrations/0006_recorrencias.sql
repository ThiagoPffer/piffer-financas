-- FIN-0007: recorrências (lançamentos fixos gerados todo mês).
CREATE TABLE recorrencia (
    id          INTEGER PRIMARY KEY,
    inicio      TEXT NOT NULL,               -- AAAA-MM: primeira competência
    fim         TEXT,                        -- AAAA-MM: última competência (NULL = sem fim)
    gerar_desde TEXT NOT NULL,               -- AAAA-MM: só gera a partir daqui (muda ao reativar)
    pausada_em  TEXT,
    criado_em   TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now'))
);

-- Valores da recorrência por vigência: a versão com maior a_partir_de <= competência vale.
CREATE TABLE recorrencia_versao (
    recorrencia_id INTEGER NOT NULL REFERENCES recorrencia(id) ON DELETE CASCADE,
    a_partir_de    TEXT NOT NULL,            -- AAAA-MM
    descricao      TEXT NOT NULL,
    valor          INTEGER NOT NULL,         -- centavos; com sinal
    conta_id       INTEGER REFERENCES conta(id) ON DELETE RESTRICT,
    dia            INTEGER NOT NULL CHECK (dia BETWEEN 1 AND 31),
    variavel       INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (recorrencia_id, a_partir_de)
);

-- Meses em que o lançamento gerado foi excluído à mão: não gerar de novo.
CREATE TABLE recorrencia_pulo (
    recorrencia_id INTEGER NOT NULL REFERENCES recorrencia(id) ON DELETE CASCADE,
    competencia    TEXT NOT NULL,
    PRIMARY KEY (recorrencia_id, competencia)
);

ALTER TABLE lancamento ADD COLUMN recorrencia_id INTEGER REFERENCES recorrencia(id) ON DELETE SET NULL;
ALTER TABLE lancamento ADD COLUMN recorrencia_mes TEXT;          -- competência de origem na recorrência
ALTER TABLE lancamento ADD COLUMN ajustado INTEGER NOT NULL DEFAULT 0; -- editado à mão: a recorrência não sobrescreve
CREATE UNIQUE INDEX lancamento_recorrencia_mes ON lancamento(recorrencia_id, recorrencia_mes) WHERE recorrencia_id IS NOT NULL;
