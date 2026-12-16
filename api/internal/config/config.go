// Package config lê a configuração da API a partir de variáveis de ambiente.
package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

// Config reúne os parâmetros de execução da API.
type Config struct {
	// Addr é o endereço em que o servidor HTTP escuta (ex.: ":8080").
	Addr string
	// DBPath é o caminho do arquivo SQLite.
	DBPath string
	// LogLevel aceita debug, info, warn ou error.
	LogLevel string
	// BackupDir recebe as cópias diárias do banco; vazio desativa o backup.
	BackupDir string
	// BackupHora e BackupMinuto: horário diário do backup (Brasília).
	BackupHora, BackupMinuto int
	// BackupManter é quantas cópias ficam guardadas.
	BackupManter int
	// PKIDir guarda a CA e a CRL dos certificados de dispositivo.
	PKIDir string
	// ExigirMTLS recusa requisições sem o certificado validado pelo nginx
	// (cabeçalho X-Client-Verify: SUCCESS), exceto /api/health.
	ExigirMTLS bool
	// GoogleCredenciais é o CAMINHO do arquivo JSON da conta de serviço do Google
	// (sincronização com o Sheets); vazio desativa a sincronização.
	GoogleCredenciais string
	// SheetsIntervalo é de quanto em quanto tempo a planilha é verificada.
	SheetsIntervalo time.Duration
}

// Load lê as variáveis FIN_* (ver README), aplicando padrões.
func Load() (Config, error) {
	c := Config{
		Addr:      env("FIN_ADDR", ":8080"),
		DBPath:    env("FIN_DB_PATH", "./data/financas.db"),
		LogLevel:  env("FIN_LOG_LEVEL", "info"),
		BackupDir: os.Getenv("FIN_BACKUP_DIR"),
		PKIDir:    env("FIN_PKI_DIR", "./pki"),
	}
	h, err := time.Parse("15:04", env("FIN_BACKUP_HORA", "03:00"))
	if err != nil {
		return c, fmt.Errorf("FIN_BACKUP_HORA inválido (use HH:MM): %w", err)
	}
	c.BackupHora, c.BackupMinuto = h.Hour(), h.Minute()
	if c.BackupManter, err = strconv.Atoi(env("FIN_BACKUP_MANTER", "14")); err != nil || c.BackupManter < 1 {
		return c, fmt.Errorf("FIN_BACKUP_MANTER inválido: deve ser inteiro >= 1")
	}
	c.GoogleCredenciais = os.Getenv("FIN_GOOGLE_CREDENCIAIS")
	if c.SheetsIntervalo, err = time.ParseDuration(env("FIN_SHEETS_INTERVALO", "15m")); err != nil || c.SheetsIntervalo < time.Minute {
		return c, fmt.Errorf("FIN_SHEETS_INTERVALO inválido (ex.: 15m, mínimo 1m)")
	}
	if c.ExigirMTLS, err = strconv.ParseBool(env("FIN_EXIGIR_MTLS", "false")); err != nil {
		return c, fmt.Errorf("FIN_EXIGIR_MTLS inválido: %w", err)
	}
	switch c.LogLevel {
	case "debug", "info", "warn", "error":
	default:
		return c, fmt.Errorf("FIN_LOG_LEVEL inválido: %q", c.LogLevel)
	}
	return c, nil
}

func env(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return def
}
