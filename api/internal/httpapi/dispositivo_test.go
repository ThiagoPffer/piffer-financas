package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/ThiagoPffer/piffer-financas/api/internal/auth"
	"github.com/ThiagoPffer/piffer-financas/api/internal/backup"
	"github.com/ThiagoPffer/piffer-financas/api/internal/contas"
	"github.com/ThiagoPffer/piffer-financas/api/internal/cotacao"
	"github.com/ThiagoPffer/piffer-financas/api/internal/db"
	"github.com/ThiagoPffer/piffer-financas/api/internal/fluxo"
	"github.com/ThiagoPffer/piffer-financas/api/internal/pki"
)

func TestMTLSEBackup(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	conn, err := db.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := db.Migrate(ctx, conn); err != nil {
		t.Fatal(err)
	}
	a := auth.New(conn)
	a.SetPassword(ctx, "thiago", "senha-forte-123")
	p := pki.New(filepath.Join(dir, "pki"), conn)
	if err := p.Init("CA"); err != nil {
		t.Fatal(err)
	}
	e, _ := p.Emitir(ctx, "notebook", 30)
	s := &Server{DB: conn, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Auth: a, Contas: contas.New(conn),
		Cotacao: cotacao.New(conn), Fluxo: fluxo.New(conn), Backup: backup.New(conn, filepath.Join(dir, "bk"), 3), ExigirMTLS: true}
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()

	req := func(method, path, tok, serial string, verify bool) *http.Response {
		r, _ := http.NewRequest(method, ts.URL+path, nil)
		if tok != "" {
			r.Header.Set("Authorization", "Bearer "+tok)
		}
		if verify {
			r.Header.Set("X-Client-Verify", "SUCCESS")
		}
		if serial != "" {
			r.Header.Set("X-Client-Serial", serial)
		}
		res, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	if res := req("GET", "/api/health", "", "", false); res.StatusCode != 200 {
		t.Fatalf("health sem certificado: %d", res.StatusCode)
	}
	if res := req("GET", "/api/auth/me", "", "", false); res.StatusCode != 403 {
		t.Fatalf("sem certificado: %d", res.StatusCode)
	}
	if res := req("GET", "/api/auth/me", "", e.Serial, true); res.StatusCode != 401 {
		t.Fatalf("com certificado, sem token: %d", res.StatusCode)
	}
	tok, _, err := a.Login(ctx, "thiago", "senha-forte-123", "127.0.0.1", "notebook")
	if err != nil {
		t.Fatal(err)
	}

	res := req("POST", "/api/backup", tok, e.Serial, true)
	if res.StatusCode != 201 {
		t.Fatalf("backup: %d", res.StatusCode)
	}
	res = req("GET", "/api/backup", tok, e.Serial, true)
	var st struct {
		Ativo    bool
		Ultimo   struct{ OK bool }
		Arquivos []string
	}
	json.NewDecoder(res.Body).Decode(&st)
	if !st.Ativo || !st.Ultimo.OK || len(st.Arquivos) != 1 {
		t.Fatalf("status: %+v", st)
	}
	res = req("GET", "/api/backup/arquivo", tok, e.Serial, true)
	b, _ := io.ReadAll(res.Body)
	if res.StatusCode != 200 || len(b) < 100 || string(b[:15]) != "SQLite format 3" {
		t.Fatalf("download: %d %d bytes", res.StatusCode, len(b))
	}
	if res := req("GET", "/api/backup/arquivo?nome=../t.db", tok, e.Serial, true); res.StatusCode != 404 {
		t.Fatalf("nome fora da lista: %d", res.StatusCode)
	}

	// Revogado: barrado mesmo com o nginx dizendo SUCCESS (CRL ainda não recarregada).
	p.Revogar(ctx, "notebook")
	if res := req("GET", "/api/auth/me", tok, e.Serial, true); res.StatusCode != 403 {
		t.Fatalf("revogado: %d", res.StatusCode)
	}
}
