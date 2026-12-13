package httpapi

import (
	"encoding/json"
	"testing"
)

func TestFluxoHTTP(t *testing.T) {
	ts := newTestServer(t)
	tok := login(t, ts.URL)
	res := do(t, "POST", ts.URL+"/api/lancamentos", tok, `{"descricao":"Salário","valor":692400,"data":"2027-01-05"}`)
	var l struct {
		ID          int64
		Competencia string
	}
	json.NewDecoder(res.Body).Decode(&l)
	if res.StatusCode != 201 || l.Competencia != "2027-01" {
		t.Fatalf("criar: %d %+v", res.StatusCode, l)
	}
	if res := do(t, "POST", ts.URL+"/api/lancamentos", tok, `{"descricao":"","valor":1,"data":"2027-01-05"}`); res.StatusCode != 400 {
		t.Fatalf("inválido: %d", res.StatusCode)
	}
	if res := do(t, "PUT", ts.URL+"/api/lancamentos/1", tok, `{"descricao":"Salário","valor":700000,"data":"2027-01-05"}`); res.StatusCode != 200 {
		t.Fatalf("alterar: %d", res.StatusCode)
	}
	res = do(t, "GET", ts.URL+"/api/fluxo/2027/1", tok, "")
	var m struct{ Resumo struct{ Total int64 } }
	json.NewDecoder(res.Body).Decode(&m)
	if res.StatusCode != 200 || m.Resumo.Total != 700000 {
		t.Fatalf("mês: %d %+v", res.StatusCode, m)
	}
	if res := do(t, "GET", ts.URL+"/api/fluxo/2027", tok, ""); res.StatusCode != 200 {
		t.Fatalf("ano: %d", res.StatusCode)
	}
	res = do(t, "GET", ts.URL+"/api/fluxo/2027/xlsx", tok, "")
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" {
		t.Fatalf("xlsx: %d %s", res.StatusCode, res.Header.Get("Content-Type"))
	}
	if res := do(t, "DELETE", ts.URL+"/api/lancamentos/1", tok, ""); res.StatusCode != 204 {
		t.Fatalf("excluir: %d", res.StatusCode)
	}
	if res := do(t, "GET", ts.URL+"/api/lancamentos/1", tok, ""); res.StatusCode != 404 {
		t.Fatalf("após excluir: %d", res.StatusCode)
	}
}

func TestCartoesHTTP(t *testing.T) {
	ts := newTestServer(t)
	tok := login(t, ts.URL)
	if res := do(t, "POST", ts.URL+"/api/cartoes", tok, `{"nome":"Cresol","dia_fechamento":3,"dia_vencimento":10}`); res.StatusCode != 201 {
		t.Fatalf("cartão: %d", res.StatusCode)
	}
	res := do(t, "POST", ts.URL+"/api/compras/simulacao", tok, `{"cartao_id":1,"descricao":"X","data":"2026-12-10","valor_total":-1000,"parcelas":3}`)
	var sim struct {
		PrimeiraFatura string `json:"primeira_fatura"`
		Parcelas       []struct{ Valor int64 }
	}
	json.NewDecoder(res.Body).Decode(&sim)
	if res.StatusCode != 200 || sim.PrimeiraFatura != "2027-01" || len(sim.Parcelas) != 3 || sim.Parcelas[0].Valor != -334 {
		t.Fatalf("simulação: %d %+v", res.StatusCode, sim)
	}
	if res := do(t, "POST", ts.URL+"/api/compras", tok, `{"cartao_id":1,"descricao":"X","data":"2026-12-10","valor_total":-1000,"parcelas":3}`); res.StatusCode != 201 {
		t.Fatalf("compra: %d", res.StatusCode)
	}
	if res := do(t, "GET", ts.URL+"/api/cartoes/1/faturas/2027-02", tok, ""); res.StatusCode != 200 {
		t.Fatalf("fatura: %d", res.StatusCode)
	}
	if res := do(t, "GET", ts.URL+"/api/faturas/2027-01", tok, ""); res.StatusCode != 200 {
		t.Fatalf("resumo: %d", res.StatusCode)
	}
	if res := do(t, "DELETE", ts.URL+"/api/cartoes/1", tok, ""); res.StatusCode != 409 {
		t.Fatalf("excluir com compras: %d", res.StatusCode)
	}
	if res := do(t, "GET", ts.URL+"/api/cartoes/1/faturas/xx", tok, ""); res.StatusCode != 400 {
		t.Fatalf("competência inválida: %d", res.StatusCode)
	}
}
