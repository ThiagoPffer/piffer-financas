package httpapi

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestImportacaoHTTP(t *testing.T) {
	ts := newTestServer(t)
	tok := login(t, ts.URL)
	f := excelize.NewFile()
	f.SetSheetName("Sheet1", "Fluxo 2026")
	f.SetCellValue("Fluxo 2026", "A1", "Março")
	f.SetCellValue("Fluxo 2026", "A2", "Movimentações financeiras")
	f.SetCellValue("Fluxo 2026", "A3", "Salário")
	f.SetCellValue("Fluxo 2026", "B3", 100.5)
	f.SetCellValue("Fluxo 2026", "A4", "TOTAL")
	f.SetCellValue("Fluxo 2026", "B4", 100.5)
	buf, _ := f.WriteToBuffer()
	arq := base64.StdEncoding.EncodeToString(buf.Bytes())

	res := do(t, "POST", ts.URL+"/api/importacao/analise", tok, fmt.Sprintf(`{"arquivo":%q}`, arq))
	var a struct {
		Inicio     string
		Descricoes []struct{ Chave, Tipo string }
	}
	json.NewDecoder(res.Body).Decode(&a)
	if res.StatusCode != 200 || a.Inicio != "2026-03" || len(a.Descricoes) != 1 {
		t.Fatalf("análise: %d %+v", res.StatusCode, a)
	}
	if res := do(t, "POST", ts.URL+"/api/importacao/analise", tok, `{"arquivo":"bm8="}`); res.StatusCode != 400 {
		t.Fatalf("arquivo inválido: %d", res.StatusCode)
	}
	res = do(t, "POST", ts.URL+"/api/importacao", tok, fmt.Sprintf(`{"arquivo":%q,"nome_arquivo":"Finanças.xlsx","descricoes":[{"chave":"movimentacao:salario","tipo":"avulso"}]}`, arq))
	var r struct {
		Lancamentos     int
		MesesConferidos int `json:"meses_conferidos"`
		Divergencias    []any
	}
	json.NewDecoder(res.Body).Decode(&r)
	if res.StatusCode != 201 || r.Lancamentos != 1 || r.MesesConferidos != 1 || len(r.Divergencias) != 0 {
		t.Fatalf("importar: %d %+v", res.StatusCode, r)
	}
	if res := do(t, "POST", ts.URL+"/api/importacao", tok, fmt.Sprintf(`{"arquivo":%q}`, arq)); res.StatusCode != 409 {
		t.Fatalf("reimportar: %d", res.StatusCode)
	}

	// Histórico de importações.
	res = do(t, "GET", ts.URL+"/api/importacao/historico", tok, "")
	var hs []struct {
		ID      int64
		Origem  string
		Arquivo string
	}
	json.NewDecoder(res.Body).Decode(&hs)
	if res.StatusCode != 200 || len(hs) != 1 || hs[0].Origem != "arquivo" || hs[0].Arquivo != "Finanças.xlsx" {
		t.Fatalf("histórico: %d %+v", res.StatusCode, hs)
	}
	res = do(t, "GET", fmt.Sprintf("%s/api/importacao/historico/%d", ts.URL, hs[0].ID), tok, "")
	var h struct {
		Resultado struct {
			Lancamentos int
			Avisos      []string
		}
	}
	json.NewDecoder(res.Body).Decode(&h)
	if res.StatusCode != 200 || h.Resultado.Lancamentos != 1 || h.Resultado.Avisos == nil {
		t.Fatalf("detalhe: %d %+v", res.StatusCode, h)
	}
	if res := do(t, "GET", ts.URL+"/api/importacao/historico/999", tok, ""); res.StatusCode != 404 {
		t.Fatalf("inexistente: %d", res.StatusCode)
	}

	// Sincronização: as escolhas do assistente ficam salvas; sem credenciais, não executa.
	res = do(t, "GET", ts.URL+"/api/sincronizacao", tok, "")
	var st struct {
		Disponivel bool
		Config     struct {
			PlanilhaID string `json:"planilha_id"`
			Salvas     bool   `json:"escolhas_salvas"`
		}
	}
	json.NewDecoder(res.Body).Decode(&st)
	if res.StatusCode != 200 || st.Disponivel || !st.Config.Salvas {
		t.Fatalf("status: %d %+v", res.StatusCode, st)
	}
	if res := do(t, "PUT", ts.URL+"/api/sincronizacao", tok, `{"planilha":"xyz","ativa":true}`); res.StatusCode != 400 {
		t.Fatalf("planilha inválida: %d", res.StatusCode)
	}
	res = do(t, "PUT", ts.URL+"/api/sincronizacao", tok, `{"planilha":"https://docs.google.com/spreadsheets/d/1COS7wVk1MTR8mO6e1uMHUmVlx2ywvMgbOBvmT4KbtC4/edit","ativa":true}`)
	json.NewDecoder(res.Body).Decode(&st.Config)
	if res.StatusCode != 200 || st.Config.PlanilhaID != "1COS7wVk1MTR8mO6e1uMHUmVlx2ywvMgbOBvmT4KbtC4" {
		t.Fatalf("configurar: %d %+v", res.StatusCode, st.Config)
	}
	if res := do(t, "POST", ts.URL+"/api/sincronizacao/executar", tok, ""); res.StatusCode != 409 {
		t.Fatalf("executar sem credenciais: %d", res.StatusCode)
	}
}
