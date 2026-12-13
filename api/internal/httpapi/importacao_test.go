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
	res = do(t, "POST", ts.URL+"/api/importacao", tok, fmt.Sprintf(`{"arquivo":%q,"descricoes":[{"chave":"movimentacao:salario","tipo":"avulso"}]}`, arq))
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
}
