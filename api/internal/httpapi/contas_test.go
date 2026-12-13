package httpapi

import (
	"encoding/json"
	"testing"
)

func login(t *testing.T, url string) string {
	t.Helper()
	res := do(t, "POST", url+"/api/auth/login", "", `{"login":"thiago","senha":"senha-forte-123"}`)
	var lr struct{ Token string }
	json.NewDecoder(res.Body).Decode(&lr)
	return lr.Token
}

func TestContasHTTP(t *testing.T) {
	ts := newTestServer(t)
	tok := login(t, ts.URL)

	if res := do(t, "GET", ts.URL+"/api/contas", "", ""); res.StatusCode != 401 {
		t.Fatalf("sem token: %d", res.StatusCode)
	}
	res := do(t, "POST", ts.URL+"/api/contas", tok, `{"nome":"Inter","tipo":"corrente","saldo_inicial":142300,"data":"2026-12-01"}`)
	var c struct {
		ID    int64
		Saldo *int64
	}
	json.NewDecoder(res.Body).Decode(&c)
	if res.StatusCode != 201 || c.ID == 0 || c.Saldo == nil || *c.Saldo != 142300 {
		t.Fatalf("criar: %d %+v", res.StatusCode, c)
	}
	if res := do(t, "POST", ts.URL+"/api/contas", tok, `{"nome":"Inter","tipo":"corrente"}`); res.StatusCode != 409 {
		t.Fatalf("duplicada: %d", res.StatusCode)
	}
	if res := do(t, "POST", ts.URL+"/api/contas", tok, `{"nome":"X","tipo":"xx"}`); res.StatusCode != 400 {
		t.Fatalf("inválida: %d", res.StatusCode)
	}
	if res := do(t, "POST", ts.URL+"/api/contas", tok, `{"nome":"Dólar","tipo":"corrente","moeda":"USD","saldo_inicial":100}`); res.StatusCode != 201 {
		t.Fatalf("usd: %d", res.StatusCode)
	}
	if res := do(t, "POST", ts.URL+"/api/saldos", tok, `{"data":"2026-12-10","saldos":[{"conta_id":1,"valor":161000}]}`); res.StatusCode != 200 {
		t.Fatalf("lote: %d", res.StatusCode)
	}
	res = do(t, "GET", ts.URL+"/api/contas/1/saldos?limit=1", tok, "")
	var sl struct {
		Registros []struct{ ID, Valor int64 }
		Total     int
	}
	json.NewDecoder(res.Body).Decode(&sl)
	if res.StatusCode != 200 || sl.Total != 2 || len(sl.Registros) != 1 || sl.Registros[0].Valor != 161000 {
		t.Fatalf("saldos: %d %+v", res.StatusCode, sl)
	}
	// Sem cotação (sem rede): contas em USD saem sem saldo_brl, sem erro.
	res = do(t, "GET", ts.URL+"/api/patrimonio", tok, "")
	var p struct {
		Atual    struct{ Liquido, USD int64 }
		Serie    []any
		USDEmBRL *int64 `json:"usd_em_brl"`
	}
	json.NewDecoder(res.Body).Decode(&p)
	if res.StatusCode != 200 || p.Atual.Liquido != 161000 || p.Atual.USD != 100 || len(p.Serie) != 12 || p.USDEmBRL != nil {
		t.Fatalf("patrimônio: %d %+v", res.StatusCode, p)
	}
	if res := do(t, "GET", ts.URL+"/api/cotacoes/usd", tok, ""); res.StatusCode != 503 {
		t.Fatalf("cotação: %d", res.StatusCode)
	}
	if res := do(t, "DELETE", ts.URL+"/api/contas/1", tok, ""); res.StatusCode != 409 {
		t.Fatalf("excluir com histórico: %d", res.StatusCode)
	}
	if res := do(t, "PATCH", ts.URL+"/api/contas/1", tok, `{"arquivada":true}`); res.StatusCode != 200 {
		t.Fatalf("arquivar: %d", res.StatusCode)
	}
	if res := do(t, "GET", ts.URL+"/api/contas/abc", tok, ""); res.StatusCode != 400 {
		t.Fatalf("id inválido: %d", res.StatusCode)
	}
	if res := do(t, "GET", ts.URL+"/api/contas/99", tok, ""); res.StatusCode != 404 {
		t.Fatalf("inexistente: %d", res.StatusCode)
	}
}
