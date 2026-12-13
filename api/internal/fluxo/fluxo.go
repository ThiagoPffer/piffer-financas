// Package fluxo mantém os lançamentos e monta as visões mensal e anual,
// no formato da planilha (TOTAL, ACUMULADO NO ANO e bloco VA/VR à parte).
package fluxo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/ThiagoPffer/piffer-financas/api/internal/cartoes"
)

var ErrNaoEncontrado = errors.New("lançamento não encontrado")

// ErrValidacao descreve um dado de entrada inválido.
type ErrValidacao struct{ Msg string }

func (e *ErrValidacao) Error() string { return e.Msg }

func invalido(f string, a ...any) error { return &ErrValidacao{Msg: fmt.Sprintf(f, a...)} }

// Lancamento é uma entrada (valor > 0) ou saída (valor < 0) numa competência.
type Lancamento struct {
	ID          int64   `json:"id"`
	Descricao   string  `json:"descricao"`
	Valor       int64   `json:"valor"`
	Data        string  `json:"data"`
	Competencia string  `json:"competencia"`
	ContaID     *int64  `json:"conta_id"`
	ContaNome   *string `json:"conta_nome"`
	Beneficio   bool    `json:"beneficio"`
	Origem      string  `json:"origem"`
	// CartaoID vem preenchido nas linhas de fatura (origem "fatura"), que são
	// calculadas a partir das parcelas e não podem ser editadas.
	CartaoID *int64 `json:"cartao_id,omitempty"`
	// RecorrenciaID liga o lançamento à recorrência que o gerou.
	RecorrenciaID *int64 `json:"recorrencia_id"`
	// Ajustado: lançamento gerado e editado à mão; a recorrência não o sobrescreve.
	Ajustado bool `json:"ajustado"`
	// Previsto: recorrência ainda não ajustada ou fatura com vencimento futuro.
	Previsto bool `json:"previsto"`
}

// Store acessa o banco.
type Store struct {
	DB     *sql.DB
	Cartao *cartoes.Store
	Now    func() time.Time
}

// New cria o Store.
func New(db *sql.DB) *Store { return &Store{DB: db, Cartao: cartoes.New(db), Now: time.Now} }

// hoje é a data corrente no fuso de Brasília.
func (s *Store) hoje() time.Time {
	h := s.Now().In(time.FixedZone("BRT", -3*3600))
	return time.Date(h.Year(), h.Month(), h.Day(), 0, 0, 0, 0, time.UTC)
}

func (s *Store) hojeISO() string { return s.hoje().Format(time.DateOnly) }

func (s *Store) mesAtual() string { return s.hoje().Format("2006-01") }

const selectLanc = `SELECT l.id, l.descricao, l.valor, l.data, l.competencia, l.conta_id, c.nome,
	COALESCE(c.tipo = 'beneficio', 0), l.origem, l.recorrencia_id, l.ajustado
	FROM lancamento l LEFT JOIN conta c ON c.id = l.conta_id`

func (s *Store) scan(row interface{ Scan(...any) error }) (Lancamento, error) {
	var l Lancamento
	var ben, aj int
	err := row.Scan(&l.ID, &l.Descricao, &l.Valor, &l.Data, &l.Competencia, &l.ContaID, &l.ContaNome, &ben, &l.Origem, &l.RecorrenciaID, &aj)
	l.Beneficio = ben == 1
	l.Ajustado = aj == 1
	l.Previsto = l.RecorrenciaID != nil && !l.Ajustado && l.Data > s.hojeISO()
	return l, err
}

