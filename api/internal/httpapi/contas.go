package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/ThiagoPffer/piffer-financas/api/internal/contas"
	"github.com/ThiagoPffer/piffer-financas/api/internal/cotacao"
)

func (s *Server) rotasContas(mux *http.ServeMux) {
	h := func(pattern string, fn http.HandlerFunc) { mux.Handle(pattern, s.requireAuth(fn)) }
	h("GET /api/contas", s.listarContas)
	h("POST /api/contas", s.criarConta)
	h("GET /api/contas/{id}", s.obterConta)
	h("PATCH /api/contas/{id}", s.alterarConta)
	h("DELETE /api/contas/{id}", s.excluirConta)
	h("GET /api/contas/{id}/saldos", s.listarSaldos)
	h("GET /api/contas/{id}/serie", s.serieConta)
	h("POST /api/saldos", s.registrarSaldos)
	h("PATCH /api/saldos/{id}", s.alterarSaldo)
	h("DELETE /api/saldos/{id}", s.excluirSaldo)
	h("GET /api/patrimonio", s.patrimonio)
	h("GET /api/cotacoes/usd", s.cotacaoUSD)
}

// contaJSON acrescenta o valor em reais às contas em dólar.
type contaJSON struct {
	contas.Conta
	SaldoBRL *int64 `json:"saldo_brl,omitempty"`
}

func (s *Server) comBRL(r *http.Request, cs ...contas.Conta) ([]contaJSON, *cotacao.Cotacao) {
	out := make([]contaJSON, len(cs))
	var cot *cotacao.Cotacao
	for i, c := range cs {
		out[i] = contaJSON{Conta: c}
		if c.Moeda != "USD" || c.Saldo == nil {
			continue
		}
		if cot == nil {
			if v, err := s.Cotacao.USD(r.Context()); err == nil {
				cot = &v
			} else {
				s.Log.Warn("sem cotação USD", "err", err)
				continue
			}
		}
		v := cotacao.Converter(*c.Saldo, cot.ValorE4)
		out[i].SaldoBRL = &v
	}
	return out, cot
}

func (s *Server) listarContas(w http.ResponseWriter, r *http.Request) {
	cs, err := s.Contas.Listar(r.Context(), r.URL.Query().Get("arquivadas") == "1")
	if err != nil {
		s.internal(w, r, err)
		return
	}
	out, cot := s.comBRL(r, cs...)
	WriteJSON(w, http.StatusOK, map[string]any{"contas": out, "cotacao_usd": cot})
}

func (s *Server) criarConta(w http.ResponseWriter, r *http.Request) {
	var n contas.NovaConta
	if !ReadJSON(w, r, &n) {
		return
	}
	c, err := s.Contas.Criar(r.Context(), n)
	if err != nil {
		s.erroContas(w, r, err)
		return
	}
	out, _ := s.comBRL(r, c)
	WriteJSON(w, http.StatusCreated, out[0])
}

func (s *Server) obterConta(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	c, err := s.Contas.Obter(r.Context(), id)
	if err != nil {
		s.erroContas(w, r, err)
		return
	}
	out, _ := s.comBRL(r, c)
	WriteJSON(w, http.StatusOK, out[0])
}

func (s *Server) alterarConta(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var a contas.Alteracao
	if !ReadJSON(w, r, &a) {
		return
	}
	c, err := s.Contas.Alterar(r.Context(), id, a)
	if err != nil {
		s.erroContas(w, r, err)
		return
	}
	out, _ := s.comBRL(r, c)
	WriteJSON(w, http.StatusOK, out[0])
}

func (s *Server) excluirConta(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := s.Contas.Excluir(r.Context(), id); err != nil {
		s.erroContas(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) listarSaldos(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	regs, total, err := s.Contas.Saldos(r.Context(), id, limit, offset)
	if err != nil {
		s.erroContas(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"registros": regs, "total": total})
}

func (s *Server) serieConta(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	meses, _ := strconv.Atoi(r.URL.Query().Get("meses"))
	serie, err := s.Contas.SerieConta(r.Context(), id, meses)
	if err != nil {
		s.erroContas(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"serie": serie})
}

type loteReq struct {
	Data   string            `json:"data"`
	Saldos []contas.ItemLote `json:"saldos"`
}

func (s *Server) registrarSaldos(w http.ResponseWriter, r *http.Request) {
	var req loteReq
	if !ReadJSON(w, r, &req) {
		return
	}
	n, err := s.Contas.RegistrarLote(r.Context(), req.Data, "manual", req.Saldos)
	if err != nil {
		s.erroContas(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]int{"registrados": n})
}

type saldoReq struct {
	Data  string `json:"data"`
	Valor int64  `json:"valor"`
}

func (s *Server) alterarSaldo(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req saldoReq
	if !ReadJSON(w, r, &req) {
		return
	}
	reg, err := s.Contas.AlterarSaldo(r.Context(), id, req.Data, req.Valor)
	if err != nil {
		s.erroContas(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, reg)
}

func (s *Server) excluirSaldo(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := s.Contas.ExcluirSaldo(r.Context(), id); err != nil {
		s.erroContas(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// patrimonioJSON alimenta o Início: totais atuais, do fim do mês anterior e série.
type patrimonioJSON struct {
	Atual       contas.Totais            `json:"atual"`
	MesAnterior contas.Totais            `json:"mes_anterior"`
	USDEmBRL    *int64                   `json:"usd_em_brl"`
	CotacaoUSD  *cotacao.Cotacao         `json:"cotacao_usd"`
	Serie       []contas.PontoPatrimonio `json:"serie"`
}

func (s *Server) patrimonio(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	hoje := s.Contas.Hoje()
	atual, err := s.Contas.TotaisEm(ctx, hoje)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	h, _ := time.Parse(time.DateOnly, hoje)
	fimAnterior := time.Date(h.Year(), h.Month(), 0, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
	ant, err := s.Contas.TotaisEm(ctx, fimAnterior)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	meses, _ := strconv.Atoi(r.URL.Query().Get("meses"))
	if meses == 0 {
		meses = 12
	}
	serie, err := s.Contas.SeriePatrimonio(ctx, meses)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	out := patrimonioJSON{Atual: atual, MesAnterior: ant, Serie: serie}
	if atual.USD != 0 {
		if c, err := s.Cotacao.USD(ctx); err == nil {
			v := cotacao.Converter(atual.USD, c.ValorE4)
			out.USDEmBRL, out.CotacaoUSD = &v, &c
		}
	}
	WriteJSON(w, http.StatusOK, out)
}

func (s *Server) cotacaoUSD(w http.ResponseWriter, r *http.Request) {
	c, err := s.Cotacao.USD(r.Context())
	if errors.Is(err, cotacao.ErrSemCotacao) {
		WriteError(w, http.StatusServiceUnavailable, "sem_cotacao", "cotação indisponível (BCB inacessível e nenhuma em cache)")
		return
	}
	if err != nil {
		s.internal(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, c)
}

func (s *Server) erroContas(w http.ResponseWriter, r *http.Request, err error) {
	var v *contas.ErrValidacao
	switch {
	case errors.As(err, &v):
		WriteError(w, http.StatusBadRequest, "validacao", v.Msg)
	case errors.Is(err, contas.ErrNaoEncontrada):
		WriteError(w, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, contas.ErrTemHistorico), errors.Is(err, contas.ErrNomeDuplicado):
		WriteError(w, http.StatusConflict, "conflito", err.Error())
	default:
		s.internal(w, r, err)
	}
}

func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		WriteError(w, http.StatusBadRequest, "validacao", "id inválido")
		return 0, false
	}
	return id, true
}
