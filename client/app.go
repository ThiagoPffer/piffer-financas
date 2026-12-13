package main

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/ThiagoPffer/piffer-financas/client/internal/apiclient"
	"github.com/ThiagoPffer/piffer-financas/client/internal/secrets"
	"github.com/ThiagoPffer/piffer-financas/client/internal/settings"
)

// EventoSessaoExpirada é emitido quando a API recusa o token; o front volta ao login.
const EventoSessaoExpirada = "sessao:expirada"

// App é a ponte entre o front (Svelte) e a API. Todos os métodos exportados
// ficam disponíveis no front via wailsjs/go/main/App.
type App struct {
	ctx      context.Context
	settings *settings.Store
	secrets  secrets.Store
	emit     func(event string)

	mu      sync.Mutex
	client  *apiclient.Client
	cert    *tls.Certificate
	certInf *apiclient.CertInfo
	certErr string
}

// NewApp cria a aplicação com os armazenamentos informados.
func NewApp(st *settings.Store, sec secrets.Store) *App {
	return &App{settings: st, secrets: sec, emit: func(string) {}}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	a.emit = func(ev string) { runtime.EventsEmit(ctx, ev) }
	a.loadCertificate()
}

// --- erros ---

// toFront converte qualquer erro no JSON de apiclient.Error, que o front interpreta.
func toFront(err error) error {
	if err == nil {
		return nil
	}
	var apiErr *apiclient.Error
	if errors.As(err, &apiErr) {
		return apiErr
	}
	return &apiclient.Error{Code: "cliente", Message: err.Error()}
}

// authed executa uma chamada autenticada; 401 encerra a sessão local e avisa o front.
func (a *App) authed(fn func(c *apiclient.Client) error) error {
	c, err := a.apiClient()
	if err != nil {
		return toFront(err)
	}
	err = fn(c)
	var apiErr *apiclient.Error
	if errors.As(err, &apiErr) && apiErr.Status == http.StatusUnauthorized {
		c.SetToken("")
		_ = a.secrets.Delete(secrets.KeyToken)
		a.emit(EventoSessaoExpirada)
	}
	return toFront(err)
}

// --- certificado e cliente HTTP ---

func (a *App) loadCertificate() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.cert, a.certInf, a.certErr = nil, nil, ""
	a.client = nil
	data, err := os.ReadFile(a.settings.CertPath())
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	if err != nil {
		a.certErr = err.Error()
		return
	}
	senha, err := a.secrets.Get(secrets.KeyCertSenha)
	if err != nil && !errors.Is(err, secrets.ErrNotFound) {
		a.certErr = "cofre do sistema: " + err.Error()
		return
	}
	c, info, err := apiclient.LoadCertificate(data, senha)
	if err != nil {
		a.certErr = err.Error()
		return
	}
	a.cert, a.certInf = &c, &info
}

// apiClient devolve o cliente HTTP, criando-o a partir das configurações.
func (a *App) apiClient() (*apiclient.Client, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.client != nil {
		return a.client, nil
	}
	st, err := a.settings.Load()
	if err != nil {
		return nil, err
	}
	if st.APIURL == "" {
		return nil, &apiclient.Error{Code: apiclient.CodeNotConfig, Message: "endereço do servidor não configurado"}
	}
	c, err := apiclient.New(apiclient.Options{BaseURL: st.APIURL, Cert: a.cert})
	if err != nil {
		return nil, err
	}
	a.client = c
	return c, nil
}

// --- métodos expostos ao front ---

// Servidor descreve a conexão com a API.
type Servidor struct {
	OK        bool   `json:"ok"`
	LatencyMs int64  `json:"latency_ms"`
	Versao    string `json:"versao"`
	Erro      string `json:"erro,omitempty"`
	CodErro   string `json:"cod_erro,omitempty"`
}

// Status resume configuração, certificado e servidor para o login e Configurações.
type Status struct {
	APIURL      string              `json:"api_url"`
	Dispositivo string              `json:"dispositivo"`
	Usuario     string              `json:"usuario"`
	UltimaTela  string              `json:"ultima_tela"`
	Certificado *apiclient.CertInfo `json:"certificado"`
	CertErro    string              `json:"cert_erro,omitempty"`
	Servidor    Servidor            `json:"servidor"`
	TokenSalvo  bool                `json:"token_salvo"`
}

