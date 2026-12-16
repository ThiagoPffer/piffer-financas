package importacao

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ThiagoPffer/piffer-financas/api/internal/fluxo"
)

// ErrJaImportado: já há dados importados e a nova importação não pediu para substituir.
var ErrJaImportado = errors.New("já existe uma importação; marque \"substituir\" para apagar os dados importados antes e importar de novo")

// ErrValidacao descreve uma escolha inválida.
type ErrValidacao struct{ Msg string }

func (e *ErrValidacao) Error() string { return e.Msg }

func invalido(f string, a ...any) error { return &ErrValidacao{Msg: fmt.Sprintf(f, a...)} }

// Store aplica a importação no banco.
type Store struct {
	DB    *sql.DB
	Fluxo *fluxo.Store
	Now   func() time.Time
}

// New cria o Store.
func New(db *sql.DB, f *fluxo.Store) *Store { return &Store{DB: db, Fluxo: f, Now: time.Now} }

func (s *Store) hoje() string {
	return s.Now().In(time.FixedZone("BRT", -3*3600)).Format(time.DateOnly)
}

// Analise é a proposta mostrada no assistente, antes de gravar.
type Analise struct {
	Abas        []string        `json:"abas"`
	Inicio      string          `json:"inicio"`
	Fim         string          `json:"fim"`
	DataSaldos  string          `json:"data_saldos"`
	Contas      []PropConta     `json:"contas"`
	Cartoes     []PropCartao    `json:"cartoes"`
	Beneficio   PropBeneficio   `json:"beneficio"`
	Descricoes  []PropDescricao `json:"descricoes"`
	Contadores  Contadores      `json:"contadores"`
	JaImportado bool            `json:"ja_importado"`
	Avisos      []string        `json:"avisos"`
}

type PropConta struct {
	Nome    string `json:"nome"`
	Tipo    string `json:"tipo"`
	Moeda   string `json:"moeda"`
	Saldo   int64  `json:"saldo"`
	ContaID *int64 `json:"conta_id"` // conta já cadastrada com o mesmo nome
	// Historico é quantos registros antigos ("dd/mm/aaaa: R$ x") a aba Saldos tem para a conta.
	Historico int `json:"historico"`
}

type PropCartao struct {
	Nome          string `json:"nome"`
	CartaoID      *int64 `json:"cartao_id"`
	DiaFechamento int    `json:"dia_fechamento"`
	DiaVencimento int    `json:"dia_vencimento"`
	ContaID       *int64 `json:"conta_id"`
	Compras       int    `json:"compras"`
}

type PropBeneficio struct {
	ContaID *int64 `json:"conta_id"`
	Nome    string `json:"nome"`
	Usado   bool   `json:"usado"`
}

type PropDescricao struct {
	Chave       string `json:"chave"`
	Descricao   string `json:"descricao"`
	Bloco       string `json:"bloco"`
	Tipo        string `json:"tipo"` // avulso, recorrencia, fatura, parcela, compra
	Cartao      string `json:"cartao,omitempty"`
	Parcelas    int    `json:"parcelas,omitempty"`
	Ocorrencias int    `json:"ocorrencias"`
	UltimoValor int64  `json:"ultimo_valor"`
	Variavel    bool   `json:"variavel"`
	Sugerida    bool   `json:"sugerida"`
	ContaID     *int64 `json:"conta_id"`
	// Dia proposto para a recorrência: o das datas "(dd/mm)" da planilha, senão DiaRecorrencia.
	Dia         int  `json:"dia,omitempty"`
	DiaPlanilha bool `json:"dia_planilha,omitempty"`
}

type Contadores struct {
	Contas       int `json:"contas"`
	Saldos       int `json:"saldos"`
	Lancamentos  int `json:"lancamentos"`
	Compras      int `json:"compras"`
	Recorrencias int `json:"recorrencias"`
}

// Escolhas são as decisões do assistente, enviadas junto com o arquivo.
type Escolhas struct {
	DataSaldos string         `json:"data_saldos"`
	Contas     []EscConta     `json:"contas"`
	Cartoes    []EscCartao    `json:"cartoes"`
	Beneficio  PropBeneficio  `json:"beneficio"`
	Descricoes []EscDescricao `json:"descricoes"`
	Substituir bool           `json:"substituir"`
	// Origem e Arquivo vão só para o histórico; não fazem parte das escolhas salvas.
	Origem  string `json:"-"` // arquivo (padrão) ou sheets
	Arquivo string `json:"-"`
}

type EscConta struct {
	Nome     string `json:"nome"`
	Tipo     string `json:"tipo"`
	Moeda    string `json:"moeda"`
	Importar bool   `json:"importar"`
}

