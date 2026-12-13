package httpapi

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

func TestRecorrenciasHTTP(t *testing.T) {
	ts := newTestServer(t)
	tok := login(t, ts.URL)
	mes := time.Now().Format("2006-01")
	res := do(t, "POST", ts.URL+"/api/recorrencias", tok, fmt.Sprintf(`{"descricao":"Condomínio","valor":-30000,"dia":28,"inicio":%q}`, mes))
	var r struct {
		ID       int64
		Situacao string
	}
	json.NewDecoder(res.Body).Decode(&r)
	if res.StatusCode != 201 || r.Situacao != "ativa" {
		t.Fatalf("criar: %d %+v", res.StatusCode, r)
	}
	if res := do(t, "POST", ts.URL+"/api/recorrencias", tok, `{"descricao":"X","valor":-1,"dia":40,"inicio":"2027-01"}`); res.StatusCode != 400 {
		t.Fatalf("inválida: %d", res.StatusCode)
	}
	res = do(t, "GET", ts.URL+"/api/recorrencias", tok, "")
	var lista struct{ Recorrencias []struct{ ID int64 } }
	json.NewDecoder(res.Body).Decode(&lista)
	if res.StatusCode != 200 || len(lista.Recorrencias) != 1 {
		t.Fatalf("listar: %d %+v", res.StatusCode, lista)
	}
	res = do(t, "GET", ts.URL+"/api/recorrencias/proximas?limite=3", tok, "")
	var px struct{ Lancamentos []struct{ Previsto bool } }
	json.NewDecoder(res.Body).Decode(&px)
	if res.StatusCode != 200 || len(px.Lancamentos) != 3 {
		t.Fatalf("próximas: %d %+v", res.StatusCode, px)
	}
	if res := do(t, "PUT", fmt.Sprintf("%s/api/recorrencias/%d", ts.URL, r.ID), tok, `{"descricao":"Condomínio","valor":-32000,"dia":10,"a_partir_de":"2000-01"}`); res.StatusCode != 400 {
		t.Fatalf("mudança no passado: %d", res.StatusCode)
	}
	if res := do(t, "PUT", fmt.Sprintf("%s/api/recorrencias/%d", ts.URL, r.ID), tok, `{"descricao":"Condomínio","valor":-32000,"dia":10}`); res.StatusCode != 200 {
		t.Fatalf("alterar: %d", res.StatusCode)
	}
	for _, acao := range []string{"pausar", "reativar", "encerrar"} {
		if res := do(t, "POST", fmt.Sprintf("%s/api/recorrencias/%d/%s", ts.URL, r.ID, acao), tok, ""); res.StatusCode != 200 {
			t.Fatalf("%s: %d", acao, res.StatusCode)
		}
	}
	if res := do(t, "DELETE", fmt.Sprintf("%s/api/recorrencias/%d", ts.URL, r.ID), tok, ""); res.StatusCode != 204 {
		t.Fatalf("excluir: %d", res.StatusCode)
	}
	if res := do(t, "GET", fmt.Sprintf("%s/api/recorrencias/%d", ts.URL, r.ID), tok, ""); res.StatusCode != 404 {
		t.Fatalf("depois de excluir: %d", res.StatusCode)
	}
}
