package cartoes

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	ErrNaoEncontrado = errors.New("não encontrado")
	ErrNomeDuplicado = errors.New("já existe um cartão com esse nome")
	ErrTemCompras    = errors.New("cartão com compras não pode ser excluído; arquive")
)

// ErrValidacao descreve um dado de entrada inválido.
type ErrValidacao struct{ Msg string }

func (e *ErrValidacao) Error() string { return e.Msg }

func invalido(f string, a ...any) error { return &ErrValidacao{Msg: fmt.Sprintf(f, a...)} }

// Cartao de crédito.
type Cartao struct {
	ID            int64   `json:"id"`
	Nome          string  `json:"nome"`
	DiaFechamento int     `json:"dia_fechamento"`
	DiaVencimento int     `json:"dia_vencimento"`
	ContaID       *int64  `json:"conta_id"`
	ContaNome     *string `json:"conta_nome"`
	ArquivadoEm   *string `json:"arquivado_em"`
}

// Store acessa o banco.
type Store struct {
	DB  *sql.DB
	Now func() time.Time
}

// New cria o Store.
func New(db *sql.DB) *Store { return &Store{DB: db, Now: time.Now} }

func (s *Store) hoje() time.Time {
	h := s.Now().In(time.FixedZone("BRT", -3*3600))
	return time.Date(h.Year(), h.Month(), h.Day(), 0, 0, 0, 0, time.UTC)
}

const selectCartao = `SELECT k.id, k.nome, k.dia_fechamento, k.dia_vencimento, k.conta_id, c.nome, k.arquivado_em
	FROM cartao k LEFT JOIN conta c ON c.id = k.conta_id`

func scanCartao(r interface{ Scan(...any) error }) (Cartao, error) {
	var k Cartao
	err := r.Scan(&k.ID, &k.Nome, &k.DiaFechamento, &k.DiaVencimento, &k.ContaID, &k.ContaNome, &k.ArquivadoEm)
	return k, err
}

// Listar devolve os cartões ativos (ou todos).
func (s *Store) Listar(ctx context.Context, todos bool) ([]Cartao, error) {
	q := selectCartao
	if !todos {
		q += ` WHERE k.arquivado_em IS NULL`
	}
	rows, err := s.DB.QueryContext(ctx, q+` ORDER BY k.nome`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Cartao{}
	for rows.Next() {
		k, err := scanCartao(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// Obter devolve um cartão.
func (s *Store) Obter(ctx context.Context, id int64) (Cartao, error) {
	k, err := scanCartao(s.DB.QueryRowContext(ctx, selectCartao+` WHERE k.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return k, ErrNaoEncontrado
	}
	return k, err
}

// DadosCartao são os campos editáveis.
type DadosCartao struct {
	Nome          string `json:"nome"`
	DiaFechamento int    `json:"dia_fechamento"`
	DiaVencimento int    `json:"dia_vencimento"`
	ContaID       *int64 `json:"conta_id"`
	Arquivado     *bool  `json:"arquivado"`
}

func (d *DadosCartao) validar() error {
	d.Nome = strings.TrimSpace(d.Nome)
	if d.Nome == "" {
		return invalido("nome obrigatório")
	}
	if d.DiaFechamento < 1 || d.DiaFechamento > 31 || d.DiaVencimento < 1 || d.DiaVencimento > 31 {
		return invalido("dias de fechamento e vencimento devem estar entre 1 e 31")
	}
	return nil
}

// Criar cadastra um cartão.
func (s *Store) Criar(ctx context.Context, d DadosCartao) (Cartao, error) {
	if err := d.validar(); err != nil {
		return Cartao{}, err
	}
	res, err := s.DB.ExecContext(ctx, `INSERT INTO cartao(nome, dia_fechamento, dia_vencimento, conta_id) VALUES (?, ?, ?, ?)`,
		d.Nome, d.DiaFechamento, d.DiaVencimento, d.ContaID)
	if err != nil {
		return Cartao{}, traduzir(err)
	}
	id, _ := res.LastInsertId()
	return s.Obter(ctx, id)
}

// Alterar muda o cartão. Mudar dias de fechamento/vencimento não move compras já lançadas.
func (s *Store) Alterar(ctx context.Context, id int64, d DadosCartao) (Cartao, error) {
	if err := d.validar(); err != nil {
		return Cartao{}, err
	}
	atual, err := s.Obter(ctx, id)
	if err != nil {
		return atual, err
	}
	arq := atual.ArquivadoEm
	if d.Arquivado != nil {
		if *d.Arquivado && arq == nil {
			h := s.hoje().Format(time.DateOnly)
			arq = &h
		} else if !*d.Arquivado {
			arq = nil
		}
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE cartao SET nome = ?, dia_fechamento = ?, dia_vencimento = ?, conta_id = ?, arquivado_em = ? WHERE id = ?`,
		d.Nome, d.DiaFechamento, d.DiaVencimento, d.ContaID, arq, id)
	if err != nil {
		return Cartao{}, traduzir(err)
	}
	return s.Obter(ctx, id)
}

// Excluir remove um cartão sem compras.
func (s *Store) Excluir(ctx context.Context, id int64) error {
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(1) FROM compra WHERE cartao_id = ?`, id).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return ErrTemCompras
	}
	res, err := s.DB.ExecContext(ctx, `DELETE FROM cartao WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if k, _ := res.RowsAffected(); k == 0 {
		return ErrNaoEncontrado
	}
	return nil
}

func traduzir(err error) error {
	if strings.Contains(err.Error(), "UNIQUE constraint failed: cartao.nome") {
		return ErrNomeDuplicado
	}
	if strings.Contains(err.Error(), "FOREIGN KEY constraint failed") {
		return invalido("conta pagadora inexistente")
	}
	return err
}