// Status verifica o certificado local e consulta /api/health.
func (a *App) Status() (Status, error) {
	st, err := a.settings.Load()
	if err != nil {
		return Status{}, toFront(err)
	}
	a.mu.Lock()
	out := Status{APIURL: st.APIURL, Dispositivo: st.Dispositivo, Usuario: st.Usuario, UltimaTela: st.UltimaTela,
		Certificado: a.certInf, CertErro: a.certErr}
	a.mu.Unlock()
	_, tokErr := a.secrets.Get(secrets.KeyToken)
	out.TokenSalvo = tokErr == nil

	c, err := a.apiClient()
	if err != nil {
		out.Servidor = servidorErro(err)
		return out, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	h, err := c.Health(ctx)
	if err != nil {
		out.Servidor = servidorErro(err)
		return out, nil
	}
	out.Servidor = Servidor{OK: h.Status == "ok", LatencyMs: h.LatencyMs, Versao: h.Version}
	return out, nil
}

func servidorErro(err error) Servidor {
	var apiErr *apiclient.Error
	if errors.As(err, &apiErr) {
		return Servidor{Erro: apiErr.Message, CodErro: apiErr.Code}
	}
	return Servidor{Erro: err.Error(), CodErro: "cliente"}
}

// SalvarServidor grava o endereço da API e o nome do dispositivo.
func (a *App) SalvarServidor(apiURL, dispositivo string) error {
	apiURL = strings.TrimRight(strings.TrimSpace(apiURL), "/")
	if _, err := apiclient.New(apiclient.Options{BaseURL: apiURL}); err != nil {
		return toFront(err)
	}
	if !strings.HasPrefix(apiURL, "https://") && !isLocal(apiURL) {
		return toFront(&apiclient.Error{Code: "validacao", Message: "use https:// (http só para localhost)"})
	}
	_, err := a.settings.Update(func(s *settings.Settings) {
		s.APIURL = apiURL
		if d := strings.TrimSpace(dispositivo); d != "" {
			s.Dispositivo = d
		}
	})
	a.mu.Lock()
	a.client = nil
	a.mu.Unlock()
	return toFront(err)
}

func isLocal(u string) bool {
	return strings.HasPrefix(u, "http://localhost") || strings.HasPrefix(u, "http://127.0.0.1")
}

// EscolherCertificado abre o seletor de arquivo .p12/.pfx.
func (a *App) EscolherCertificado() (string, error) {
	p, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title:   "Certificado do dispositivo",
		Filters: []runtime.FileFilter{{DisplayName: "Certificado (*.p12, *.pfx)", Pattern: "*.p12;*.pfx"}},
	})
	return p, toFront(err)
}

// ImportarCertificado valida o .p12 com a senha, copia para a pasta do app e
// guarda a senha no cofre do sistema.
func (a *App) ImportarCertificado(path, senha string) (apiclient.CertInfo, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return apiclient.CertInfo{}, toFront(err)
	}
	_, info, err := apiclient.LoadCertificate(data, senha)
	if err != nil {
		return apiclient.CertInfo{}, toFront(&apiclient.Error{Code: "certificado_invalido", Message: err.Error()})
	}
	if err := os.MkdirAll(a.settings.Dir, 0o700); err != nil {
		return info, toFront(err)
	}
	if err := os.WriteFile(a.settings.CertPath(), data, 0o600); err != nil {
		return info, toFront(err)
	}
	if err := a.secrets.Set(secrets.KeyCertSenha, senha); err != nil {
		return info, toFront(err)
	}
	a.loadCertificate()
	return info, nil
}

// Entrar faz login. Com manter=true o token fica no cofre do sistema e a
// sessão é retomada ao abrir o app.
func (a *App) Entrar(usuario, senha string, manter bool) (apiclient.Me, error) {
	c, err := a.apiClient()
	if err != nil {
		return apiclient.Me{}, toFront(err)
	}
	st, _ := a.settings.Load()
	ctx := context.Background()
	s, err := c.Login(ctx, usuario, senha, st.Dispositivo)
	if err != nil {
		return apiclient.Me{}, toFront(err)
	}
	_, _ = a.settings.Update(func(x *settings.Settings) { x.Usuario = usuario })
	if manter {
		if err := a.secrets.Set(secrets.KeyToken, s.Token); err != nil {
			return apiclient.Me{}, toFront(err)
		}
	} else {
		_ = a.secrets.Delete(secrets.KeyToken)
	}
	me, err := c.Me(ctx)
	return me, toFront(err)
}

// Retomar usa o token guardado, se houver. Devolve nil quando não há sessão válida.
func (a *App) Retomar() (*apiclient.Me, error) {
	tok, err := a.secrets.Get(secrets.KeyToken)
	if err != nil {
		return nil, nil
	}
	c, err := a.apiClient()
	if err != nil {
		return nil, nil
	}
	c.SetToken(tok)
	me, err := c.Me(context.Background())
	var apiErr *apiclient.Error
	if errors.As(err, &apiErr) && apiErr.Status == http.StatusUnauthorized {
		c.SetToken("")
		_ = a.secrets.Delete(secrets.KeyToken)
		return nil, nil
	}
	if err != nil {
		return nil, toFront(err)
	}
	return &me, nil
}

// UsuarioAtual consulta /api/auth/me.
func (a *App) UsuarioAtual() (apiclient.Me, error) {
	var me apiclient.Me
	err := a.authed(func(c *apiclient.Client) (err error) {
		me, err = c.Me(context.Background())
		return err
	})
	return me, err
}

