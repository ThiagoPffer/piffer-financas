// Comando api inicia o servidor HTTP da API de finanças.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ThiagoPffer/piffer-financas/api/internal/auth"
	"github.com/ThiagoPffer/piffer-financas/api/internal/backup"
	"github.com/ThiagoPffer/piffer-financas/api/internal/config"
	"github.com/ThiagoPffer/piffer-financas/api/internal/contas"
	"github.com/ThiagoPffer/piffer-financas/api/internal/cotacao"
	"github.com/ThiagoPffer/piffer-financas/api/internal/db"
	"github.com/ThiagoPffer/piffer-financas/api/internal/fluxo"
	"github.com/ThiagoPffer/piffer-financas/api/internal/httpapi"
	"github.com/ThiagoPffer/piffer-financas/api/internal/importacao"
	"github.com/ThiagoPffer/piffer-financas/api/internal/pki"
	"github.com/ThiagoPffer/piffer-financas/api/internal/sheets"
	"github.com/ThiagoPffer/piffer-financas/api/internal/sincronizacao"
)

// subcomandos rodam e saem, sem subir o servidor.
var subcomandos = map[string]func([]string) error{
	"set-password": setPassword,
	"pki":          func(args []string) error { return cmdPKI(args, os.Stdout) },
}

func main() {
	if len(os.Args) > 1 {
		if fn, ok := subcomandos[os.Args[1]]; ok {
			if err := fn(os.Args[2:]); err != nil {
				fmt.Fprintln(os.Stderr, "erro:", err)
				os.Exit(1)
			}
			return
		}
	}
	healthcheck := flag.Bool("healthcheck", false, "consulta /api/health local e sai com 0 se ok (usado pelo HEALTHCHECK do Docker)")
	flag.Parse()
	if *healthcheck {
		os.Exit(checkHealth())
	}
	if err := run(); err != nil {
		slog.Error("falha", "err", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	var level slog.Level
	_ = level.UnmarshalText([]byte(cfg.LogLevel))
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level}))

	conn, err := db.Open(cfg.DBPath)
	if err != nil {
		return err
	}
	defer conn.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	applied, err := db.Migrate(ctx, conn)
	if err != nil {
		return err
	}
	log.Info("migrations", "aplicadas", applied)

	bk := backup.New(conn, cfg.BackupDir, cfg.BackupManter)
	go bk.Agendar(ctx, cfg.BackupHora, cfg.BackupMinuto, log)
	fl := fluxo.New(conn)
	var fonte sincronizacao.Fonte
	email := ""
	if cfg.GoogleCredenciais != "" {
		cred, err := sheets.LerCredenciais(cfg.GoogleCredenciais)
		if err != nil {
			return err
		}
		fonte, email = sheets.Novo(cred), cred.Email
	}
	sinc := sincronizacao.New(conn, importacao.New(conn, fl), fonte, email, cfg.SheetsIntervalo)
	go sinc.Agendar(ctx, log)
	if !cfg.ExigirMTLS {
		log.Warn("FIN_EXIGIR_MTLS desligado: a API aceita requisições sem certificado de dispositivo")
	}

	srv := &http.Server{
		Addr: cfg.Addr,
		Handler: (&httpapi.Server{
			DB: conn, Log: log, Auth: auth.New(conn),
			Contas: contas.New(conn), Cotacao: cotacao.New(conn), Fluxo: fl,
			Backup: bk, ExigirMTLS: cfg.ExigirMTLS, Sinc: sinc, PKI: pki.New(cfg.PKIDir, conn),
		}).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() {
		log.Info("ouvindo", "addr", cfg.Addr, "version", httpapi.Version)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		log.Info("encerrando")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
	return nil
}

func checkHealth() int {
	cfg, err := config.Load()
	if err != nil {
		return 1
	}
	port := cfg.Addr
	if port != "" && port[0] == ':' {
		port = "127.0.0.1" + port
	}
	client := http.Client{Timeout: 3 * time.Second}
	res, err := client.Get(fmt.Sprintf("http://%s/api/health", port))
	if err != nil {
		return 1
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}
