package contas

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// Registro é um saldo registrado, com a variação para o registro anterior.
type Registro struct {
	ID       int64  `json:"id"`
	ContaID  int64  `json:"conta_id"`
	Data     string `json:"data"`
	Valor    int64  `json:"valor"`
	Variacao *int64 `json:"variacao"`
	Origem   string `json:"origem"`
}

// Saldos lista os registros da conta do mais recente para o mais antigo.
func (s *Store) Saldos(ctx context.Context, contaID int64, limit, offset int) ([]Registro, int, error) {
	if _, err := s.Obter(ctx, contaID); err != nil {
		return nil, 0, err
	}
	var total int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(1) FROM saldo WHERE conta_id = ?`, contaID).Scan(&total); err != nil {
		return nil, 0, err
	}
	if limit <= 0 || limit > 1000 {
		limit = 1000
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id, conta_id, data, valor, origem,
		valor - LAG(valor) OVER (ORDER BY data) AS variacao
		FROM saldo WHERE conta_id = ? ORDER BY data DESC LIMIT ? OFFSET ?`, contaID, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []Registro{}
	for rows.Next() {
		var r Registro
		if err := rows.Scan(&r.ID, &r.ContaID, &r.Data, &r.Valor, &r.Origem, &r.Variacao); err != nil {
			return nil, 0, err
		}
		out = append(out, r)
	}
	return out, total, rows.Err()
}

// ItemLote é o novo saldo de uma conta.
type ItemLote struct {
	ContaID int64 `json:"conta_id"`
	Valor   int64 `json:"valor"`
}

