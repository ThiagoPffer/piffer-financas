-- FIN-0008: marca recorrências criadas pela importação (removidas ao reimportar).
ALTER TABLE recorrencia ADD COLUMN importada INTEGER NOT NULL DEFAULT 0;
