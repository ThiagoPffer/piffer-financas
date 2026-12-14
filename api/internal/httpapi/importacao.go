package httpapi

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/ThiagoPffer/piffer-financas/api/internal/importacao"
)

// limiteImportacao: o .xlsx vai em base64 no JSON (~4/3 do arquivo).
const limiteImportacao = 16 << 20

func (s *Server) rotasImportacao(mux *http.ServeMux) {
	h := func(pattern string, fn http.HandlerFunc) { mux.Handle(pattern, s.requireAuth(fn)) }
	h("POST /api/importacao/analise", s.analisarImportacao)
	h("POST /api/importacao", s.importar)
	h("GET /api/importacao/historico", s.listarHistoricoImportacao)
	h("GET /api/importacao/historico/{id}", s.obterHistoricoImportacao)
}

func (s *Server) listarHistoricoImportacao(w http.ResponseWriter, r *http.Request) {
	l, err := importacao.New(s.DB, s.Fluxo).ListarHistorico(r.Context(), 0)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, l)
}

func (s *Server) obterHistoricoImportacao(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	h, err := importacao.New(s.DB, s.Fluxo).ObterHistorico(r.Context(), id)
	if errors.Is(err, importacao.ErrNaoEncontrado) {
		WriteError(w, http.StatusNotFound, "not_found", err.Error())
		return
	}
	if err != nil {
		s.internal(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, h)
}

type pedidoImportacao struct {
	Arquivo     string `json:"arquivo"`      // .xlsx em base64
	NomeArquivo string `json:"nome_arquivo"` // só para o histórico
	importacao.Escolhas
}

func (s *Server) lerPedidoImportacao(w http.ResponseWriter, r *http.Request) (pedidoImportacao, []byte, bool) {
	var p pedidoImportacao
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, limiteImportacao))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_json", "corpo JSON inválido ou arquivo grande demais: "+err.Error())
		return p, nil, false
	}
	dados, err := base64.StdEncoding.DecodeString(p.Arquivo)
	if err != nil || len(dados) == 0 {
		WriteError(w, http.StatusBadRequest, "validacao", "arquivo ausente ou fora do formato base64")
		return p, nil, false
	}
	return p, dados, true
}

func (s *Server) analisarImportacao(w http.ResponseWriter, r *http.Request) {
	_, dados, ok := s.lerPedidoImportacao(w, r)
	if !ok {
		return
	}
	a, err := importacao.New(s.DB, s.Fluxo).Analisar(r.Context(), dados)
	if err != nil {
		s.erroImportacao(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, a)
}

func (s *Server) importar(w http.ResponseWriter, r *http.Request) {
	p, dados, ok := s.lerPedidoImportacao(w, r)
	if !ok {
		return
	}
	esc := p.Escolhas
	esc.Origem, esc.Arquivo = "arquivo", p.NomeArquivo
	res, err := importacao.New(s.DB, s.Fluxo).Importar(r.Context(), dados, esc)
	if err != nil {
		s.erroImportacao(w, r, err)
		return
	}
	s.Log.Info("importacao", "lancamentos", res.Lancamentos, "compras", res.Compras, "divergencias", len(res.Divergencias))
	// As escolhas valem para as próximas sincronizações com o Google Sheets.
	if s.Sinc != nil {
		if err := s.Sinc.SalvarEscolhas(r.Context(), p.Escolhas); err != nil {
			s.Log.Error("salvar escolhas da sincronização", "err", err)
		}
	}
	WriteJSON(w, http.StatusCreated, res)
}

func (s *Server) erroImportacao(w http.ResponseWriter, r *http.Request, err error) {
	var v *importacao.ErrValidacao
	switch {
	case errors.As(err, &v):
		WriteError(w, http.StatusBadRequest, "validacao", v.Msg)
	case errors.Is(err, importacao.ErrJaImportado):
		WriteError(w, http.StatusConflict, "ja_importado", err.Error())
	default:
		s.internal(w, r, err)
	}
}
