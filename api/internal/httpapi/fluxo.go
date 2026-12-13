package httpapi

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/ThiagoPffer/piffer-financas/api/internal/fluxo"
)

func (s *Server) rotasFluxo(mux *http.ServeMux) {
	h := func(pattern string, fn http.HandlerFunc) { mux.Handle(pattern, s.requireAuth(fn)) }
	h("POST /api/lancamentos", s.criarLancamento)
	h("GET /api/lancamentos/{id}", s.obterLancamento)
	h("PUT /api/lancamentos/{id}", s.alterarLancamento)
	h("DELETE /api/lancamentos/{id}", s.excluirLancamento)
	h("GET /api/fluxo/{ano}", s.fluxoAno)
	h("GET /api/fluxo/{ano}/xlsx", s.fluxoAnoXLSX)
	h("GET /api/fluxo/{ano}/{mes}", s.fluxoMes)
}

func (s *Server) criarLancamento(w http.ResponseWriter, r *http.Request) {
	var d fluxo.Dados
	if !ReadJSON(w, r, &d) {
		return
	}
	l, err := s.Fluxo.Criar(r.Context(), d, "manual")
	if err != nil {
		s.erroFluxo(w, r, err)
		return
	}
	WriteJSON(w, http.StatusCreated, l)
}

func (s *Server) obterLancamento(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	l, err := s.Fluxo.Obter(r.Context(), id)
	if err != nil {
		s.erroFluxo(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, l)
}

func (s *Server) alterarLancamento(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var d fluxo.Dados
	if !ReadJSON(w, r, &d) {
		return
	}
	l, err := s.Fluxo.Alterar(r.Context(), id, d)
	if err != nil {
		s.erroFluxo(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, l)
}

func (s *Server) excluirLancamento(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := s.Fluxo.Excluir(r.Context(), id); err != nil {
		s.erroFluxo(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func pathInt(w http.ResponseWriter, r *http.Request, nome string) (int, bool) {
	v, err := strconv.Atoi(r.PathValue(nome))
	if err != nil {
		WriteError(w, http.StatusBadRequest, "validacao", nome+" inválido")
		return 0, false
	}
	return v, true
}

func (s *Server) fluxoMes(w http.ResponseWriter, r *http.Request) {
	ano, ok := pathInt(w, r, "ano")
	if !ok {
		return
	}
	mes, ok := pathInt(w, r, "mes")
	if !ok {
		return
	}
	m, err := s.Fluxo.VisaoMes(r.Context(), ano, mes)
	if err != nil {
		s.erroFluxo(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, m)
}

func (s *Server) fluxoAno(w http.ResponseWriter, r *http.Request) {
	ano, ok := pathInt(w, r, "ano")
	if !ok {
		return
	}
	a, err := s.Fluxo.VisaoAno(r.Context(), ano)
	if err != nil {
		s.erroFluxo(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, a)
}

func (s *Server) fluxoAnoXLSX(w http.ResponseWriter, r *http.Request) {
	ano, ok := pathInt(w, r, "ano")
	if !ok {
		return
	}
	a, err := s.Fluxo.VisaoAno(r.Context(), ano)
	if err != nil {
		s.erroFluxo(w, r, err)
		return
	}
	var buf bytes.Buffer
	if err := fluxo.ExportarXLSX(&buf, a); err != nil {
		s.internal(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="fluxo-%d.xlsx"`, ano))
	_, _ = w.Write(buf.Bytes())
}

func (s *Server) erroFluxo(w http.ResponseWriter, r *http.Request, err error) {
	var v *fluxo.ErrValidacao
	switch {
	case errors.As(err, &v):
		WriteError(w, http.StatusBadRequest, "validacao", v.Msg)
	case errors.Is(err, fluxo.ErrNaoEncontrado):
		WriteError(w, http.StatusNotFound, "not_found", err.Error())
	default:
		s.internal(w, r, err)
	}
}
