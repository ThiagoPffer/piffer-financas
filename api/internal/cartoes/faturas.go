package cartoes

import (
	"context"
	"fmt"
	"time"
)

// ItemFatura é uma parcela (ou compra à vista) numa fatura.
type ItemFatura struct {
	CompraID  int64  `json:"compra_id"`
	Data      string `json:"data"`
	Descricao string `json:"descricao"`
	N         int    `json:"n"`
	Parcelas  int    `json:"parcelas"`
	Valor     int64  `json:"valor"`
}

// Comprometido é o total de parcelas já lançadas numa fatura futura.
type Comprometido struct {
	Competencia string `json:"competencia"`
	Total       int64  `json:"total"`
}

// DetalheFatura é a fatura de um cartão numa competência.
type DetalheFatura struct {
	Cartao       Cartao         `json:"cartao"`
	Fatura       Fatura         `json:"fatura"`
	Situacao     string         `json:"situacao"` // aberta, fechada
	Itens        []ItemFatura   `json:"itens"`
	Total        int64          `json:"total"`
	Comprometido []Comprometido `json:"comprometido"` // próximos 6 meses
}

// ResumoFatura alimenta a lista de cartões e o Início.
type ResumoFatura struct {
	Cartao   Cartao `json:"cartao"`
	Fatura   Fatura `json:"fatura"`
	Situacao string `json:"situacao"`
	Total    int64  `json:"total"`
	Itens    int    `json:"itens"`
}

func (s *Store) situacao(f Fatura) string {
	if s.hoje().After(f.Fechamento) {
		return "fechada"
	}
	return "aberta"
}

// Detalhe monta a fatura de um cartão.
func (s *Store) Detalhe(ctx context.Context, cartaoID int64, competencia string) (DetalheFatura, error) {
	k, err := s.Obter(ctx, cartaoID)
	if err != nil {
		return DetalheFatura{}, err
	}
	f, err := PeriodoDaFatura(competencia, k.DiaFechamento, k.DiaVencimento)
	if err != nil {
		return DetalheFatura{}, invalido("competência inválida: %q (use AAAA-MM)", competencia)
	}
	d := DetalheFatura{Cartao: k, Fatura: f, Situacao: s.situacao(f), Itens: []ItemFatura{}}
	rows, err := s.DB.QueryContext(ctx, `SELECT c.id, c.data, c.descricao, p.n, c.parcelas, p.valor
		FROM parcela p JOIN compra c ON c.id = p.compra_id
		WHERE c.cartao_id = ? AND p.fatura = ? ORDER BY c.data DESC, c.id DESC`, cartaoID, competencia)
	if err != nil {
		return d, err
	}
	defer rows.Close()
	for rows.Next() {
		var it ItemFatura
		if err := rows.Scan(&it.CompraID, &it.Data, &it.Descricao, &it.N, &it.Parcelas, &it.Valor); err != nil {
			return d, err
		}
		d.Itens = append(d.Itens, it)
		d.Total += it.Valor
	}
	if err := rows.Err(); err != nil {
		return d, err
	}
	d.Comprometido = []Comprometido{}
	for i := 1; i <= 6; i++ {
		c := SomarMeses(competencia, i)
		var t int64
		if err := s.DB.QueryRowContext(ctx, `SELECT COALESCE(SUM(p.valor), 0) FROM parcela p JOIN compra c ON c.id = p.compra_id
			WHERE c.cartao_id = ? AND p.fatura = ?`, cartaoID, c).Scan(&t); err != nil {
			return d, err
		}
		d.Comprometido = append(d.Comprometido, Comprometido{Competencia: c, Total: t})
	}
	return d, nil
}

// Resumo devolve, para cada cartão ativo, o total da fatura da competência.
func (s *Store) Resumo(ctx context.Context, competencia string) ([]ResumoFatura, error) {
	if _, err := time.Parse("2006-01", competencia); err != nil {
		return nil, invalido("competência inválida: %q (use AAAA-MM)", competencia)
	}
	ks, err := s.Listar(ctx, false)
	if err != nil {
		return nil, err
	}
	out := []ResumoFatura{}
	for _, k := range ks {
		f, _ := PeriodoDaFatura(competencia, k.DiaFechamento, k.DiaVencimento)
		r := ResumoFatura{Cartao: k, Fatura: f, Situacao: s.situacao(f)}
		if err := s.DB.QueryRowContext(ctx, `SELECT COALESCE(SUM(p.valor), 0), COUNT(1) FROM parcela p JOIN compra c ON c.id = p.compra_id
			WHERE c.cartao_id = ? AND p.fatura = ?`, k.ID, competencia).Scan(&r.Total, &r.Itens); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}

// LinhaFatura é o total de um cartão numa competência, para o fluxo.
type LinhaFatura struct {
	CartaoID    int64
	Nome        string
	ContaID     *int64
	ContaNome   *string
	Beneficio   bool
	Competencia string
	Vencimento  string
	Total       int64
}

// TotaisNoAno devolve o total de cada cartão em cada competência do ano (só competências com parcelas).
func (s *Store) TotaisNoAno(ctx context.Context, ano int) ([]LinhaFatura, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT k.id, k.nome, k.dia_fechamento, k.dia_vencimento, k.conta_id, ct.nome, COALESCE(ct.tipo = 'beneficio', 0),
		p.fatura, SUM(p.valor)
		FROM parcela p JOIN compra c ON c.id = p.compra_id JOIN cartao k ON k.id = c.cartao_id LEFT JOIN conta ct ON ct.id = k.conta_id
		WHERE p.fatura BETWEEN ? AND ?
		GROUP BY k.id, p.fatura ORDER BY p.fatura, k.nome`, fmt.Sprintf("%04d-01", ano), fmt.Sprintf("%04d-12", ano))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LinhaFatura
	for rows.Next() {
		var l LinhaFatura
		var fech, venc, ben int
		if err := rows.Scan(&l.CartaoID, &l.Nome, &fech, &venc, &l.ContaID, &l.ContaNome, &ben, &l.Competencia, &l.Total); err != nil {
			return nil, err
		}
		l.Beneficio = ben == 1
		f, _ := PeriodoDaFatura(l.Competencia, fech, venc)
		l.Vencimento = f.Vencimento.Format(time.DateOnly)
		out = append(out, l)
	}
	return out, rows.Err()
}
