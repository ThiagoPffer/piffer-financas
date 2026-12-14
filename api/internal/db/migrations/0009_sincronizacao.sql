-- FIN-0012: sincronização Google Sheets → sistema.
CREATE TABLE sincronizacao_config (
    id          INTEGER PRIMARY KEY CHECK (id = 1),
    planilha_id TEXT NOT NULL DEFAULT '',
    ativa       INTEGER NOT NULL DEFAULT 0,
    escolhas    TEXT,                -- JSON das escolhas do assistente de importação
    versao      TEXT NOT NULL DEFAULT '' -- versão da planilha na última sincronização aplicada
);
INSERT INTO sincronizacao_config(id) VALUES (1);

CREATE TABLE sincronizacao (
    id           INTEGER PRIMARY KEY,
    inicio       TEXT NOT NULL,
    fim          TEXT NOT NULL,
    ok           INTEGER NOT NULL,
    sem_mudanca  INTEGER NOT NULL DEFAULT 0,
    versao       TEXT NOT NULL DEFAULT '',
    lancamentos  INTEGER NOT NULL DEFAULT 0,
    compras      INTEGER NOT NULL DEFAULT 0,
    divergencias INTEGER NOT NULL DEFAULT 0,
    erro         TEXT
);
