package httpapi

import (
	"context"
	"encoding/json"
	"github.com/ThiagoPffer/piffer-financas/api/internal/importacao"
	"github.com/ThiagoPffer/piffer-financas/api/internal/sincronizacao"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ThiagoPffer/piffer-financas/api/internal/auth"
	"github.com/ThiagoPffer/piffer-financas/api/internal/contas"
	"github.com/ThiagoPffer/piffer-financas/api/internal/cotacao"
	"github.com/ThiagoPffer/piffer-financas/api/internal/db"
	"github.com/ThiagoPffer/piffer-financas/api/internal/fluxo"
)

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	if _, err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatal(err)
	}
	a := auth.New(conn)
	if err := a.SetPassword(context.Background(), "thiago", "senha-forte-123"); err != nil {
		t.Fatal(err)
	}
	cot := cotacao.New(conn)
	cot.BaseURL = "http://127.0.0.1:1" // sem rede nos testes
	fl := fluxo.New(conn)
	s := &Server{DB: conn, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Auth: a, Contas: contas.New(conn), Cotacao: cot, Fluxo: fl,
		Sinc: sincronizacao.New(conn, importacao.New(conn, fl), nil, "", 0)}
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	return ts
}

func TestHealth(t *testing.T) {
	ts := newTestServer(t)
	res, err := http.Get(ts.URL + "/api/health")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var body map[string]string
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != 200 || body["status"] != "ok" {
		t.Fatalf("status=%d body=%v", res.StatusCode, body)
	}
}

func TestNotFound(t *testing.T) {
	ts := newTestServer(t)
	res, err := http.Get(ts.URL + "/api/nada")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 404 {
		t.Fatalf("status=%d", res.StatusCode)
	}
}

func do(t *testing.T, method, url, token, body string) *http.Response {
	t.Helper()
	req, _ := http.NewRequest(method, url, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { res.Body.Close() })
	return res
}

func TestFluxoLogin(t *testing.T) {
	ts := newTestServer(t)

	if res := do(t, "GET", ts.URL+"/api/auth/me", "", ""); res.StatusCode != 401 {
		t.Fatalf("me sem token: %d", res.StatusCode)
	}
	res0 := do(t, "POST", ts.URL+"/api/auth/login", "", `{"login":"thiago","senha":"errada"}`)
	var inv struct {
		TentativasRestantes int `json:"tentativas_restantes"`
	}
	_ = json.NewDecoder(res0.Body).Decode(&inv)
	if res0.StatusCode != 401 || inv.TentativasRestantes != 4 {
		t.Fatalf("senha errada: %d restantes=%d", res0.StatusCode, inv.TentativasRestantes)
	}
	if res := do(t, "POST", ts.URL+"/api/auth/login", "", `{"login":"thiago","extra":1}`); res.StatusCode != 400 {
		t.Fatalf("campo desconhecido: %d", res.StatusCode)
	}
	res := do(t, "POST", ts.URL+"/api/auth/login", "", `{"login":"thiago","senha":"senha-forte-123","dispositivo":"pc"}`)
	var lr struct{ Token string }
	if err := json.NewDecoder(res.Body).Decode(&lr); err != nil || res.StatusCode != 200 || lr.Token == "" {
		t.Fatalf("login: %d %v", res.StatusCode, err)
	}
	if res := do(t, "GET", ts.URL+"/api/auth/me", lr.Token, ""); res.StatusCode != 200 {
		t.Fatalf("me: %d", res.StatusCode)
	}
	if res := do(t, "POST", ts.URL+"/api/auth/senha", lr.Token, `{"senha_atual":"senha-forte-123","senha_nova":"curta"}`); res.StatusCode != 400 {
		t.Fatalf("senha fraca: %d", res.StatusCode)
	}
	if res := do(t, "POST", ts.URL+"/api/auth/senha", lr.Token, `{"senha_atual":"senha-forte-123","senha_nova":"nova-senha-789"}`); res.StatusCode != 204 {
		t.Fatalf("troca de senha: %d", res.StatusCode)
	}
	if res := do(t, "POST", ts.URL+"/api/auth/logout", lr.Token, ""); res.StatusCode != 204 {
		t.Fatalf("logout: %d", res.StatusCode)
	}
	if res := do(t, "GET", ts.URL+"/api/auth/me", lr.Token, ""); res.StatusCode != 401 {
		t.Fatalf("me após logout: %d", res.StatusCode)
	}
}

func TestBloqueioHTTP(t *testing.T) {
	ts := newTestServer(t)
	for i := 0; i < 5; i++ {
		do(t, "POST", ts.URL+"/api/auth/login", "", `{"login":"thiago","senha":"errada"}`)
	}
	res := do(t, "POST", ts.URL+"/api/auth/login", "", `{"login":"thiago","senha":"senha-forte-123"}`)
	if res.StatusCode != 429 || res.Header.Get("Retry-After") == "" {
		t.Fatalf("esperava 429 com Retry-After, veio %d", res.StatusCode)
	}
}
