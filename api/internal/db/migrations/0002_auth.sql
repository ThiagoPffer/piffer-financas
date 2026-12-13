-- FIN-0002: usuário único, sessões e tentativas de login.
CREATE TABLE usuario (
    id            INTEGER PRIMARY KEY CHECK (id = 1),
    login         TEXT NOT NULL,
    senha_hash    TEXT NOT NULL,
    atualizado_em TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now'))
);

CREATE TABLE sessao (
    token_hash   TEXT PRIMARY KEY,           -- SHA-256 do token; o token em si nunca é salvo
    criada_em    TEXT NOT NULL,
    usada_em     TEXT NOT NULL,
    expira_em    TEXT NOT NULL,
    dispositivo  TEXT NOT NULL DEFAULT ''
);
CREATE INDEX sessao_expira ON sessao(expira_em);

CREATE TABLE tentativa_login (
    id        INTEGER PRIMARY KEY,
    em        TEXT NOT NULL,
    sucesso   INTEGER NOT NULL,
    origem    TEXT NOT NULL DEFAULT ''
);
CREATE INDEX tentativa_login_em ON tentativa_login(em);
