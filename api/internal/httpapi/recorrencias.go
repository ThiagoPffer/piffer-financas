package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/ThiagoPffer/piffer-financas/api/internal/fluxo"
)

func (s *Server) rotasRecorrencias(mux *http.ServeMux) {
	h := func(pattern string, fn http.HandlerFunc) { mux.Handle(pattern, s.requireAuth(fn)) }
	h("GET /api/recorrencias", s.listarRecorrencias)
	h("POST /api/recorrencias", s.criarRecorrencia)
	h("GET /api/recorrencias/proximas", s.proximasRecorrencias)
	h("GET /api/recorrencias/{id}", s.obterRecorrencia)
	h("PUT /api/recorrencias/{id}", s.alterarRecorrencia)
	h("DELETE /api/recorrencias/{id}", s.excluirRecorrencia)
	h("POST /api/recorrencias/{id}/pausar", s.acaoRecorrencia(s.Fluxo.PausarRecorrencia))
	h("POST /api/recorrencias/{id}/reativar", s.acaoRecorrencia(s.Fluxo.ReativarRecorrencia))
	h("POST /api/recorrencias/{id}/encerrar", s.encerrarRecorrencia)
}

func (s *Server) listarRecorrencias(w http.ResponseWriter, r *http.Request) {
	rs, err := s.Fluxo.ListarRecorrencias(r.Context())
	if err != nil {
		s.erroRecorrencia(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"recorrencias": rs})
}

func (s *Server) criarRecorrencia(w http.ResponseWriter, r *http.Request) {
	var d fluxo.DadosRecorrencia
	if !ReadJSON(w, r, &d) {
		return
	}
	x, err := s.Fluxo.CriarRecorrencia(r.Context(), d)
	if err != nil {
		s.erroRecorrencia(w, r, err)
		return
	}
	WriteJSON(w, http.StatusCreated, x)
}

func (s *Server) proximasRecorrencias(w http.ResponseWriter, r *http.Request) {
	limite := 5
	if v := r.URL.Query().Get("limite"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 50 {
			WriteError(w, http.StatusBadRequest, "validacao", "limite deve estar entre 1 e 50")
			return
		}
		limite = n
	}
	ls, err := s.Fluxo.Proximas(r.Context(), limite)
	if err != nil {
		s.erroRecorrencia(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"lancamentos": ls})
}

func (s *Server) obterRecorrencia(w http.ResponseWriter, r *http.Request) {
	s.acaoRecorrencia(s.Fluxo.ObterRecorrencia)(w, r)
}

func (s *Server) alterarRecorrencia(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var d fluxo.DadosRecorrencia
	if !ReadJSON(w, r, &d) {
		return
	}
	x, err := s.Fluxo.AlterarRecorrencia(r.Context(), id, d)
	if err != nil {
		s.erroRecorrencia(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, x)
}

func (s *Server) excluirRecorrencia(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := s.Fluxo.ExcluirRecorrencia(r.Context(), id); err != nil {
		s.erroRecorrencia(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) acaoRecorrencia(fn func(context.Context, int64) (fluxo.Recorrencia, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		x, err := fn(r.Context(), id)
		if err != nil {
			s.erroRecorrencia(w, r, err)
			return
		}
		WriteJSON(w, http.StatusOK, x)
	}
}

func (s *Server) encerrarRecorrencia(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var d struct {
		Fim string `json:"fim"`
	}
	if r.ContentLength != 0 && !ReadJSON(w, r, &d) {
		return
	}
	x, err := s.Fluxo.EncerrarRecorrencia(r.Context(), id, d.Fim)
	if err != nil {
		s.erroRecorrencia(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, x)
}

func (s *Server) erroRecorrencia(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, fluxo.ErrRecorrenciaNaoEncontrada) {
		WriteError(w, http.StatusNotFound, "not_found", err.Error())
		return
	}
	s.erroFluxo(w, r, err)
}