type EscCartao struct {
	Nome          string `json:"nome"` // nome lido da planilha (identifica o cartão)
	NovoNome      string `json:"novo_nome"`
	DiaFechamento int    `json:"dia_fechamento"`
	DiaVencimento int    `json:"dia_vencimento"`
	ContaID       *int64 `json:"conta_id"`
	ContaNome     string `json:"conta_nome"` // conta criada nesta importação
	// Ignorar: o cartão não é criado e as compras dele não entram; a linha da
	// fatura no fluxo vira lançamento comum, para os meses antigos não mudarem.
	Ignorar bool `json:"ignorar"`
}

type EscDescricao struct {
	Chave     string `json:"chave"`
	Tipo      string `json:"tipo"` // avulso, recorrencia ou ignorar
	ContaID   *int64 `json:"conta_id"`
	ContaNome string `json:"conta_nome"` // conta criada nesta importação
	// Dia do mês da recorrência (1 a 31); 0 = o da planilha ou DiaRecorrencia.
	Dia int `json:"dia,omitempty"`
}

// RecImportada é uma recorrência criada pela importação, para revisão no assistente.
type RecImportada struct {
	ID        int64  `json:"id"`
	Chave     string `json:"chave"`
	Descricao string `json:"descricao"`
	Valor     int64  `json:"valor"`
	Dia       int    `json:"dia"`
	Inicio    string `json:"inicio"`
	Meses     int    `json:"meses"` // meses seguidos na planilha
	Variavel  bool   `json:"variavel"`
}

// Resultado resume o que foi gravado e confere o TOTAL de cada mês com a planilha.
type Resultado struct {
	Contadores
	ContasCriadas   int           `json:"contas_criadas"`
	CartoesCriados  int           `json:"cartoes_criados"`
	MesesConferidos int           `json:"meses_conferidos"`
	Divergencias    []Divergencia `json:"divergencias"`
	Avisos          []string      `json:"avisos"`
	// RecorrenciasCriadas lista as recorrências criadas, para aceitar ou descartar em lote.
	RecorrenciasCriadas []RecImportada `json:"recorrencias_criadas"`
	// HistoricoID é o registro da importação no histórico.
	HistoricoID int64 `json:"historico_id"`
}

type Divergencia struct {
	Competencia string `json:"competencia"`
	Planilha    int64  `json:"planilha"`
	Sistema     int64  `json:"sistema"`
}

func (s *Store) idPorNome(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, tabela, nome string) (*int64, error) {
	var id int64
	err := q.QueryRowContext(ctx, `SELECT id FROM `+tabela+` WHERE nome = ? COLLATE NOCASE`, strings.TrimSpace(nome)).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &id, nil
}

