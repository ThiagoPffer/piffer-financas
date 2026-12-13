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
	if err == nil {
		WriteJSON(w, http.StatusOK, loginResp{Token: token, ExpiraEm: exp})
		return
	}
	s.credentialError(w, r, err)
}

// credentialError responde aos erros de conferência de senha:
// 401 com tentativas restantes, 429 com Retry-After e 400 para senha fraca.
func (s *Server) credentialError(w http.ResponseWriter, r *http.Request, err error) {
	var locked *auth.LockedError
	var invalid *auth.InvalidError
	var weak *auth.WeakPasswordError
	switch {
	case errors.As(err, &locked):
		s.Log.Warn("login bloqueado", "origem", clientIP(r), "ate", locked.Until)
		secs := int(math.Ceil(locked.Until.Sub(s.Auth.Now()).Seconds()))
		w.Header().Set("Retry-After", strconv.Itoa(max(secs, 1)))
		WriteJSON(w, http.StatusTooManyRequests, lockedBody{
			ErrorBody: ErrorBody{Error: "locked", Message: err.Error()}, BloqueadoAte: locked.Until,
		})
	case errors.As(err, &invalid):
		s.Log.Warn("senha incorreta", "origem", clientIP(r))
		WriteJSON(w, http.StatusUnauthorized, invalidBody{
			ErrorBody: ErrorBody{Error: "invalid_credentials", Message: err.Error()}, TentativasRestantes: invalid.Remaining,
		})
	case errors.As(err, &weak):
		WriteError(w, http.StatusBadRequest, "weak_password", err.Error())
	default:
		s.internal(w, r, err)
	}
}

type invalidBody struct {
	ErrorBody
	TentativasRestantes int `json:"tentativas_restantes"`
}

type lockedBody struct {
	ErrorBody
	BloqueadoAte time.Time `json:"bloqueado_ate"`
}

type senhaReq struct {
	SenhaAtual string `json:"senha_atual"`
	SenhaNova  string `json:"senha_nova"`
}

// changePassword troca a senha; as outras sessões são encerradas.
func (s *Server) changePassword(w http.ResponseWriter, r *http.Request) {
	var req senhaReq
	if !ReadJSON(w, r, &req) {
		return
	}
	if err := s.Auth.ChangePassword(r.Context(), bearer(r), req.SenhaAtual, req.SenhaNova, clientIP(r)); err != nil {
		s.credentialError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) logoutAll(w http.ResponseWriter, r *http.Request) {
	if err := s.Auth.LogoutAll(r.Context()); err != nil {
		s.internal(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if err := s.Auth.Logout(r.Context(), bearer(r)); err != nil {
		s.internal(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	info, err := s.Auth.UserInfo(r.Context())
	if err != nil {
		s.internal(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, info)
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
