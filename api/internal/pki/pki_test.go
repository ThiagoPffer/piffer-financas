package pki

import (
	"context"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"software.sslmate.com/src/go-pkcs12"

	"github.com/ThiagoPffer/piffer-financas/api/internal/db"
)

func TestPKI(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	conn, err := db.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := db.Migrate(ctx, conn); err != nil {
		t.Fatal(err)
	}
	p := New(filepath.Join(dir, "pki"), conn)
	if _, err := p.Emitir(ctx, "notebook", 30); !errors.Is(err, ErrSemCA) {
		t.Fatalf("sem CA: %v", err)
	}
	if err := p.Init("CA teste"); err != nil {
		t.Fatal(err)
	}
	if err := p.Init("CA teste"); !errors.Is(err, ErrCAExiste) {
		t.Fatalf("init de novo: %v", err)
	}
	if st, _ := os.Stat(filepath.Join(p.Dir, ArqCAKey)); st.Mode().Perm() != 0o600 {
		t.Fatalf("permissão da chave: %v", st.Mode())
	}
	if _, err := p.Emitir(ctx, "nome com espaço", 30); err == nil {
		t.Fatal("nome inválido deveria falhar")
	}
	e, err := p.Emitir(ctx, "notebook-thiago", 730)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(e.Arquivo)
	_, leaf, chain, err := pkcs12.DecodeChain(b, e.Senha)
	if err != nil {
		t.Fatal(err)
	}
	ca, _, _ := p.carregarCA()
	pool := x509.NewCertPool()
	pool.AddCert(ca)
	if _, err := leaf.Verify(x509.VerifyOptions{Roots: pool, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}}); err != nil {
		t.Fatalf("cadeia: %v", err)
	}
	if len(chain) != 1 || leaf.Subject.CommonName != "notebook-thiago" || Serial(leaf.SerialNumber) != e.Serial {
		t.Fatalf("certificado: %+v", leaf.Subject)
	}
	outro, _ := p.Emitir(ctx, "celular", 30)

	if rev, _ := Revogado(ctx, conn, e.Serial); rev {
		t.Fatal("não deveria estar revogado")
	}
	if n, err := p.Revogar(ctx, "notebook-thiago"); err != nil || n != 1 {
		t.Fatalf("revogar: %d %v", n, err)
	}
	if _, err := p.Revogar(ctx, "notebook-thiago"); !errors.Is(err, ErrNaoEncontrado) {
		t.Fatalf("revogar de novo: %v", err)
	}
	if rev, _ := Revogado(ctx, conn, "00"+e.Serial); !rev {
		t.Fatal("deveria estar revogado (com zeros à esquerda, como o nginx pode mandar)")
	}
	crlPEM, _ := os.ReadFile(filepath.Join(p.Dir, ArqCRL))
	blk, _ := pem.Decode(crlPEM)
	crl, err := x509.ParseRevocationList(blk.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	if err := crl.CheckSignatureFrom(ca); err != nil {
		t.Fatal(err)
	}
	if len(crl.RevokedCertificateEntries) != 1 || Serial(crl.RevokedCertificateEntries[0].SerialNumber) != e.Serial {
		t.Fatalf("CRL: %+v", crl.RevokedCertificateEntries)
	}
	ds, _ := p.Listar(ctx)
	if len(ds) != 2 || ds[0].Nome != "celular" || ds[0].Serial != outro.Serial || ds[1].RevogadoEm == nil {
		t.Fatalf("listar: %+v", ds)
	}
}
