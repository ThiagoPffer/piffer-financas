// Package sheets baixa a planilha do Google Sheets como .xlsx pela API do Drive,
// autenticando com uma conta de serviço (JWT assinado com a chave dela).
package sheets

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	escopo   = "https://www.googleapis.com/auth/drive.readonly"
	mimeXLSX = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	// limiteArquivo: o Drive exporta até 10 MB.
	limiteArquivo = 16 << 20
)

// Credenciais é o JSON da conta de serviço baixado no Google Cloud.
type Credenciais struct {
	Tipo     string `json:"type"`
	Email    string `json:"client_email"`
	ChavePEM string `json:"private_key"`
	TokenURI string `json:"token_uri"`
	chave    *rsa.PrivateKey
}

// LerCredenciais abre o JSON da conta de serviço.
func LerCredenciais(caminho string) (*Credenciais, error) {
	b, err := os.ReadFile(caminho)
	if err != nil {
		return nil, err
	}
	return ParseCredenciais(b)
}

// ParseCredenciais valida o JSON e a chave privada.
func ParseCredenciais(b []byte) (*Credenciais, error) {
	var c Credenciais
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, fmt.Errorf("credenciais do Google inválidas: %w", err)
	}
	if c.Tipo != "service_account" || c.Email == "" || c.ChavePEM == "" {
		return nil, errors.New("credenciais do Google: esperado o JSON de uma conta de serviço (type service_account)")
	}
	if c.TokenURI == "" {
		c.TokenURI = "https://oauth2.googleapis.com/token"
	}
	blk, _ := pem.Decode([]byte(c.ChavePEM))
	if blk == nil {
		return nil, errors.New("credenciais do Google: private_key não é PEM")
	}
	k, err := x509.ParsePKCS8PrivateKey(blk.Bytes)
	if err != nil {
		return nil, fmt.Errorf("credenciais do Google: chave privada: %w", err)
	}
	rk, ok := k.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("credenciais do Google: chave privada não é RSA")
	}
	c.chave = rk
	return &c, nil
}

// Cliente fala com o Drive. DriveURL pode ser trocado nos testes.
type Cliente struct {
	Cred     *Credenciais
	HTTP     *http.Client
	DriveURL string
	Now      func() time.Time

	mu     sync.Mutex
	token  string
	expira time.Time
}

// Novo cria o cliente com os padrões do Google.
func Novo(c *Credenciais) *Cliente {
	return &Cliente{Cred: c, HTTP: &http.Client{Timeout: 60 * time.Second}, DriveURL: "https://www.googleapis.com/drive/v3", Now: time.Now}
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

// jwt monta a asserção assinada (RS256) pedida pelo fluxo de conta de serviço.
func (c *Cliente) jwt() (string, error) {
	agora := c.Now()
	cab, _ := json.Marshal(map[string]string{"alg": "RS256", "typ": "JWT"})
	corpo, _ := json.Marshal(map[string]any{
		"iss": c.Cred.Email, "scope": escopo, "aud": c.Cred.TokenURI,
		"iat": agora.Unix(), "exp": agora.Add(time.Hour).Unix(),
	})
	msg := b64(cab) + "." + b64(corpo)
	h := sha256.Sum256([]byte(msg))
	sig, err := rsa.SignPKCS1v15(rand.Reader, c.Cred.chave, crypto.SHA256, h[:])
	if err != nil {
		return "", err
	}
	return msg + "." + b64(sig), nil
}

func (c *Cliente) obterToken(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.token != "" && c.Now().Before(c.expira.Add(-time.Minute)) {
		return c.token, nil
	}
	a, err := c.jwt()
	if err != nil {
		return "", err
	}
	form := url.Values{"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"}, "assertion": {a}}
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, c.Cred.TokenURI, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", fmt.Errorf("token do Google: %w", err)
	}
	defer resp.Body.Close()
	var t struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
		Erro        string `json:"error_description"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&t)
	if resp.StatusCode != http.StatusOK || t.AccessToken == "" {
		return "", fmt.Errorf("token do Google recusado (HTTP %d): %s", resp.StatusCode, t.Erro)
	}
	c.token, c.expira = t.AccessToken, c.Now().Add(time.Duration(t.ExpiresIn)*time.Second)
	return c.token, nil
}

// ErrSemAcesso: a planilha não existe ou não foi compartilhada com a conta de serviço.
var ErrSemAcesso = errors.New("planilha não encontrada ou não compartilhada com a conta de serviço")

func (c *Cliente) get(ctx context.Context, caminho string, limite int64) ([]byte, error) {
	tok, err := c.obterToken(ctx)
	if err != nil {
		return nil, err
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, c.DriveURL+caminho, nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("Google Drive: %w", err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, limite+1))
	if err != nil {
		return nil, err
	}
	switch {
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusForbidden:
		return nil, ErrSemAcesso
	case resp.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("Google Drive respondeu HTTP %d: %s", resp.StatusCode, bytes.TrimSpace(b[:min(len(b), 300)]))
	case int64(len(b)) > limite:
		return nil, errors.New("planilha exportada maior que o limite")
	}
	return b, nil
}

// Info é o que a sincronização usa para saber se a planilha mudou.
type Info struct {
	Nome       string `json:"name"`
	Versao     string `json:"version"`
	Modificada string `json:"modifiedTime"`
}

// Versao lê nome, versão e data da última alteração da planilha.
func (c *Cliente) Versao(ctx context.Context, id string) (Info, error) {
	b, err := c.get(ctx, "/files/"+url.PathEscape(id)+"?fields=name,version,modifiedTime&supportsAllDrives=true", 1<<20)
	if err != nil {
		return Info{}, err
	}
	var i Info
	if err := json.Unmarshal(b, &i); err != nil {
		return Info{}, err
	}
	return i, nil
}

// Exportar baixa a planilha como .xlsx (valores calculados e fórmulas, como o download manual).
func (c *Cliente) Exportar(ctx context.Context, id string) ([]byte, error) {
	return c.get(ctx, "/files/"+url.PathEscape(id)+"/export?mimeType="+url.QueryEscape(mimeXLSX), limiteArquivo)
}

var reID = regexp.MustCompile(`/spreadsheets/d/([A-Za-z0-9_-]{20,})`)
var reSoID = regexp.MustCompile(`^[A-Za-z0-9_-]{20,}$`)

// ExtrairID aceita o link da planilha ou só o id.
func ExtrairID(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if m := reID.FindStringSubmatch(s); m != nil {
		return m[1], true
	}
	if reSoID.MatchString(s) {
		return s, true
	}
	return "", false
}
