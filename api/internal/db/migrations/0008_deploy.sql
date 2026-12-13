-- FIN-0009: certificados de dispositivo (mTLS) e registro de backups.
CREATE TABLE dispositivo (
    id          INTEGER PRIMARY KEY,
    nome        TEXT NOT NULL,
    serial      TEXT NOT NULL UNIQUE,        -- hexadecimal, como o nginx informa em $ssl_client_serial
    impressao   TEXT NOT NULL,               -- SHA-256 do certificado
    emitido_em  TEXT NOT NULL,
    expira_em   TEXT NOT NULL,
    revogado_em TEXT
);
CREATE INDEX dispositivo_nome ON dispositivo(nome COLLATE NOCASE);

CREATE TABLE backup (
    id      INTEGER PRIMARY KEY,
    inicio  TEXT NOT NULL,
    fim     TEXT NOT NULL,
    arquivo TEXT NOT NULL,
    bytes   INTEGER NOT NULL DEFAULT 0,
    ok      INTEGER NOT NULL,
    erro    TEXT
);
