package httpapi

import (
	"errors"
	"net/http"

	"github.com/ThiagoPffer/piffer-financas/api/internal/cartoes"
)

func (s *Server) rotasCartoes(mux *http.ServeMux) {
	h := func(pattern string, fn http.HandlerFunc) { mux.Handle(pattern, s.requireAuth(fn)) }
	h("GET /api/cartoes", s.listarCartoes)
	h("POST /api/cartoes", s.criarCartao)
	h("PUT /api/cartoes/{id}", s.alterarCartao)
	h("DELETE /api/cartoes/{id}", s.excluirCartao)
	h("GET /api/cartoes/{id}/faturas/{competencia}", s.detalheFatura)
	h("GET /api/faturas/{competencia}", s.resumoFaturas)
	h("POST /api/compras/simulacao", s.simularCompra)
	h("POST /api/compras", s.criarCompra)
	h("GET /api/compras/{id}", s.obterCompra)
	h("PUT /api/compras/{id}", s.alterarCompra)
	h("DELETE /api/compras/{id}", s.excluirCompra)
}

func (s *Server) listarCartoes(w http.ResponseWriter, r *http.Request) {
	ks, err := s.Fluxo.Cartao.Listar(r.Context(), r.URL.Query().Get("arquivados") == "1")
	if err != nil {
		s.internal(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"cartoes": ks})
}

func (s *Server) criarCartao(w http.ResponseWriter, r *http.Request) {
	var d cartoes.DadosCartao
	if !ReadJSON(w, r, &d) {
		return
	}
	k, err := s.Fluxo.Cartao.Criar(r.Context(), d)
	if err != nil {
		s.erroCartoes(w, r, err)
		return
	}
	WriteJSON(w, http.StatusCreated, k)
}

func (s *Server) alterarCartao(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var d cartoes.DadosCartao
	if !ReadJSON(w, r, &d) {
		return
	}
	k, err := s.Fluxo.Cartao.Alterar(r.Context(), id, d)
	if err != nil {
		s.erroCartoes(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, k)
}

func (s *Server) excluirCartao(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := s.Fluxo.Cartao.Excluir(r.Context(), id); err != nil {
		s.erroCartoes(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) detalheFatura(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	d, err := s.Fluxo.Cartao.Detalhe(r.Context(), id, r.PathValue("competencia"))
	if err != nil {
		s.erroCartoes(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, d)
}

func (s *Server) resumoFaturas(w http.ResponseWriter, r *http.Request) {
	rs, err := s.Fluxo.Cartao.Resumo(r.Context(), r.PathValue("competencia"))
	if err != nil {
		s.erroCartoes(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"faturas": rs})
}

func (s *Server) simularCompra(w http.ResponseWriter, r *http.Request) {
	var d cartoes.DadosCompra
	if !ReadJSON(w, r, &d) {
		return
	}
	ps, err := s.Fluxo.Cartao.Simular(r.Context(), &d)
	if err != nil {
		s.erroCartoes(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"primeira_fatura": d.PrimeiraFatura, "parcelas": ps})
}

func (s *Server) criarCompra(w http.ResponseWriter, r *http.Request) {
	var d cartoes.DadosCompra
	if !ReadJSON(w, r, &d) {
		return
	}
	c, err := s.Fluxo.Cartao.CriarCompra(r.Context(), d, "manual")
	if err != nil {
		s.erroCartoes(w, r, err)
		return
	}
	WriteJSON(w, http.StatusCreated, c)
}

func (s *Server) obterCompra(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	c, err := s.Fluxo.Cartao.ObterCompra(r.Context(), id)
	if err != nil {
		s.erroCartoes(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, c)
}

func (s *Server) alterarCompra(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var d cartoes.DadosCompra
	if !ReadJSON(w, r, &d) {
		return
	}
	c, err := s.Fluxo.Cartao.AlterarCompra(r.Context(), id, d)
	if err != nil {
		s.erroCartoes(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, c)
}

func (s *Server) excluirCompra(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := s.Fluxo.Cartao.ExcluirCompra(r.Context(), id); err != nil {
		s.erroCartoes(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) erroCartoes(w http.ResponseWriter, r *http.Request, err error) {
	var v *cartoes.ErrValidacao
	switch {
	case errors.As(err, &v):
		WriteError(w, http.StatusBadRequest, "validacao", v.Msg)
	case errors.Is(err, cartoes.ErrNaoEncontrado):
		WriteError(w, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, cartoes.ErrNomeDuplicado), errors.Is(err, cartoes.ErrTemCompras):
		WriteError(w, http.StatusConflict, "conflito", err.Error())
	default:
		s.internal(w, r, err)
	}
}
