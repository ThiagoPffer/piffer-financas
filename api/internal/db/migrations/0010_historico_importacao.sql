-- FIN-0013: histórico de importações (pelo assistente ou pela sincronização com o Sheets).
CREATE TABLE importacao (
    id           INTEGER PRIMARY KEY,
    criado_em    TEXT NOT NULL,          -- RFC 3339, UTC
    origem       TEXT NOT NULL,          -- arquivo ou sheets
    arquivo      TEXT NOT NULL DEFAULT '',
    substituiu   INTEGER NOT NULL DEFAULT 0,
    inicio       TEXT NOT NULL DEFAULT '', -- primeira competência da planilha (aaaa-mm)
    fim          TEXT NOT NULL DEFAULT '',
    divergencias INTEGER NOT NULL DEFAULT 0,
    resultado    TEXT NOT NULL           -- JSON do Resultado (contadores, divergências, avisos)
);
CREATE INDEX importacao_criado_em ON importacao(criado_em);
