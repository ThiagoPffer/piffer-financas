-- FIN-0015: último acesso de cada certificado de dispositivo (mostrado no cliente).
ALTER TABLE dispositivo ADD COLUMN ultimo_acesso TEXT;
