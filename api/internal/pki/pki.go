// Package pki mantém a autoridade certificadora dos dispositivos (mTLS):
// emite certificados de cliente em .p12, revoga e gera a CRL lida pelo nginx.
package pki

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"software.sslmate.com/src/go-pkcs12"
)

// Arquivos dentro do diretório da PKI.
const (
	ArqCAKey  = "ca.key"
	ArqCACert = "ca.crt"
	ArqCRL    = "crl.pem"
	DirEmit   = "emitidos"
)

// ValidadeCRL: o nginx recusa CRL vencida, então ela vale bastante e é
// regerada a cada revogação (e pelo comando "pki crl").
const ValidadeCRL = 5 * 365 * 24 * time.Hour

var (
	ErrSemCA         = errors.New("CA não encontrada: rode \"api pki init\" primeiro")
	ErrCAExiste      = errors.New("CA já existe neste diretório")
	ErrNaoEncontrado = errors.New("dispositivo não encontrado")
	reNome           = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{1,62}$`)
)

// PKI opera sobre um diretório e o banco (tabela dispositivo).
type PKI struct {
	Dir string
	DB  *sql.DB
	Now func() time.Time
}

// New cria a PKI.
func New(dir string, db *sql.DB) *PKI { return &PKI{Dir: dir, DB: db, Now: time.Now} }

func (p *PKI) caminho(n string) string { return filepath.Join(p.Dir, n) }

func serialAleatorio() (*big.Int, error) {
	return rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
}

// Serial no formato do $ssl_client_serial do nginx (hexadecimal maiúsculo).
func Serial(n *big.Int) string { return strings.ToUpper(n.Text(16)) }

// Init cria a CA (ECDSA P-256, 10 anos) e uma CRL vazia.
func (p *PKI) Init(nome string) error {
	if _, err := os.Stat(p.caminho(ArqCAKey)); err == nil {
		return ErrCAExiste
	}
	// O diretório é lido pelo nginx (ca.crt, crl.pem); a chave e os .p12 não.
	if err := os.MkdirAll(p.Dir, 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(p.caminho(DirEmit), 0o700); err != nil {
		return err
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	sn, err := serialAleatorio()
	if err != nil {
		return err
	}
	agora := p.Now()
	tpl := &x509.Certificate{
		SerialNumber:          sn,
		Subject:               pkix.Name{CommonName: nome, Organization: []string{"piffer-financas"}},
		NotBefore:             agora.Add(-time.Hour),
		NotAfter:              agora.AddDate(10, 0, 0),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
		MaxPathLenZero:        true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		return err
	}
	kder, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return err
	}
	if err := escrever(p.caminho(ArqCAKey), "EC PRIVATE KEY", kder, 0o600); err != nil {
		return err
	}
	if err := escrever(p.caminho(ArqCACert), "CERTIFICATE", der, 0o644); err != nil {
		return err
	}
	return p.GerarCRL(context.Background())
}

func escrever(path, tipo string, der []byte, modo os.FileMode) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, pem.EncodeToMemory(&pem.Block{Type: tipo, Bytes: der}), modo); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func lerPEM(path string) ([]byte, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrSemCA
		}
		return nil, err
	}
	blk, _ := pem.Decode(b)
	if blk == nil {
		return nil, fmt.Errorf("%s não está em PEM", path)
	}
	return blk.Bytes, nil
}

func (p *PKI) carregarCA() (*x509.Certificate, *ecdsa.PrivateKey, error) {
	cder, err := lerPEM(p.caminho(ArqCACert))
	if err != nil {
		return nil, nil, err
	}
	kder, err := lerPEM(p.caminho(ArqCAKey))
	if err != nil {
		return nil, nil, err
	}
	cert, err := x509.ParseCertificate(cder)
	if err != nil {
		return nil, nil, err
	}
	key, err := x509.ParseECPrivateKey(kder)
	if err != nil {
		return nil, nil, err
	}
	return cert, key, nil
}

// Emitido descreve um certificado recém-emitido.
type Emitido struct {
	Dispositivo
	Arquivo string // caminho do .p12
	Senha   string // senha do .p12 (mostrada uma vez)
}

// Dispositivo é um certificado registrado.
type Dispositivo struct {
	ID         int64   `json:"id"`
	Nome       string  `json:"nome"`
	Serial     string  `json:"serial"`
	Impressao  string  `json:"impressao"`
	EmitidoEm  string  `json:"emitido_em"`
	ExpiraEm   string  `json:"expira_em"`
	RevogadoEm *string `json:"revogado_em"`
	// UltimoAcesso: última requisição com este certificado (gravada no máximo a cada IntervaloAcesso).
	UltimoAcesso *string `json:"ultimo_acesso"`
}

// IntervaloAcesso evita uma escrita no banco a cada requisição.
const IntervaloAcesso = 5 * time.Minute

// Emitir cria o certificado de cliente do dispositivo e o .p12 com senha aleatória.
func (p *PKI) Emitir(ctx context.Context, nome string, dias int) (Emitido, error) {
	if !reNome.MatchString(nome) {
		return Emitido{}, fmt.Errorf("nome inválido %q: use letras, números, ponto, hífen ou sublinhado (2 a 63)", nome)
	}
	if dias < 1 || dias > 3650 {
		return Emitido{}, fmt.Errorf("validade deve ser de 1 a 3650 dias")
	}
	ca, caKey, err := p.carregarCA()
	if err != nil {
		return Emitido{}, err
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return Emitido{}, err
	}
	sn, err := serialAleatorio()
	if err != nil {
		return Emitido{}, err
	}
	agora := p.Now().UTC()
	tpl := &x509.Certificate{
		SerialNumber: sn,
		Subject:      pkix.Name{CommonName: nome, Organization: []string{"piffer-financas"}},
		NotBefore:    agora.Add(-time.Hour),
		NotAfter:     agora.AddDate(0, 0, dias),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, ca, &key.PublicKey, caKey)
	if err != nil {
		return Emitido{}, err
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return Emitido{}, err
	}
	senhaBytes := make([]byte, 15)
	if _, err := rand.Read(senhaBytes); err != nil {
		return Emitido{}, err
	}
	senha := base64.RawURLEncoding.EncodeToString(senhaBytes)
	p12, err := pkcs12.Modern.Encode(key, cert, []*x509.Certificate{ca}, senha)
	if err != nil {
		return Emitido{}, err
	}
	soma := sha256.Sum256(der)
	d := Dispositivo{Nome: nome, Serial: Serial(sn), Impressao: hex.EncodeToString(soma[:]),
		EmitidoEm: agora.Format(time.RFC3339), ExpiraEm: cert.NotAfter.UTC().Format(time.RFC3339)}
	if err := os.MkdirAll(p.caminho(DirEmit), 0o700); err != nil {
		return Emitido{}, err
	}
	arq := p.caminho(filepath.Join(DirEmit, fmt.Sprintf("%s-%s.p12", nome, agora.Format("20060102"))))
	if err := os.WriteFile(arq, p12, 0o600); err != nil {
		return Emitido{}, err
	}
	res, err := p.DB.ExecContext(ctx, `INSERT INTO dispositivo(nome, serial, impressao, emitido_em, expira_em) VALUES (?, ?, ?, ?, ?)`,
		d.Nome, d.Serial, d.Impressao, d.EmitidoEm, d.ExpiraEm)
	if err != nil {
		os.Remove(arq)
		return Emitido{}, err
	}
	d.ID, _ = res.LastInsertId()
	return Emitido{Dispositivo: d, Arquivo: arq, Senha: senha}, nil
}

// Listar devolve todos os dispositivos, do mais recente ao mais antigo.
func (p *PKI) Listar(ctx context.Context) ([]Dispositivo, error) {
	rows, err := p.DB.QueryContext(ctx, `SELECT id, nome, serial, impressao, emitido_em, expira_em, revogado_em, ultimo_acesso FROM dispositivo ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Dispositivo{}
	for rows.Next() {
		var d Dispositivo
		if err := rows.Scan(&d.ID, &d.Nome, &d.Serial, &d.Impressao, &d.EmitidoEm, &d.ExpiraEm, &d.RevogadoEm, &d.UltimoAcesso); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// RevogarID revoga um certificado pelo id e regera a CRL.
func (p *PKI) RevogarID(ctx context.Context, id int64) error {
	res, err := p.DB.ExecContext(ctx, `UPDATE dispositivo SET revogado_em = ? WHERE id = ? AND revogado_em IS NULL`,
		p.Now().UTC().Format(time.RFC3339), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNaoEncontrado
	}
	return p.GerarCRL(ctx)
}

// Revogar marca os certificados ativos do dispositivo (por nome ou serial) e regera a CRL.
// Devolve quantos foram revogados.
func (p *PKI) Revogar(ctx context.Context, nomeOuSerial string) (int, error) {
	agora := p.Now().UTC().Format(time.RFC3339)
	res, err := p.DB.ExecContext(ctx, `UPDATE dispositivo SET revogado_em = ? WHERE revogado_em IS NULL AND (nome = ? COLLATE NOCASE OR serial = ? COLLATE NOCASE)`,
		agora, nomeOuSerial, nomeOuSerial)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return 0, ErrNaoEncontrado
	}
	return int(n), p.GerarCRL(ctx)
}

// GerarCRL escreve crl.pem com todos os seriais revogados.
func (p *PKI) GerarCRL(ctx context.Context) error {
	ca, caKey, err := p.carregarCA()
	if err != nil {
		return err
	}
	rows, err := p.DB.QueryContext(ctx, `SELECT serial, revogado_em FROM dispositivo WHERE revogado_em IS NOT NULL ORDER BY id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	var revogados []x509.RevocationListEntry
	for rows.Next() {
		var s, quando string
		if err := rows.Scan(&s, &quando); err != nil {
			return err
		}
		n, ok := new(big.Int).SetString(s, 16)
		if !ok {
			return fmt.Errorf("serial inválido no banco: %q", s)
		}
		t, _ := time.Parse(time.RFC3339, quando)
		revogados = append(revogados, x509.RevocationListEntry{SerialNumber: n, RevocationTime: t})
	}
	if err := rows.Err(); err != nil {
		return err
	}
	agora := p.Now()
	der, err := x509.CreateRevocationList(rand.Reader, &x509.RevocationList{
		Number:                    big.NewInt(agora.Unix()),
		ThisUpdate:                agora.Add(-time.Minute),
		NextUpdate:                agora.Add(ValidadeCRL),
		RevokedCertificateEntries: revogados,
	}, ca, caKey)
	if err != nil {
		return err
	}
	return escrever(p.caminho(ArqCRL), "X509 CRL", der, 0o644)
}

// Revogado diz se o serial (formato do nginx) está revogado. Serial desconhecido não é revogado:
// a validade do certificado é conferida pelo nginx contra a CA.
func Revogado(ctx context.Context, db *sql.DB, serial string) (bool, error) {
	var n int
	err := db.QueryRowContext(ctx, `SELECT COUNT(1) FROM dispositivo WHERE serial = ? COLLATE NOCASE AND revogado_em IS NOT NULL`,
		NormalizarSerial(serial)).Scan(&n)
	return n > 0, err
}

// NormalizarSerial deixa o serial do nginx no formato gravado (hexadecimal maiúsculo sem zeros à esquerda).
func NormalizarSerial(serial string) string {
	return strings.ToUpper(strings.TrimLeft(strings.TrimSpace(serial), "0"))
}

// RegistrarAcesso grava o último acesso do certificado, no máximo a cada IntervaloAcesso.
func RegistrarAcesso(ctx context.Context, db *sql.DB, serial string, agora time.Time) error {
	a := agora.UTC()
	_, err := db.ExecContext(ctx, `UPDATE dispositivo SET ultimo_acesso = ? WHERE serial = ? COLLATE NOCASE AND (ultimo_acesso IS NULL OR ultimo_acesso < ?)`,
		a.Format(time.RFC3339), NormalizarSerial(serial), a.Add(-IntervaloAcesso).Format(time.RFC3339))
	return err
}
