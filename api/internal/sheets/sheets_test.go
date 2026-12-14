package sheets

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func credTeste(t *testing.T, tokenURL string) *Credenciais {
	t.Helper()
	k, _ := rsa.GenerateKey(rand.Reader, 2048)
	der, _ := x509.MarshalPKCS8PrivateKey(k)
	pemKey := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
	b, _ := json.Marshal(map[string]string{"type": "service_account", "client_email": "sinc@proj.iam.gserviceaccount.com", "private_key": pemKey, "token_uri": tokenURL})
	c, err := ParseCredenciais(b)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestClienteExporta(t *testing.T) {
	tokens := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/token":
			r.ParseForm()
			parts := strings.Split(r.Form.Get("assertion"), ".")
			if r.Form.Get("grant_type") != "urn:ietf:params:oauth:grant-type:jwt-bearer" || len(parts) != 3 {
				http.Error(w, "bad", 400)
				return
			}
			tokens++
			json.NewEncoder(w).Encode(map[string]any{"access_token": "tok", "expires_in": 3600})
		case r.Header.Get("Authorization") != "Bearer tok":
			http.Error(w, "unauth", 401)
		case r.URL.Path == "/drive/files/ABCDEFGHIJKLMNOPQRSTUVWXYZ":
			json.NewEncoder(w).Encode(map[string]string{"name": "Finanças (cloud)", "version": "42", "modifiedTime": "2026-12-14T01:04:23Z"})
		case r.URL.Path == "/drive/files/ABCDEFGHIJKLMNOPQRSTUVWXYZ/export":
			if !strings.Contains(r.URL.Query().Get("mimeType"), "spreadsheetml") {
				http.Error(w, "mime", 400)
				return
			}
			w.Write([]byte("xlsx-bytes"))
		default:
			http.Error(w, "not found", 404)
		}
	}))
	defer srv.Close()
	c := Novo(credTeste(t, srv.URL+"/token"))
	c.DriveURL = srv.URL + "/drive"
	ctx := context.Background()
	i, err := c.Versao(ctx, "ABCDEFGHIJKLMNOPQRSTUVWXYZ")
	if err != nil || i.Versao != "42" || i.Nome != "Finanças (cloud)" {
		t.Fatalf("versão: %v %+v", err, i)
	}
	b, err := c.Exportar(ctx, "ABCDEFGHIJKLMNOPQRSTUVWXYZ")
	if err != nil || string(b) != "xlsx-bytes" {
		t.Fatalf("exportar: %v %q", err, b)
	}
	if tokens != 1 {
		t.Fatalf("token deveria ser reaproveitado: %d pedidos", tokens)
	}
	if _, err := c.Versao(ctx, "OUTRAPLANILHAXXXXXXXXXXX"); !errors.Is(err, ErrSemAcesso) {
		t.Fatalf("sem acesso: %v", err)
	}
	c.Now = func() time.Time { return time.Now().Add(2 * time.Hour) }
	c.Versao(ctx, "ABCDEFGHIJKLMNOPQRSTUVWXYZ")
	if tokens != 2 {
		t.Fatal("token expirado deveria ser renovado")
	}
}

func TestCredenciaisInvalidas(t *testing.T) {
	for _, b := range []string{`{}`, `{"type":"authorized_user"}`, `{"type":"service_account","client_email":"x","private_key":"nao pem"}`, `nada`} {
		if _, err := ParseCredenciais([]byte(b)); err == nil {
			t.Fatalf("deveria falhar: %s", b)
		}
	}
}

func TestExtrairID(t *testing.T) {
	id := "1COS7wVk1MTR8mO6e1uMHUmVlx2ywvMgbOBvmT4KbtC4"
	for _, in := range []string{id, "https://docs.google.com/spreadsheets/d/" + id + "/edit?gid=0#gid=0", "  " + id + " "} {
		if got, ok := ExtrairID(in); !ok || got != id {
			t.Fatalf("%q → %q %v", in, got, ok)
		}
	}
	if _, ok := ExtrairID("https://exemplo.com/x"); ok {
		t.Fatal("link inválido aceito")
	}
}
