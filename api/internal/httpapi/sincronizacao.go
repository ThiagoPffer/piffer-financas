package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/ThiagoPffer/piffer-financas/api/internal/importacao"
	"github.com/ThiagoPffer/piffer-financas/api/internal/sincronizacao"
)

func (s *Server) rotasSincronizacao(mux *http.ServeMux) {
	h := func(pattern string, fn http.HandlerFunc) { mux.Handle(pattern, s.requireAuth(fn)) }
	h("GET /api/sincronizacao", s.statusSincronizacao)
	h("PUT /api/sincronizacao", s.configurarSincronizacao)
	h("POST /api/sincronizacao/executar", s.executarSincronizacao)
}

type statusSinc struct {
	Disponivel bool                    `json:"disponivel"`
	Email      string                  `json:"email_servico"`
	Intervalo  int                     `json:"intervalo_min"`
	Config     sincronizacao.Config    `json:"config"`
	Ultima     *sincronizacao.Registro `json:"ultima"`
	Aplicada   *sincronizacao.Registro `json:"ultima_aplicada"`
}

func (s *Server) statusSincronizacao(w http.ResponseWriter, r *http.Request) {
	if s.Sinc == nil {
		WriteJSON(w, http.StatusOK, statusSinc{})
		return
	}
	cfg, err := s.Sinc.Config(r.Context())
	if err != nil {
		s.internal(w, r, err)
		return
	}
	u, err := s.Sinc.Ultima(r.Context())
	if err != nil {
		s.internal(w, r, err)
		return
	}
	a, err := s.Sinc.UltimaAplicada(r.Context())
	if err != nil {
		s.internal(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, statusSinc{Disponivel: s.Sinc.Disponivel(), Email: s.Sinc.Email,
		Intervalo: int(s.Sinc.Intervalo.Minutes()), Config: cfg, Ultima: u, Aplicada: a})
}

func (s *Server) configurarSincronizacao(w http.ResponseWriter, r *http.Request) {
	if s.Sinc == nil {
		WriteError(w, http.StatusConflict, "sincronizacao_indisponivel", sincronizacao.ErrSemCredenciais.Error())
		return
	}
	var p struct {
		Planilha string `json:"planilha"`
		Ativa    bool   `json:"ativa"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_json", "corpo JSON inválido")
		return
	}
	cfg, err := s.Sinc.Configurar(r.Context(), p.Planilha, p.Ativa)
	var v *importacao.ErrValidacao
	if errors.As(err, &v) {
		WriteError(w, http.StatusBadRequest, "validacao", v.Msg)
		return
	}
	if err != nil {
		s.internal(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, cfg)
}

func (s *Server) executarSincronizacao(w http.ResponseWriter, r *http.Request) {
	if s.Sinc == nil {
		WriteError(w, http.StatusConflict, "sincronizacao_indisponivel", sincronizacao.ErrSemCredenciais.Error())
		return
	}
	reg, err := s.Sinc.Executar(r.Context(), true)
	var v *importacao.ErrValidacao
	switch {
	case errors.Is(err, sincronizacao.ErrSemCredenciais), errors.Is(err, sincronizacao.ErrSemPlanilha),
		errors.Is(err, sincronizacao.ErrSemEscolhas), errors.Is(err, sincronizacao.ErrEmAndamento):
		WriteError(w, http.StatusConflict, "sincronizacao", err.Error())
	case errors.As(err, &v):
		WriteError(w, http.StatusBadRequest, "validacao", v.Msg)
	case err != nil:
		// Falha da planilha ou do Google: registrada; devolve o registro com o erro.
		s.Log.Error("sincronização manual falhou", "err", err)
		WriteError(w, http.StatusBadGateway, "sincronizacao", err.Error())
	default:
		WriteJSON(w, http.StatusOK, reg)
	}
}
