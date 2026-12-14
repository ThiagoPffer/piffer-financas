package importacao

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// ErrNaoEncontrado: registro do histórico inexistente.
var ErrNaoEncontrado = errors.New("importação não encontrada")

// Historico é uma importação gravada, pelo assistente ou pela sincronização.
type Historico struct {
	ID           int64      `json:"id"`
	CriadoEm     string     `json:"criado_em"`
	Origem       string     `json:"origem"`
	Arquivo      string     `json:"arquivo"`
	Substituiu   bool       `json:"substituiu"`
	Inicio       string     `json:"inicio"`
	Fim          string     `json:"fim"`
	Divergencias int        `json:"divergencias"`
	Resultado    *Resultado `json:"resultado,omitempty"` // só no detalhe
}

// registrar grava a importação no histórico. Roda depois do commit: uma falha aqui
// não desfaz os dados, mas é devolvida para não passar despercebida.
func (s *Store) registrar(ctx context.Context, p *Planilha, e Escolhas, r *Resultado) error {
	origem := e.Origem
	if origem == "" {
		origem = "arquivo"
	}
	j, err := json.Marshal(r)
	if err != nil {
		return err
	}
	res, err := s.DB.ExecContext(ctx, `INSERT INTO importacao(criado_em, origem, arquivo, substituiu, inicio, fim, divergencias, resultado)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		s.Now().UTC().Format(time.RFC3339), origem, e.Arquivo, e.Substituir, p.primeiroMes(), p.ultimoMes(), len(r.Divergencias), string(j))
	if err != nil {
		return err
	}
	r.HistoricoID, err = res.LastInsertId()
	return err
}

// ListarHistorico devolve as importações mais recentes primeiro, sem o detalhe.
func (s *Store) ListarHistorico(ctx context.Context, limite int) ([]Historico, error) {
	if limite <= 0 || limite > 500 {
		limite = 100
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id, criado_em, origem, arquivo, substituiu, inicio, fim, divergencias
		FROM importacao ORDER BY id DESC LIMIT ?`, limite)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Historico{}
	for rows.Next() {
		var h Historico
		if err := rows.Scan(&h.ID, &h.CriadoEm, &h.Origem, &h.Arquivo, &h.Substituiu, &h.Inicio, &h.Fim, &h.Divergencias); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// ObterHistorico devolve uma importação com contadores, divergências e avisos.
func (s *Store) ObterHistorico(ctx context.Context, id int64) (Historico, error) {
	var h Historico
	var j string
	err := s.DB.QueryRowContext(ctx, `SELECT id, criado_em, origem, arquivo, substituiu, inicio, fim, divergencias, resultado
		FROM importacao WHERE id = ?`, id).Scan(&h.ID, &h.CriadoEm, &h.Origem, &h.Arquivo, &h.Substituiu, &h.Inicio, &h.Fim, &h.Divergencias, &j)
	if errors.Is(err, sql.ErrNoRows) {
		return h, ErrNaoEncontrado
	}
	if err != nil {
		return h, err
	}
	h.Resultado = &Resultado{}
	if err := json.Unmarshal([]byte(j), h.Resultado); err != nil {
		return h, err
	}
	return h, nil
}