// Obter devolve um lançamento.
func (s *Store) Obter(ctx context.Context, id int64) (Lancamento, error) {
	l, err := s.scan(s.DB.QueryRowContext(ctx, selectLanc+` WHERE l.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return l, ErrNaoEncontrado
	}
	return l, err
}

// Dados são os campos editáveis de um lançamento.
type Dados struct {
	Descricao   string `json:"descricao"`
	Valor       int64  `json:"valor"`
	Data        string `json:"data"`
	Competencia string `json:"competencia"`
	ContaID     *int64 `json:"conta_id"`
}

// ValidarCompetencia confere o formato AAAA-MM.
func ValidarCompetencia(c string) error {
	if _, err := time.Parse("2006-01", c); err != nil {
		return invalido("competência inválida: %q (use AAAA-MM)", c)
	}
	return nil
}

func (s *Store) validar(ctx context.Context, d *Dados) error {
	d.Descricao = strings.TrimSpace(d.Descricao)
	if d.Descricao == "" {
		return invalido("descrição obrigatória")
	}
	if d.Valor == 0 {
		return invalido("valor não pode ser zero")
	}
	if _, err := time.Parse(time.DateOnly, d.Data); err != nil {
		return invalido("data inválida: %q (use AAAA-MM-DD)", d.Data)
	}
	if d.Competencia == "" {
		d.Competencia = d.Data[:7]
	}
	if err := ValidarCompetencia(d.Competencia); err != nil {
		return err
	}
	if d.ContaID != nil {
		var arquivada sql.NullString
		err := s.DB.QueryRowContext(ctx, `SELECT arquivada_em FROM conta WHERE id = ?`, *d.ContaID).Scan(&arquivada)
		if errors.Is(err, sql.ErrNoRows) {
			return invalido("conta %d não existe", *d.ContaID)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// Criar grava um lançamento com a origem informada (manual se vazia).
func (s *Store) Criar(ctx context.Context, d Dados, origem string) (Lancamento, error) {
	if err := s.validar(ctx, &d); err != nil {
		return Lancamento{}, err
	}
	if origem == "" {
		origem = "manual"
	}
	res, err := s.DB.ExecContext(ctx, `INSERT INTO lancamento(descricao, valor, data, competencia, conta_id, origem) VALUES (?, ?, ?, ?, ?, ?)`,
		d.Descricao, d.Valor, d.Data, d.Competencia, d.ContaID, origem)
	if err != nil {
		return Lancamento{}, err
	}
	id, _ := res.LastInsertId()
	return s.Obter(ctx, id)
}

// Alterar substitui os campos editáveis. Num lançamento gerado por recorrência,
// marca como ajustado para que mudanças na recorrência não o sobrescrevam.
func (s *Store) Alterar(ctx context.Context, id int64, d Dados) (Lancamento, error) {
	if err := s.validar(ctx, &d); err != nil {
		return Lancamento{}, err
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE lancamento SET descricao = ?, valor = ?, data = ?, competencia = ?, conta_id = ?,
		ajustado = (recorrencia_id IS NOT NULL), alterado_em = strftime('%Y-%m-%dT%H:%M:%SZ','now') WHERE id = ?`,
		d.Descricao, d.Valor, d.Data, d.Competencia, d.ContaID, id)
	if err != nil {
		return Lancamento{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Lancamento{}, ErrNaoEncontrado
	}
	return s.Obter(ctx, id)
}

// Excluir remove um lançamento. Se veio de recorrência, o mês fica marcado
// para não ser gerado de novo.
func (s *Store) Excluir(ctx context.Context, id int64) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO recorrencia_pulo(recorrencia_id, competencia)
		SELECT recorrencia_id, recorrencia_mes FROM lancamento WHERE id = ? AND recorrencia_id IS NOT NULL`, id); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM lancamento WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNaoEncontrado
	}
	return tx.Commit()
}

// doAno lista os lançamentos com competência no ano, mais as linhas de fatura
// calculadas, ordenados por competência e data.
func (s *Store) doAno(ctx context.Context, ano int) ([]Lancamento, error) {
	if err := s.Sincronizar(ctx); err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, selectLanc+` WHERE l.competencia BETWEEN ? AND ? ORDER BY l.competencia, l.data, l.id`,
		fmt.Sprintf("%04d-01", ano), fmt.Sprintf("%04d-12", ano))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Lancamento
	for rows.Next() {
		l, err := s.scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	fats, err := s.Cartao.TotaisNoAno(ctx, ano)
	if err != nil {
		return nil, err
	}
	for _, f := range fats {
		id := f.CartaoID
		out = append(out, Lancamento{
			Descricao: "Fatura " + f.Nome, Valor: f.Total, Data: f.Vencimento, Competencia: f.Competencia,
			ContaID: f.ContaID, ContaNome: f.ContaNome, Beneficio: f.Beneficio, Origem: "fatura", CartaoID: &id,
			Previsto: f.Vencimento > s.hojeISO(),
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Competencia != out[j].Competencia {
			return out[i].Competencia < out[j].Competencia
		}
		return out[i].Data < out[j].Data
	})
	return out, nil
}

// saldoBeneficioAntes soma os lançamentos de contas de benefício antes do ano.
func (s *Store) saldoBeneficioAntes(ctx context.Context, ano int) (int64, error) {
	var v int64
	err := s.DB.QueryRowContext(ctx, `SELECT COALESCE(SUM(l.valor), 0) FROM lancamento l JOIN conta c ON c.id = l.conta_id
		WHERE c.tipo = 'beneficio' AND l.competencia < ?`, fmt.Sprintf("%04d-01", ano)).Scan(&v)
	return v, err
}