// RegistrarLote grava, numa transação, os saldos de várias contas na mesma data.
// Um registro já existente na data é substituído.
func (s *Store) RegistrarLote(ctx context.Context, data, origem string, itens []ItemLote) (int, error) {
	if err := ValidarData(data); err != nil {
		return 0, err
	}
	if origem == "" {
		origem = "manual"
	}
	if len(itens) == 0 {
		return 0, invalido("nenhum saldo informado")
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	for _, it := range itens {
		var arquivada sql.NullString
		err := tx.QueryRowContext(ctx, `SELECT arquivada_em FROM conta WHERE id = ?`, it.ContaID).Scan(&arquivada)
		if errors.Is(err, sql.ErrNoRows) {
			return 0, invalido("conta %d não existe", it.ContaID)
		} else if err != nil {
			return 0, err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO saldo(conta_id, data, valor, origem) VALUES (?, ?, ?, ?)
			ON CONFLICT(conta_id, data) DO UPDATE SET valor = excluded.valor, origem = excluded.origem`,
			it.ContaID, data, it.Valor, origem); err != nil {
			return 0, err
		}
	}
	return len(itens), tx.Commit()
}

// AlterarSaldo muda a data e/ou o valor de um registro.
func (s *Store) AlterarSaldo(ctx context.Context, id int64, data string, valor int64) (Registro, error) {
	if err := ValidarData(data); err != nil {
		return Registro{}, err
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE saldo SET data = ?, valor = ? WHERE id = ?`, data, valor, id)
	if err != nil {
		if isUnique(err) {
			return Registro{}, invalido("já existe um saldo dessa conta em %s", data)
		}
		return Registro{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Registro{}, ErrNaoEncontrada
	}
	var r Registro
	err = s.DB.QueryRowContext(ctx, `SELECT id, conta_id, data, valor, origem FROM saldo WHERE id = ?`, id).
		Scan(&r.ID, &r.ContaID, &r.Data, &r.Valor, &r.Origem)
	return r, err
}

// ExcluirSaldo remove um registro.
func (s *Store) ExcluirSaldo(ctx context.Context, id int64) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM saldo WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNaoEncontrada
	}
	return nil
}

// SaldoEm é o saldo de cada conta numa data: o último registro com data <= data.
type SaldoEm struct {
	ContaID   int64
	Tipo      string
	Moeda     string
	SomaTotal bool
	Valor     int64
	Data      string
}

// SaldosEm devolve o saldo de cada conta ativa na data (contas arquivadas depois dela contam).
func (s *Store) SaldosEm(ctx context.Context, data string) ([]SaldoEm, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT c.id, c.tipo, c.moeda, c.soma_total, s.valor, s.data
		FROM conta c JOIN saldo s ON s.conta_id = c.id
		WHERE (c.arquivada_em IS NULL OR c.arquivada_em > ?)
		  AND s.data = (SELECT MAX(data) FROM saldo WHERE conta_id = c.id AND data <= ?)`, data, data)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SaldoEm
	for rows.Next() {
		var x SaldoEm
		var soma int
		if err := rows.Scan(&x.ContaID, &x.Tipo, &x.Moeda, &soma, &x.Valor, &x.Data); err != nil {
			return nil, err
		}
		x.SomaTotal = soma == 1
		out = append(out, x)
	}
	return out, rows.Err()
}

// Totais agrupa os saldos como na planilha: líquido (corrente + investimento em BRL),
// não-líquido, dólar (em centavos de USD) e benefício. Contas com soma_total=false ficam de fora.
type Totais struct {
	Data           string `json:"data"`
	Liquido        int64  `json:"liquido"`
	NaoLiquido     int64  `json:"nao_liquido"`
	USD            int64  `json:"usd"`
	Beneficio      int64  `json:"beneficio"`
	ContasLiquido  int    `json:"contas_liquido"`
	UltimoRegistro string `json:"ultimo_registro,omitempty"`
}

// TotaisEm calcula os totais numa data.
func (s *Store) TotaisEm(ctx context.Context, data string) (Totais, error) {
	saldos, err := s.SaldosEm(ctx, data)
	if err != nil {
		return Totais{}, err
	}
	t := Totais{Data: data}
	for _, x := range saldos {
		if x.Data > t.UltimoRegistro {
			t.UltimoRegistro = x.Data
		}
		if !x.SomaTotal {
			continue
		}
		switch {
		case x.Moeda == "USD":
			t.USD += x.Valor
		case x.Tipo == Corrente || x.Tipo == Investimento:
			t.Liquido += x.Valor
			t.ContasLiquido++
		case x.Tipo == NaoLiquido:
			t.NaoLiquido += x.Valor
		case x.Tipo == Beneficio:
			t.Beneficio += x.Valor
		}
	}
	return t, nil
}

// FimDoMes devolve o último dia do mês de d (AAAA-MM-DD).
func FimDoMes(d time.Time) time.Time {
	return time.Date(d.Year(), d.Month()+1, 0, 0, 0, 0, 0, time.UTC)
}

func isUnique(err error) bool {
	return err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed")
}

// PontoSerie é o valor no fim de um mês (AAAA-MM).
type PontoSerie struct {
	Mes   string `json:"mes"`
	Valor *int64 `json:"valor"`
}

// meses devolve os fins de mês do intervalo, do mais antigo ao atual.
// n <= 0 começa no mês do primeiro registro (de qualquer conta se contaID == 0).
func (s *Store) meses(ctx context.Context, n int, contaID int64) ([]time.Time, error) {
	hoje, _ := time.Parse(time.DateOnly, s.Hoje())
	inicio := time.Date(hoje.Year(), hoje.Month()-time.Month(n-1), 1, 0, 0, 0, 0, time.UTC)
	if n <= 0 {
		var primeiro sql.NullString
		q, args := `SELECT MIN(data) FROM saldo`, []any{}
		if contaID != 0 {
			q, args = q+` WHERE conta_id = ?`, []any{contaID}
		}
		if err := s.DB.QueryRowContext(ctx, q, args...).Scan(&primeiro); err != nil {
			return nil, err
		}
		if !primeiro.Valid {
			return nil, nil
		}
		p, _ := time.Parse(time.DateOnly, primeiro.String)
		inicio = time.Date(p.Year(), p.Month(), 1, 0, 0, 0, 0, time.UTC)
	}
	var out []time.Time
	for m := inicio; !m.After(hoje); m = m.AddDate(0, 1, 0) {
		fim := FimDoMes(m)
		if fim.After(hoje) {
			fim = hoje
		}
		out = append(out, fim)
	}
	return out, nil
}

// SerieConta devolve o saldo da conta no fim de cada mês.
func (s *Store) SerieConta(ctx context.Context, contaID int64, n int) ([]PontoSerie, error) {
	if _, err := s.Obter(ctx, contaID); err != nil {
		return nil, err
	}
	ms, err := s.meses(ctx, n, contaID)
	if err != nil {
		return nil, err
	}
	out := []PontoSerie{}
	for _, m := range ms {
		p := PontoSerie{Mes: m.Format("2006-01")}
		var v sql.NullInt64
		err := s.DB.QueryRowContext(ctx, `SELECT valor FROM saldo WHERE conta_id = ? AND data <= ? ORDER BY data DESC LIMIT 1`,
			contaID, m.Format(time.DateOnly)).Scan(&v)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		if v.Valid {
			p.Valor = &v.Int64
		}
		out = append(out, p)
	}
	return out, nil
}

// PontoPatrimonio são os totais no fim de um mês.
type PontoPatrimonio struct {
	Mes        string `json:"mes"`
	Liquido    int64  `json:"liquido"`
	NaoLiquido int64  `json:"nao_liquido"`
}

// SeriePatrimonio devolve líquido e não-líquido no fim de cada mês.
func (s *Store) SeriePatrimonio(ctx context.Context, n int) ([]PontoPatrimonio, error) {
	ms, err := s.meses(ctx, n, 0)
	if err != nil {
		return nil, err
	}
	out := []PontoPatrimonio{}
	for _, m := range ms {
		t, err := s.TotaisEm(ctx, m.Format(time.DateOnly))
		if err != nil {
			return nil, err
		}
		out = append(out, PontoPatrimonio{Mes: m.Format("2006-01"), Liquido: t.Liquido, NaoLiquido: t.NaoLiquido})
	}
	return out, nil
}