// Sair encerra a sessão atual.
func (a *App) Sair() error {
	_ = a.secrets.Delete(secrets.KeyToken)
	c, err := a.apiClient()
	if err != nil {
		return nil
	}
	_ = c.Logout(context.Background())
	return nil
}

// SairDeTodas encerra todas as sessões, inclusive a deste computador.
func (a *App) SairDeTodas() error {
	err := a.authed(func(c *apiclient.Client) error { return c.LogoutAll(context.Background()) })
	_ = a.secrets.Delete(secrets.KeyToken)
	return err
}

// AlterarSenha troca a senha; as outras sessões são encerradas pela API.
func (a *App) AlterarSenha(atual, nova string) error {
	c, err := a.apiClient()
	if err != nil {
		return toFront(err)
	}
	// 401 aqui significa senha atual errada, não sessão expirada.
	return toFront(c.ChangePassword(context.Background(), atual, nova))
}

// SalvarUltimaTela guarda a tela aberta, reaberta após novo login.
func (a *App) SalvarUltimaTela(tela string) error {
	_, err := a.settings.Update(func(s *settings.Settings) { s.UltimaTela = tela })
	return toFront(err)
}

// Requisicao é a chamada genérica à API usada pelas telas das próximas FINs.
// body e o retorno são JSON em texto.
func (a *App) Requisicao(method, path, body string) (string, error) {
	var out json.RawMessage
	var in any
	if body != "" {
		in = json.RawMessage(body)
	}
	err := a.authed(func(c *apiclient.Client) error {
		return c.Do(context.Background(), method, path, in, &out)
	})
	return string(out), err
}

// ExportarFluxoAnual baixa a grade do ano em .xlsx e pede onde salvar.
// Devolve o caminho salvo, ou vazio se o usuário cancelar.
func (a *App) ExportarFluxoAnual(ano int) (string, error) {
	var data []byte
	err := a.authed(func(c *apiclient.Client) (err error) {
		data, err = c.Download(context.Background(), fmt.Sprintf("/api/fluxo/%d/xlsx", ano))
		return err
	})
	if err != nil {
		return "", err
	}
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "Exportar fluxo anual",
		DefaultFilename: fmt.Sprintf("fluxo-%d.xlsx", ano),
		Filters:         []runtime.FileFilter{{DisplayName: "Planilha Excel (*.xlsx)", Pattern: "*.xlsx"}},
	})
	if err != nil || path == "" {
		return "", toFront(err)
	}
	if !strings.HasSuffix(strings.ToLower(path), ".xlsx") {
		path += ".xlsx"
	}
	return path, toFront(os.WriteFile(path, data, 0o644))
}

// Planilha é o .xlsx escolhido para importação, em base64 para ir no JSON da API.
type Planilha struct {
	Nome    string `json:"nome"`
	Tamanho int    `json:"tamanho"`
	Base64  string `json:"base64"`
}

// LimitePlanilha é o maior .xlsx aceito (a API recebe até 16 MB em base64).
const LimitePlanilha = 10 << 20

// EscolherPlanilha abre o seletor de .xlsx e lê o arquivo. Nome vazio = cancelado.
func (a *App) EscolherPlanilha() (Planilha, error) {
	p, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title:   "Planilha de finanças",
		Filters: []runtime.FileFilter{{DisplayName: "Planilha Excel (*.xlsx)", Pattern: "*.xlsx"}},
	})
	if err != nil || p == "" {
		return Planilha{}, toFront(err)
	}
	return lerPlanilha(p)
}

func lerPlanilha(path string) (Planilha, error) {
	st, err := os.Stat(path)
	if err != nil {
		return Planilha{}, toFront(err)
	}
	if st.Size() > LimitePlanilha {
		return Planilha{}, toFront(fmt.Errorf("planilha grande demais (%d MB; limite %d MB)", st.Size()>>20, LimitePlanilha>>20))
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return Planilha{}, toFront(err)
	}
	return Planilha{Nome: filepathBase(path), Tamanho: len(data), Base64: base64.StdEncoding.EncodeToString(data)}, nil
}

// filepathBase aceita separadores do Windows mesmo compilando em outro sistema.
func filepathBase(p string) string {
	if i := strings.LastIndexAny(p, `/\`); i >= 0 {
		return p[i+1:]
	}
	return p
}

// BaixarBackup baixa a cópia mais recente do banco e pede onde salvar no PC.
// Devolve o caminho salvo, ou vazio se o usuário cancelar.
func (a *App) BaixarBackup() (string, error) {
	var data []byte
	err := a.authed(func(c *apiclient.Client) (err error) {
		data, err = c.Download(context.Background(), "/api/backup/arquivo")
		return err
	})
	if err != nil {
		return "", err
	}
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "Salvar cópia do banco",
		DefaultFilename: "financas-" + time.Now().Format("2006-01-02") + ".db",
		Filters:         []runtime.FileFilter{{DisplayName: "Banco SQLite (*.db)", Pattern: "*.db"}},
	})
	if err != nil || path == "" {
		return "", toFront(err)
	}
	return path, toFront(os.WriteFile(path, data, 0o600))
}