func (s *Store) jaImportado(ctx context.Context) (bool, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT (SELECT COUNT(1) FROM lancamento WHERE origem = 'importado')
		+ (SELECT COUNT(1) FROM compra WHERE origem = 'importado') + (SELECT COUNT(1) FROM recorrencia WHERE importada = 1)`).Scan(&n)
	return n > 0, err
}

// Analisar lê o arquivo e monta a proposta, sem gravar nada.
func (s *Store) Analisar(ctx context.Context, dados []byte) (Analise, error) {
	p, err := Ler(dados)
	if err != nil {
		return Analise{}, invalido("%s", err.Error())
	}
	a := Analise{Abas: p.Abas, Inicio: p.primeiroMes(), Fim: p.ultimoMes(), DataSaldos: s.hoje(),
		Contas: []PropConta{}, Cartoes: []PropCartao{}, Descricoes: []PropDescricao{}, Avisos: append([]string{}, p.Avisos...)}
	if a.JaImportado, err = s.jaImportado(ctx); err != nil {
		return Analise{}, err
	}
	for _, c := range p.Contas {
		tipo, moeda := grupoTipo(c)
		id, err := s.idPorNome(ctx, s.DB, "conta", c.Nome)
		if err != nil {
			return Analise{}, err
		}
		a.Contas = append(a.Contas, PropConta{Nome: c.Nome, Tipo: tipo, Moeda: moeda, Saldo: c.Saldo, ContaID: id, Historico: len(c.Historico)})
		a.Contadores.Saldos += 1 + len(c.Historico)
	}
	a.Contadores.Contas = len(a.Contas)

	// Benefício: conta de benefício existente, senão uma nova "VA/VR".
	a.Beneficio.Nome = "VA/VR"
	var benID int64
	var benNome string
	if err := s.DB.QueryRowContext(ctx, `SELECT id, nome FROM conta WHERE tipo = 'beneficio' AND arquivada_em IS NULL ORDER BY id LIMIT 1`).Scan(&benID, &benNome); err == nil {
		a.Beneficio.ContaID, a.Beneficio.Nome = &benID, benNome
	} else if !errors.Is(err, sql.ErrNoRows) {
		return Analise{}, err
	}

	ultimo := p.ultimoMes()
	for _, d := range p.descricoes() {
		pd := PropDescricao{Chave: d.chave, Descricao: d.texto, Bloco: d.bloco, Tipo: "avulso", Ocorrencias: d.ocorr,
			UltimoValor: d.ultimoValor(), Variavel: d.variavel(), Sugerida: d.sugerida(ultimo), Dia: DiaRecorrencia}
		if dp := d.diaPlanilha(); dp > 0 {
			pd.Dia, pd.DiaPlanilha = dp, true
		}
		if pd.Sugerida {
			pd.Tipo = "recorrencia"
			a.Contadores.Recorrencias++
		}
		if d.bloco == BlocoBeneficio {
			a.Beneficio.Usado = true
		}
		a.Contadores.Lancamentos += d.ocorr
		a.Descricoes = append(a.Descricoes, pd)
	}
	// Linhas de fatura do fluxo (viram a linha calculada do cartão).
	vistas := map[string]bool{}
	for _, m := range p.Meses {
		for _, fa := range m.Faturas {
			if fa.Linha == "" || vistas[chave(fa.Linha)] {
				continue
			}
			vistas[chave(fa.Linha)] = true
			a.Descricoes = append(a.Descricoes, PropDescricao{Chave: BlocoFatura + ":" + chave(fa.Linha), Descricao: fa.Linha,
				Bloco: BlocoFatura, Tipo: "fatura", Cartao: fa.Cartao, Ocorrencias: 1})
		}
	}
	cs, nomes := p.compras()
	porCartao := map[string]int{}
	porDesc := map[string]*PropDescricao{}
	var descCartao []*PropDescricao
	for _, c := range cs {
		porCartao[c.cartao]++
		k := c.chaveDesc()
		if d, ok := porDesc[k]; ok {
			d.Ocorrencias++
			continue
		}
		tipo := "compra"
		if c.parcelas > 1 {
			tipo = "parcela"
		}
		d := &PropDescricao{Chave: k, Descricao: c.descricao, Bloco: BlocoCartao, Tipo: tipo, Cartao: nomeCartao(nomes, c.cartao),
			Parcelas: c.parcelas, Ocorrencias: 1, UltimoValor: c.valores[maiorN(c.valores)]}
		porDesc[k] = d
		descCartao = append(descCartao, d)
	}
	for _, d := range descCartao {
		a.Descricoes = append(a.Descricoes, *d)
	}
	a.Contadores.Compras = len(cs)
	for _, n := range nomes {
		pc := PropCartao{Nome: n, DiaFechamento: 3, DiaVencimento: 10, Compras: porCartao[chave(n)]}
		var id int64
		err := s.DB.QueryRowContext(ctx, `SELECT id, dia_fechamento, dia_vencimento, conta_id FROM cartao WHERE nome = ? COLLATE NOCASE`, n).
			Scan(&id, &pc.DiaFechamento, &pc.DiaVencimento, &pc.ContaID)
		if err == nil {
			pc.CartaoID = &id
		} else if !errors.Is(err, sql.ErrNoRows) {
			return Analise{}, err
		}
		a.Cartoes = append(a.Cartoes, pc)
	}
	return a, nil
}

func nomeCartao(nomes []string, k string) string {
	for _, n := range nomes {
		if chave(n) == k {
			return n
		}
	}
	return k
}

func maiorN(m map[int]int64) int {
	x := 0
	for n := range m {
		if n > x {
			x = n
		}
	}
	return x
}

// EscolhasPadrao aceita a proposta da análise como está: todas as contas, cartões com
// os dias propostos e cada descrição com o tipo sugerido.
func EscolhasPadrao(a Analise) Escolhas {
	e := Escolhas{DataSaldos: a.DataSaldos, Beneficio: a.Beneficio, Substituir: a.JaImportado}
	for _, c := range a.Contas {
		e.Contas = append(e.Contas, EscConta{Nome: c.Nome, Tipo: c.Tipo, Moeda: c.Moeda, Importar: true})
	}
	for _, c := range a.Cartoes {
		e.Cartoes = append(e.Cartoes, EscCartao{Nome: c.Nome, DiaFechamento: c.DiaFechamento, DiaVencimento: c.DiaVencimento, ContaID: c.ContaID})
	}
	for _, d := range a.Descricoes {
		if d.Bloco == BlocoMov || d.Bloco == BlocoBeneficio {
			e.Descricoes = append(e.Descricoes, EscDescricao{Chave: d.Chave, Tipo: d.Tipo, ContaID: d.ContaID, Dia: d.Dia})
		}
	}
	return e
}
