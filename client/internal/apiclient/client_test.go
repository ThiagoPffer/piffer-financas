package apiclient

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"software.sslmate.com/src/go-pkcs12"
)

// mtlsServer sobe um servidor HTTPS que exige certificado assinado pela CA de teste.
func mtlsServer(t *testing.T, h http.Handler) (*httptest.Server, *x509.Certificate, *ecdsa.PrivateKey) {
	t.Helper()
	caKey, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	caTpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "CA teste"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign,
	}
	caDER, _ := x509.CreateCertificate(rand.Reader, caTpl, caTpl, &caKey.PublicKey, caKey)
	ca, _ := x509.ParseCertificate(caDER)
	pool := x509.NewCertPool()
	pool.AddCert(ca)

	ts := httptest.NewUnstartedServer(h)
	ts.TLS = &tls.Config{ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: pool}
	ts.StartTLS()
	t.Cleanup(ts.Close)
	return ts, ca, caKey
}

func clientP12(t *testing.T, ca *x509.Certificate, caKey *ecdsa.PrivateKey, senha string) []byte {
	t.Helper()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tpl := &x509.Certificate{
		SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: "notebook-thiago"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}, KeyUsage: x509.KeyUsageDigitalSignature,
	}
	der, _ := x509.CreateCertificate(rand.Reader, tpl, ca, &key.PublicKey, caKey)
	leaf, _ := x509.ParseCertificate(der)
	p12, err := pkcs12.Modern.Encode(key, leaf, []*x509.Certificate{ca}, senha)
	if err != nil {
		t.Fatal(err)
	}
	return p12
}

func fakeAPI() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]string{"status": "ok", "version": "v0.1.0"})
	})
	mux.HandleFunc("POST /api/auth/login", func(w http.ResponseWriter, r *http.Request) {
		var in map[string]string
		json.NewDecoder(r.Body).Decode(&in)
		if in["senha"] != "certa" {
			w.WriteHeader(401)
			json.NewEncoder(w).Encode(map[string]any{"error": "invalid_credentials", "message": "x", "tentativas_restantes": 3})
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"token": "tok", "expira_em": time.Now()})
	})
	mux.HandleFunc("GET /api/auth/me", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			w.WriteHeader(401)
			json.NewEncoder(w).Encode(map[string]string{"error": "unauthorized", "message": "x"})
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"login": "thiago", "sessao_expira_dias_sem_uso": 7})
	})
	return mux
}

func TestMTLS(t *testing.T) {
	ts, ca, caKey := mtlsServer(t, fakeAPI())
	roots := x509.NewCertPool()
	roots.AddCert(ts.Certificate())
	ctx := context.Background()

	// Sem certificado de cliente: erro de certificado.
	c, err := New(Options{BaseURL: ts.URL, RootCAs: roots})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Health(ctx)
	var apiErr *Error
	if !errors.As(err, &apiErr) || apiErr.Code != CodeCertificate {
		t.Fatalf("sem certificado: %v", err)
	}

	// Senha errada do .p12.
	p12 := clientP12(t, ca, caKey, "senha-p12")
	if _, _, err := LoadCertificate(p12, "errada"); err == nil {
		t.Fatal("aceitou senha errada do .p12")
	}
	cert, info, err := LoadCertificate(p12, "senha-p12")
	if err != nil {
		t.Fatal(err)
	}
	if info.Subject != "notebook-thiago" || len(info.Fingerprint) != 64 {
		t.Fatalf("info=%+v", info)
	}

	c, _ = New(Options{BaseURL: ts.URL, RootCAs: roots, Cert: &cert})
	h, err := c.Health(ctx)
	if err != nil || h.Version != "v0.1.0" {
		t.Fatalf("health: %+v %v", h, err)
	}

	_, err = c.Login(ctx, "thiago", "errada", "pc")
	if !errors.As(err, &apiErr) || apiErr.Status != 401 || apiErr.TentativasRestantes == nil || *apiErr.TentativasRestantes != 3 {
		t.Fatalf("login errado: %v", err)
	}
	if _, err := c.Me(ctx); !errors.As(err, &apiErr) || apiErr.Status != 401 {
		t.Fatalf("me sem token: %v", err)
	}
	if _, err := c.Login(ctx, "thiago", "certa", "pc"); err != nil {
		t.Fatal(err)
	}
	me, err := c.Me(ctx)
	if err != nil || me.Login != "thiago" || me.SessaoDias != 7 {
		t.Fatalf("me: %+v %v", me, err)
	}
}

func TestOffline(t *testing.T) {
	c, _ := New(Options{BaseURL: "https://127.0.0.1:1", Timeout: 2 * time.Second})
	_, err := c.Health(context.Background())
	var apiErr *Error
	if !errors.As(err, &apiErr) || apiErr.Code != CodeOffline {
		t.Fatalf("offline: %v", err)
	}
}

func TestURLInvalida(t *testing.T) {
	if _, err := New(Options{BaseURL: "ftp://x"}); err == nil {
		t.Fatal("aceitou URL inválida")
	}
}
