// Package contas mantém o cadastro de contas e o histórico de saldos.
// Valores em centavos inteiros, na moeda da conta.
package contas

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Tipos de conta.
const (
	Corrente     = "corrente"
	Investimento = "investimento"
	NaoLiquido   = "nao_liquido"
	Beneficio    = "beneficio"
)

var (
	ErrNaoEncontrada = errors.New("não encontrado")
	ErrTemHistorico  = errors.New("conta com histórico não pode ser excluída; arquive")
	ErrNomeDuplicado = errors.New("já existe uma conta com esse nome")
)

// ErrValidacao descreve um dado de entrada inválido.
type ErrValidacao struct{ Msg string }

func (e *ErrValidacao) Error() string { return e.Msg }

func invalido(f string, a ...any) error { return &ErrValidacao{Msg: fmt.Sprintf(f, a...)} }

// Conta com o saldo mais recente.
type Conta struct {
	ID          int64   `json:"id"`
	Nome        string  `json:"nome"`
	Tipo        string  `json:"tipo"`
	Moeda       string  `json:"moeda"`
	SomaTotal   bool    `json:"soma_total"`
	Ordem       int     `json:"ordem"`
	ArquivadaEm *string `json:"arquivada_em"`
	Saldo       *int64  `json:"saldo"`
	DataSaldo   *string `json:"data_saldo"`
}

// Store acessa o banco.
type Store struct {
	DB  *sql.DB
	Now func() time.Time
}

// New cria o Store.
func New(db *sql.DB) *Store { return &Store{DB: db, Now: time.Now} }

// Hoje no fuso de Brasília.
func (s *Store) Hoje() string {
	return s.Now().In(time.FixedZone("BRT", -3*3600)).Format(time.DateOnly)
}

const selectConta = `SELECT c.id, c.nome, c.tipo, c.moeda, c.soma_total, c.ordem, c.arquivada_em,
	(SELECT valor FROM saldo WHERE conta_id = c.id ORDER BY data DESC LIMIT 1),
	(SELECT data FROM saldo WHERE conta_id = c.id ORDER BY data DESC LIMIT 1)
	FROM conta c`

func scanConta(row interface{ Scan(...any) error }) (Conta, error) {
	var c Conta
	var soma int
	err := row.Scan(&c.ID, &c.Nome, &c.Tipo, &c.Moeda, &soma, &c.Ordem, &c.ArquivadaEm, &c.Saldo, &c.DataSaldo)
	c.SomaTotal = soma == 1
	return c, err
}

