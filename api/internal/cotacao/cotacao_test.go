package cotacao

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ThiagoPffer/piffer-financas/api/internal/db"
)

func TestUSD(t *testing.T) {
	ctx := context.Background()
	conn, err := db.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := db.Migrate(ctx, conn); err != nil {
		t.Fatal(err)
	}

	chamadas := 0
	falhar := false
	bcb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		chamadas++
		if falhar {
			w.WriteHeader(500)
			return
		}
		if !strings.Contains(r.URL.RawQuery, "dataInicial") || !strings.Contains(r.URL.Path, "CotacaoDolarPeriodo") {
			t.Errorf("url inesperada: %s", r.URL)
		}
		w.Write([]byte(`{"value":[
			{"cotacaoCompra":5.49,"cotacaoVenda":5.4954,"dataHoraCotacao":"2026-12-10 13:04:00.1"},
			{"cotacaoCompra":5.50,"cotacaoVenda":5.5012,"dataHoraCotacao":"2026-12-11 13:09:28.693"}]}`))
	}))
	defer bcb.Close()

	now := time.Date(2026, 12, 13, 15, 0, 0, 0, time.UTC) // domingo
	s := New(conn)
	s.BaseURL = bcb.URL
	s.Now = func() time.Time { return now }

	c, err := s.USD(ctx)
	if err != nil || c.Data != "2026-12-11" || c.ValorE4 != 55012 {
		t.Fatalf("c=%+v err=%v", c, err)
	}
	// Dentro do intervalo, não consulta de novo.
	if _, err := s.USD(ctx); err != nil || chamadas != 1 {
		t.Fatalf("chamadas=%d err=%v", chamadas, err)
	}
	// BCB fora: usa o cache.
	falhar = true
	now = now.Add(2 * time.Hour)
	if c, err := s.USD(ctx); err != nil || c.ValorE4 != 55012 || chamadas != 2 {
		t.Fatalf("fallback: %+v %v chamadas=%d", c, err, chamadas)
	}
	if c, err := s.Em(ctx, "USD", "2026-12-10"); err != nil || c.ValorE4 != 54954 {
		t.Fatalf("Em: %+v %v", c, err)
	}
	if v := Converter(502300, 55012); v != 2763253 {
		t.Fatalf("Converter=%d", v)
	}
}

func TestSemCotacao(t *testing.T) {
	ctx := context.Background()
	conn, _ := db.Open(filepath.Join(t.TempDir(), "t.db"))
	defer conn.Close()
	db.Migrate(ctx, conn)
	s := New(conn)
	s.BaseURL = "http://127.0.0.1:1"
	if _, err := s.USD(ctx); err != ErrSemCotacao {
		t.Fatalf("err=%v", err)
	}
}
