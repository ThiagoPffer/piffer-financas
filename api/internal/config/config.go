// Package config lê a configuração da API a partir de variáveis de ambiente.
package config

import (
	"fmt"
	"os"
)

// Config reúne os parâmetros de execução da API.
type Config struct {
	// Addr é o endereço em que o servidor HTTP escuta (ex.: ":8080").
	Addr string
	// DBPath é o caminho do arquivo SQLite.
	DBPath string
	// LogLevel aceita debug, info, warn ou error.
	LogLevel string
}

// Load lê as variáveis FIN_ADDR, FIN_DB_PATH e FIN_LOG_LEVEL, aplicando padrões.
func Load() (Config, error) {
	c := Config{
		Addr:     env("FIN_ADDR", ":8080"),
		DBPath:   env("FIN_DB_PATH", "./data/financas.db"),
		LogLevel: env("FIN_LOG_LEVEL", "info"),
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
