package cartoes

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// Compra no cartão com suas parcelas.
type Compra struct {
	ID             int64     `json:"id"`
	CartaoID       int64     `json:"cartao_id"`
	Descricao      string    `json:"descricao"`
	Data           string    `json:"data"`
	ValorTotal     int64     `json:"valor_total"`
	Parcelas       int       `json:"parcelas"`
	PrimeiraFatura string    `json:"primeira_fatura"`
	Origem         string    `json:"origem"`
	Lista          []Parcela `json:"lista_parcelas,omitempty"`
}

// DadosCompra são os campos de criação/edição. PrimeiraFatura vazia é calculada pela data.
type DadosCompra struct {
	CartaoID       int64  `json:"cartao_id"`
	Descricao      string `json:"descricao"`
	Data           string `json:"data"`
	ValorTotal     int64  `json:"valor_total"`
	Parcelas       int    `json:"parcelas"`
	PrimeiraFatura string `json:"primeira_fatura"`
}

// Simular valida os dados e calcula as parcelas sem gravar.
func (s *Store) Simular(ctx context.Context, d *DadosCompra) ([]Parcela, error) {
	d.Descricao = strings.TrimSpace(d.Descricao)
	if d.Descricao == "" {
		return nil, invalido("descrição obrigatória")
	}
	if d.ValorTotal == 0 {
		return nil, invalido("valor não pode ser zero")
	}
	if d.Parcelas == 0 {
		d.Parcelas = 1
	}
	if d.Parcelas < 1 || d.Parcelas > 72 {
		return nil, invalido("parcelas devem estar entre 1 e 72")
	}
	data, err := time.Parse(time.DateOnly, d.Data)
	if err != nil {
		return nil, invalido("data inválida: %q (use AAAA-MM-DD)", d.Data)
	}
	k, err := s.Obter(ctx, d.CartaoID)
	if errors.Is(err, ErrNaoEncontrado) {
		return nil, invalido("cartão %d não existe", d.CartaoID)
	} else if err != nil {
		return nil, err
	}
	if d.PrimeiraFatura == "" {
		d.PrimeiraFatura = FaturaDaCompra(data, k.DiaFechamento, k.DiaVencimento)
	} else if _, err := time.Parse("2006-01", d.PrimeiraFatura); err != nil {
		return nil, invalido("primeira fatura inválida: %q (use AAAA-MM)", d.PrimeiraFatura)
	}
	return Parcelar(d.ValorTotal, d.Parcelas, d.PrimeiraFatura), nil
}

// CriarCompra grava a compra e gera as parcelas.
func (s *Store) CriarCompra(ctx context.Context, d DadosCompra, origem string) (Compra, error) {
	ps, err := s.Simular(ctx, &d)
	if err != nil {
		return Compra{}, err
	}
	if origem == "" {
		origem = "manual"
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Compra{}, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `INSERT INTO compra(cartao_id, descricao, data, valor_total, parcelas, primeira_fatura, origem) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		d.CartaoID, d.Descricao, d.Data, d.ValorTotal, d.Parcelas, d.PrimeiraFatura, origem)
	if err != nil {
		return Compra{}, err
	}
	id, _ := res.LastInsertId()
	if err := gravarParcelas(ctx, tx, id, ps); err != nil {
		return Compra{}, err
	}
	if err := tx.Commit(); err != nil {
		return Compra{}, err
	}
	return s.ObterCompra(ctx, id)
}

// AlterarCompra substitui a compra e recria todas as parcelas.
func (s *Store) AlterarCompra(ctx context.Context, id int64, d DadosCompra) (Compra, error) {
	ps, err := s.Simular(ctx, &d)
	if err != nil {
		return Compra{}, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Compra{}, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE compra SET cartao_id = ?, descricao = ?, data = ?, valor_total = ?, parcelas = ?, primeira_fatura = ? WHERE id = ?`,
		d.CartaoID, d.Descricao, d.Data, d.ValorTotal, d.Parcelas, d.PrimeiraFatura, id)
	if err != nil {
		return Compra{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Compra{}, ErrNaoEncontrado
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM parcela WHERE compra_id = ?`, id); err != nil {
		return Compra{}, err
	}
	if err := gravarParcelas(ctx, tx, id, ps); err != nil {
		return Compra{}, err
	}
	if err := tx.Commit(); err != nil {
		return Compra{}, err
	}
	return s.ObterCompra(ctx, id)
}

func gravarParcelas(ctx context.Context, tx *sql.Tx, compraID int64, ps []Parcela) error {
	for _, p := range ps {
		if _, err := tx.ExecContext(ctx, `INSERT INTO parcela(compra_id, n, valor, fatura) VALUES (?, ?, ?, ?)`, compraID, p.N, p.Valor, p.Fatura); err != nil {
			return err
		}
	}
	return nil
}

// ExcluirCompra remove a compra e todas as parcelas.
func (s *Store) ExcluirCompra(ctx context.Context, id int64) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM compra WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNaoEncontrado
	}
	return nil
}

// ObterCompra devolve a compra com as parcelas.
func (s *Store) ObterCompra(ctx context.Context, id int64) (Compra, error) {
	var c Compra
	err := s.DB.QueryRowContext(ctx, `SELECT id, cartao_id, descricao, data, valor_total, parcelas, primeira_fatura, origem FROM compra WHERE id = ?`, id).
		Scan(&c.ID, &c.CartaoID, &c.Descricao, &c.Data, &c.ValorTotal, &c.Parcelas, &c.PrimeiraFatura, &c.Origem)
	if errors.Is(err, sql.ErrNoRows) {
		return c, ErrNaoEncontrado
	}
	if err != nil {
		return c, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT n, valor, fatura FROM parcela WHERE compra_id = ? ORDER BY n`, id)
	if err != nil {
		return c, err
	}
	defer rows.Close()
	for rows.Next() {
		var p Parcela
		if err := rows.Scan(&p.N, &p.Valor, &p.Fatura); err != nil {
			return c, err
		}
		c.Lista = append(c.Lista, p)
	}
	return c, rows.Err()
}