// Listar devolve as contas ativas (ou todas) ordenadas por tipo, ordem e nome.
func (s *Store) Listar(ctx context.Context, incluirArquivadas bool) ([]Conta, error) {
	q := selectConta
	if !incluirArquivadas {
		q += ` WHERE c.arquivada_em IS NULL`
	}
	q += ` ORDER BY CASE c.tipo WHEN 'corrente' THEN 0 WHEN 'investimento' THEN 1 WHEN 'nao_liquido' THEN 2 ELSE 3 END, c.ordem, c.id`
	rows, err := s.DB.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Conta{}
	for rows.Next() {
		c, err := scanConta(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// Obter devolve uma conta.
func (s *Store) Obter(ctx context.Context, id int64) (Conta, error) {
	c, err := scanConta(s.DB.QueryRowContext(ctx, selectConta+` WHERE c.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return c, ErrNaoEncontrada
	}
	return c, err
}

// NovaConta são os dados de criação.
type NovaConta struct {
	Nome         string `json:"nome"`
	Tipo         string `json:"tipo"`
	Moeda        string `json:"moeda"`
	SomaTotal    *bool  `json:"soma_total"`
	SaldoInicial *int64 `json:"saldo_inicial"`
	Data         string `json:"data"`
}

func validarTipoMoeda(tipo, moeda string) error {
	switch tipo {
	case Corrente, Investimento, NaoLiquido, Beneficio:
	default:
		return invalido("tipo inválido: %q", tipo)
	}
	switch moeda {
	case "BRL", "USD":
	default:
		return invalido("moeda inválida: %q", moeda)
	}
	if tipo == Beneficio && moeda != "BRL" {
		return invalido("conta de benefício deve ser em BRL")
	}
	return nil
}

// ValidarData confere o formato AAAA-MM-DD.
func ValidarData(d string) error {
	if _, err := time.Parse(time.DateOnly, d); err != nil {
		return invalido("data inválida: %q (use AAAA-MM-DD)", d)
	}
	return nil
}

// Criar cadastra a conta e, se informado, o saldo inicial.
func (s *Store) Criar(ctx context.Context, n NovaConta) (Conta, error) {
	n.Nome = strings.TrimSpace(n.Nome)
	if n.Nome == "" {
		return Conta{}, invalido("nome obrigatório")
	}
	if n.Moeda == "" {
		n.Moeda = "BRL"
	}
	if err := validarTipoMoeda(n.Tipo, n.Moeda); err != nil {
		return Conta{}, err
	}
	soma := true
	if n.SomaTotal != nil {
		soma = *n.SomaTotal
	}
	if n.Data == "" {
		n.Data = s.Hoje()
	}
	if err := ValidarData(n.Data); err != nil {
		return Conta{}, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Conta{}, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `INSERT INTO conta(nome, tipo, moeda, soma_total, ordem)
		VALUES (?, ?, ?, ?, (SELECT COALESCE(MAX(ordem),0)+1 FROM conta))`, n.Nome, n.Tipo, n.Moeda, boolInt(soma))
	if err != nil {
		return Conta{}, traduzir(err)
	}
	id, _ := res.LastInsertId()
	if n.SaldoInicial != nil {
		if _, err := tx.ExecContext(ctx, `INSERT INTO saldo(conta_id, data, valor) VALUES (?, ?, ?)`, id, n.Data, *n.SaldoInicial); err != nil {
			return Conta{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return Conta{}, err
	}
	return s.Obter(ctx, id)
}

// Alteracao muda campos da conta; nil mantém.
type Alteracao struct {
	Nome      *string `json:"nome"`
	Tipo      *string `json:"tipo"`
	SomaTotal *bool   `json:"soma_total"`
	Ordem     *int    `json:"ordem"`
	Arquivada *bool   `json:"arquivada"`
}

// Alterar aplica a alteração. A moeda não muda depois de criada.
func (s *Store) Alterar(ctx context.Context, id int64, a Alteracao) (Conta, error) {
	c, err := s.Obter(ctx, id)
	if err != nil {
		return c, err
	}
	if a.Nome != nil {
		c.Nome = strings.TrimSpace(*a.Nome)
		if c.Nome == "" {
			return c, invalido("nome obrigatório")
		}
	}
	if a.Tipo != nil {
		if err := validarTipoMoeda(*a.Tipo, c.Moeda); err != nil {
			return c, err
		}
		c.Tipo = *a.Tipo
	}
	if a.SomaTotal != nil {
		c.SomaTotal = *a.SomaTotal
	}
	if a.Ordem != nil {
		c.Ordem = *a.Ordem
	}
	if a.Arquivada != nil {
		if *a.Arquivada && c.ArquivadaEm == nil {
			h := s.Hoje()
			c.ArquivadaEm = &h
		} else if !*a.Arquivada {
			c.ArquivadaEm = nil
		}
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE conta SET nome = ?, tipo = ?, soma_total = ?, ordem = ?, arquivada_em = ? WHERE id = ?`,
		c.Nome, c.Tipo, boolInt(c.SomaTotal), c.Ordem, c.ArquivadaEm, id)
	if err != nil {
		return c, traduzir(err)
	}
	return s.Obter(ctx, id)
}

// Excluir remove uma conta sem histórico.
func (s *Store) Excluir(ctx context.Context, id int64) error {
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(1) FROM saldo WHERE conta_id = ?`, id).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return ErrTemHistorico
	}
	res, err := s.DB.ExecContext(ctx, `DELETE FROM conta WHERE id = ?`, id)
	if err != nil {
		return traduzir(err)
	}
	if k, _ := res.RowsAffected(); k == 0 {
		return ErrNaoEncontrada
	}
	return nil
}

func traduzir(err error) error {
	msg := err.Error()
	switch {
	case strings.Contains(msg, "UNIQUE constraint failed: conta.nome"):
		return ErrNomeDuplicado
	case strings.Contains(msg, "FOREIGN KEY constraint failed"):
		return ErrTemHistorico
	}
	return err
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
