// Package apiclient fala com a API de finanças por HTTPS com certificado de
// cliente (mTLS) e token de sessão.
package apiclient

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"software.sslmate.com/src/go-pkcs12"
)

// Error é um erro devolvido pela API ou de conexão, no formato enviado ao front.
type Error struct {
	Status              int        `json:"status"`
	Code                string     `json:"error"`
	Message             string     `json:"message"`
	TentativasRestantes *int       `json:"tentativas_restantes,omitempty"`
	BloqueadoAte        *time.Time `json:"bloqueado_ate,omitempty"`
}

func (e *Error) Error() string {
	b, _ := json.Marshal(e)
	return string(b)
}

// Códigos de erro gerados pelo próprio cliente (Status 0).
const (
	CodeOffline     = "offline"     // servidor inacessível
	CodeCertificate = "certificado" // handshake TLS recusado (certificado ausente/inválido)
	CodeNotConfig   = "nao_configurado"
)

// CertInfo descreve o certificado do dispositivo.
type CertInfo struct {
	Subject     string    `json:"subject"`
	NotAfter    time.Time `json:"not_after"`
	Fingerprint string    `json:"fingerprint"`
}

// LoadCertificate decodifica um .p12 (chave + certificado + cadeia).
func LoadCertificate(p12 []byte, password string) (tls.Certificate, CertInfo, error) {
	key, leaf, chain, err := pkcs12.DecodeChain(p12, password)
	if err != nil {
		return tls.Certificate{}, CertInfo{}, fmt.Errorf("certificado ou senha inválidos: %w", err)
	}
	c := tls.Certificate{PrivateKey: key, Leaf: leaf, Certificate: [][]byte{leaf.Raw}}
	for _, ca := range chain {
		c.Certificate = append(c.Certificate, ca.Raw)
	}
	return c, Info(leaf), nil
}

// Info resume um certificado X.509.
func Info(leaf *x509.Certificate) CertInfo {
	sum := sha256.Sum256(leaf.Raw)
	return CertInfo{Subject: leaf.Subject.CommonName, NotAfter: leaf.NotAfter, Fingerprint: hex.EncodeToString(sum[:])}
}

// Client é seguro para uso concorrente.
type Client struct {
	base *url.URL
	http *http.Client

	mu    sync.RWMutex
	token string
}

// Options configura o cliente. RootCAs nil usa as autoridades do sistema.
type Options struct {
	BaseURL string
	Cert    *tls.Certificate
	RootCAs *x509.CertPool
	Timeout time.Duration
}

// New cria um cliente para a URL base.
func New(o Options) (*Client, error) {
	u, err := url.Parse(strings.TrimRight(o.BaseURL, "/"))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return nil, &Error{Code: CodeNotConfig, Message: "endereço do servidor inválido"}
	}
	tlsCfg := &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: o.RootCAs}
	if o.Cert != nil {
		cert := *o.Cert
		tlsCfg.GetClientCertificate = func(*tls.CertificateRequestInfo) (*tls.Certificate, error) { return &cert, nil }
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.TLSClientConfig = tlsCfg
	if o.Timeout == 0 {
		o.Timeout = 20 * time.Second
	}
	return &Client{base: u, http: &http.Client{Transport: tr, Timeout: o.Timeout}}, nil
}

// SetToken define o token de sessão usado nas chamadas.
func (c *Client) SetToken(t string) {
	c.mu.Lock()
	c.token = t
	c.mu.Unlock()
}

// Token devolve o token atual.
func (c *Client) Token() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.token
}

// Do envia in (se não nil) como JSON e decodifica a resposta em out (se não nil).
func (c *Client) Do(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base.String()+path, body)
	if err != nil {
		return err
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	if t := c.Token(); t != "" {
		req.Header.Set("Authorization", "Bearer "+t)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return classify(err)
	}
	defer res.Body.Close()
	if res.StatusCode >= 400 {
		apiErr := &Error{Status: res.StatusCode}
		if json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(apiErr) != nil || apiErr.Code == "" {
			apiErr.Code = "http_" + fmt.Sprint(res.StatusCode)
			apiErr.Message = res.Status
		}
		// O nginx responde 400 "No required SSL certificate" sem certificado.
		if res.StatusCode == 400 && apiErr.Code == "http_400" {
			apiErr.Code = CodeCertificate
			apiErr.Message = "o servidor recusou o certificado deste dispositivo"
		}
		return apiErr
	}
	if out == nil || res.StatusCode == http.StatusNoContent {
		return nil
	}
	return json.NewDecoder(res.Body).Decode(out)
}

