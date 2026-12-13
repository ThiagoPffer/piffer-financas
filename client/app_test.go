package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ThiagoPffer/piffer-financas/client/internal/secrets"
	"github.com/ThiagoPffer/piffer-financas/client/internal/settings"
)

func fakeAPI(validToken *string) *httptest.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]string{"status": "ok", "version": "test"})
	})
	mux.HandleFunc("POST /api/auth/login", func(w http.ResponseWriter, r *http.Request) {
		*validToken = "tok-novo"
		json.NewEncoder(w).Encode(map[string]any{"token": *validToken, "expira_em": time.Now()})
	})
	mux.HandleFunc("GET /api/auth/me", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+*validToken {
			w.WriteHeader(401)
			json.NewEncoder(w).Encode(map[string]string{"error": "unauthorized", "message": "x"})
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"login": "thiago", "sessao_expira_dias_sem_uso": 7})
	})
	return httptest.NewServer(mux)
}

func TestFluxoApp(t *testing.T) {
	var token string
	ts := fakeAPI(&token)
	defer ts.Close()

	sec := &secrets.Memory{}
	app := NewApp(&settings.Store{Dir: t.TempDir()}, sec)
	var eventos []string
	app.emit = func(ev string) { eventos = append(eventos, ev) }

	st, err := app.Status()
	if err != nil || st.Servidor.OK || st.Servidor.CodErro != "nao_configurado" {
		t.Fatalf("sem servidor: %+v %v", st, err)
	}
	if err := app.SalvarServidor("http://exemplo.com", "pc"); err == nil || !strings.Contains(err.Error(), "https") {
		t.Fatalf("aceitou http remoto: %v", err)
	}
	if err := app.SalvarServidor(strings.Replace(ts.URL, "127.0.0.1", "localhost", 1)+"/", "pc"); err != nil {
		t.Fatal(err)
	}
	if st, _ = app.Status(); !st.Servidor.OK || st.Servidor.Versao != "test" || st.Dispositivo != "pc" {
		t.Fatalf("status: %+v", st)
	}

	if me, err := app.Entrar("thiago", "x", true); err != nil || me.Login != "thiago" {
		t.Fatalf("entrar: %+v %v", me, err)
	}
	if v, _ := sec.Get(secrets.KeyToken); v != "tok-novo" {
		t.Fatal("token não foi guardado com manter=true")
	}

	// Novo app (reabertura) retoma a sessão com o token guardado.
	app2 := NewApp(app.settings, sec)
	if me, err := app2.Retomar(); err != nil || me == nil {
		t.Fatalf("retomar: %v %v", me, err)
	}

	// Sessão expira no servidor: evento e token apagado.
	token = "outro"
	app2.emit = func(ev string) { eventos = append(eventos, ev) }
	if _, err := app2.UsuarioAtual(); err == nil {
		t.Fatal("esperava 401")
	}
	if len(eventos) != 1 || eventos[0] != EventoSessaoExpirada {
		t.Fatalf("eventos=%v", eventos)
	}
	if _, err := sec.Get(secrets.KeyToken); err == nil {
		t.Fatal("token deveria ter sido apagado")
	}
}

func TestLerPlanilha(t *testing.T) {
	dir := t.TempDir()
	p := dir + "/Finanças.xlsx"
	if err := os.WriteFile(p, []byte("abc"), 0o600); err != nil {
		t.Fatal(err)
	}
	pl, err := lerPlanilha(p)
	if err != nil || pl.Nome != "Finanças.xlsx" || pl.Tamanho != 3 || pl.Base64 != "YWJj" {
		t.Fatalf("%v %+v", err, pl)
	}
	if filepathBase(`C:\apps\Finanças.xlsx`) != "Finanças.xlsx" {
		t.Fatal("separador do Windows")
	}
	if _, err := lerPlanilha(dir + "/nao-existe.xlsx"); err == nil {
		t.Fatal("arquivo ausente deveria falhar")
	}
}
