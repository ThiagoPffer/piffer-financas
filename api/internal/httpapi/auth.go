package httpapi

import (
	"errors"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ThiagoPffer/piffer-financas/api/internal/auth"
)

type loginReq struct {
	Login       string `json:"login"`
	Senha       string `json:"senha"`
	Dispositivo string `json:"dispositivo"`
}

type loginResp struct {
	Token    string    `json:"token"`
	ExpiraEm time.Time `json:"expira_em"`
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var req loginReq
	if !ReadJSON(w, r, &req) {
		return
	}
	token, exp, err := s.Auth.Login(r.Context(), req.Login, req.Senha, clientIP(r), req.Dispositivo)
	var locked *auth.LockedError
	switch {
	case err == nil:
		WriteJSON(w, http.StatusOK, loginResp{Token: token, ExpiraEm: exp})
	case errors.As(err, &locked):
		secs := int(math.Ceil(time.Until(locked.Until).Seconds()))
		w.Header().Set("Retry-After", strconv.Itoa(max(secs, 1)))
		WriteError(w, http.StatusTooManyRequests, "locked", err.Error())
	case errors.Is(err, auth.ErrInvalid):
		s.Log.Warn("login falhou", "origem", clientIP(r))
		WriteError(w, http.StatusUnauthorized, "invalid_credentials", err.Error())
	default:
		s.internal(w, r, err)
	}
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if err := s.Auth.Logout(r.Context(), bearer(r)); err != nil {
		s.internal(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	login, err := s.Auth.UserLogin(r.Context())
	if err != nil {
		s.internal(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]string{"login": login})
}

// requireAuth exige "Authorization: Bearer <token>" válido.
func (s *Server) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		err := s.Auth.Validate(r.Context(), bearer(r))
		switch {
		case err == nil:
			next.ServeHTTP(w, r)
		case errors.Is(err, auth.ErrNoSession):
			w.Header().Set("WWW-Authenticate", `Bearer realm="financas"`)
			WriteError(w, http.StatusUnauthorized, "unauthorized", "sessão inválida ou expirada")
		default:
			s.internal(w, r, err)
		}
	})
}

func (s *Server) internal(w http.ResponseWriter, r *http.Request, err error) {
	s.Log.Error("erro interno", "err", err, "path", r.URL.Path)
	WriteError(w, http.StatusInternalServerError, "internal", "erro interno")
}

func bearer(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if len(h) > 7 && strings.EqualFold(h[:7], "bearer ") {
		return strings.TrimSpace(h[7:])
	}
	return ""
}

// clientIP usa X-Real-IP (definido pelo nginx) e cai para RemoteAddr.
// Só serve para log: a porta da API não é exposta fora do nginx.
func clientIP(r *http.Request) string {
	if ip := r.Header.Get("X-Real-IP"); ip != "" {
		return ip
	}
	return r.RemoteAddr
}
