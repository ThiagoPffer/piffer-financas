// Package httpapi expõe a API REST JSON.
package httpapi

import (
	"database/sql"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/ThiagoPffer/piffer-financas/api/internal/auth"
	"github.com/ThiagoPffer/piffer-financas/api/internal/backup"
	"github.com/ThiagoPffer/piffer-financas/api/internal/contas"
	"github.com/ThiagoPffer/piffer-financas/api/internal/cotacao"
	"github.com/ThiagoPffer/piffer-financas/api/internal/fluxo"
	"github.com/ThiagoPffer/piffer-financas/api/internal/pki"
	"github.com/ThiagoPffer/piffer-financas/api/internal/sincronizacao"
)

// Version é preenchida no build (-ldflags "-X .../httpapi.Version=...").
var Version = "dev"

// Server agrupa as dependências dos handlers.
type Server struct {
	DB      *sql.DB
	Log     *slog.Logger
	Auth    *auth.Service
	Contas  *contas.Store
	Cotacao *cotacao.Service
	Fluxo   *fluxo.Store
	// Backup pode ser nil (sem backup configurado).
	Backup *backup.Servico
	// Sinc pode ser nil (testes antigos); sem credenciais, fica indisponível.
	Sinc *sincronizacao.Servico
	// PKI pode ser nil (testes); lista e revoga certificados de dispositivo.
	PKI *pki.PKI
	// ExigirMTLS: só aceita requisições com certificado validado pelo nginx.
	ExigirMTLS bool
}

// Handler monta o roteador com os middlewares padrão.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	// Rotas públicas.
	mux.HandleFunc("GET /api/health", s.health)
	mux.HandleFunc("POST /api/auth/login", s.login)
	// Rotas autenticadas.
	mux.Handle("POST /api/auth/logout", s.requireAuth(http.HandlerFunc(s.logout)))
	mux.Handle("POST /api/auth/logout-all", s.requireAuth(http.HandlerFunc(s.logoutAll)))
	mux.Handle("POST /api/auth/senha", s.requireAuth(http.HandlerFunc(s.changePassword)))
	mux.Handle("GET /api/auth/me", s.requireAuth(http.HandlerFunc(s.me)))
	s.rotasContas(mux)
	s.rotasFluxo(mux)
	s.rotasCartoes(mux)
	s.rotasRecorrencias(mux)
	s.rotasImportacao(mux)
	s.rotasBackup(mux)
	s.rotasDispositivos(mux)
	s.rotasSincronizacao(mux)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		WriteError(w, http.StatusNotFound, "not_found", "rota não encontrada")
	})
	return s.recoverer(s.logRequests(s.dispositivo(mux)))
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	status, code := "ok", http.StatusOK
	if err := s.DB.PingContext(r.Context()); err != nil {
		status, code = "db_indisponivel", http.StatusServiceUnavailable
	}
	WriteJSON(w, code, map[string]string{"status": status, "version": Version})
}

// ReadJSON decodifica o corpo (até 1 MiB) em v, rejeitando campos desconhecidos.
func ReadJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_json", "corpo JSON inválido: "+err.Error())
		return false
	}
	return true
}

// WriteJSON serializa v como JSON com o status informado.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// ErrorBody é o formato padrão de erro da API.
type ErrorBody struct {
	Error   string `json:"error"`
	Message string `json:"message"`
}

// WriteError responde no formato padrão de erro.
func WriteError(w http.ResponseWriter, status int, code, msg string) {
	WriteJSON(w, status, ErrorBody{Error: code, Message: msg})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		s.Log.Info("http", "method", r.Method, "path", r.URL.Path, "status", rec.status, "dur_ms", time.Since(start).Milliseconds())
	})
}

func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				s.Log.Error("panic", "err", v, "path", r.URL.Path)
				WriteError(w, http.StatusInternalServerError, "internal", "erro interno")
			}
		}()
		next.ServeHTTP(w, r)
	})
}