func classify(err error) error {
	var certErr *tls.CertificateVerificationError
	var alert tls.AlertError
	var netErr net.Error
	switch {
	case errors.As(err, &certErr), errors.As(err, &alert),
		strings.Contains(err.Error(), "tls: "), strings.Contains(err.Error(), "certificate"):
		return &Error{Code: CodeCertificate, Message: "falha no TLS: " + err.Error()}
	case errors.As(err, &netErr), errors.Is(err, context.DeadlineExceeded):
		return &Error{Code: CodeOffline, Message: "servidor inacessível"}
	default:
		return &Error{Code: CodeOffline, Message: err.Error()}
	}
}

// Download faz GET autenticado e devolve o corpo bruto (ex.: .xlsx).
func (c *Client) Download(ctx context.Context, path string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base.String()+path, nil)
	if err != nil {
		return nil, err
	}
	if t := c.Token(); t != "" {
		req.Header.Set("Authorization", "Bearer "+t)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return nil, classify(err)
	}
	defer res.Body.Close()
	if res.StatusCode >= 400 {
		apiErr := &Error{Status: res.StatusCode}
		if json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(apiErr) != nil || apiErr.Code == "" {
			apiErr.Code, apiErr.Message = "http_"+fmt.Sprint(res.StatusCode), res.Status
		}
		return nil, apiErr
	}
	return io.ReadAll(io.LimitReader(res.Body, 50<<20))
}

// Health é a resposta de /api/health mais a latência medida.
type Health struct {
	Status    string `json:"status"`
	Version   string `json:"version"`
	LatencyMs int64  `json:"latency_ms"`
}

// Health consulta /api/health.
func (c *Client) Health(ctx context.Context) (Health, error) {
	var h Health
	start := time.Now()
	err := c.Do(ctx, http.MethodGet, "/api/health", nil, &h)
	h.LatencyMs = time.Since(start).Milliseconds()
	return h, err
}

// Session é a resposta do login.
type Session struct {
	Token    string    `json:"token"`
	ExpiraEm time.Time `json:"expira_em"`
}

// Login autentica e passa a usar o token recebido.
func (c *Client) Login(ctx context.Context, login, senha, dispositivo string) (Session, error) {
	var s Session
	err := c.Do(ctx, http.MethodPost, "/api/auth/login", map[string]string{
		"login": login, "senha": senha, "dispositivo": dispositivo,
	}, &s)
	if err == nil {
		c.SetToken(s.Token)
	}
	return s, err
}

// Logout encerra a sessão atual.
func (c *Client) Logout(ctx context.Context) error {
	err := c.Do(ctx, http.MethodPost, "/api/auth/logout", nil, nil)
	c.SetToken("")
	return err
}

// LogoutAll encerra todas as sessões.
func (c *Client) LogoutAll(ctx context.Context) error {
	err := c.Do(ctx, http.MethodPost, "/api/auth/logout-all", nil, nil)
	c.SetToken("")
	return err
}

// Me é o usuário logado.
type Me struct {
	Login       string     `json:"login"`
	UltimoLogin *time.Time `json:"ultimo_login,omitempty"`
	SessaoDias  int        `json:"sessao_expira_dias_sem_uso"`
}

// Me consulta o usuário da sessão.
func (c *Client) Me(ctx context.Context) (Me, error) {
	var m Me
	err := c.Do(ctx, http.MethodGet, "/api/auth/me", nil, &m)
	return m, err
}

// ChangePassword troca a senha.
func (c *Client) ChangePassword(ctx context.Context, atual, nova string) error {
	return c.Do(ctx, http.MethodPost, "/api/auth/senha", map[string]string{"senha_atual": atual, "senha_nova": nova}, nil)
}
