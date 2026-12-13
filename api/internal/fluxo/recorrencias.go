package fluxo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

var ErrRecorrenciaNaoEncontrada = errors.New("recorrência não encontrada")

// Recorrencia é um lançamento fixo gerado todo mês. Os campos de valor vêm da
// versão vigente no mês atual (ou da primeira, se ainda não começou).
type Recorrencia struct {
	ID        int64   `json:"id"`
	Descricao string  `json:"descricao"`
	Valor     int64   `json:"valor"`
	ContaID   *int64  `json:"conta_id"`
	ContaNome *string `json:"conta_nome"`
	Beneficio bool    `json:"beneficio"`
	Dia       int     `json:"dia"`
	Variavel  bool    `json:"variavel"`
	Inicio    string  `json:"inicio"`
	Fim       *string `json:"fim"`
	PausadaEm *string `json:"pausada_em"`
	Situacao  string  `json:"situacao"` // ativa, pausada, encerrada
	// ProximaMudanca: vigência futura já agendada, se houver.
	ProximaMudanca *Versao `json:"proxima_mudanca"`
}

// Versao são os valores de uma recorrência a partir de uma competência.
type Versao struct {
	APartirDe string `json:"a_partir_de"`
	Descricao string `json:"descricao"`
	Valor     int64  `json:"valor"`
	ContaID   *int64 `json:"conta_id"`
	Dia       int    `json:"dia"`
	Variavel  bool   `json:"variavel"`
}

// DadosRecorrencia são os campos de criação e edição.
type DadosRecorrencia struct {
	Descricao string  `json:"descricao"`
	Valor     int64   `json:"valor"`
	ContaID   *int64  `json:"conta_id"`
	Dia       int     `json:"dia"`
	Variavel  bool    `json:"variavel"`
	Inicio    string  `json:"inicio"` // só na criação
	Fim       *string `json:"fim"`
	// APartirDe (edição): competência desde a qual a mudança vale. Padrão: mês atual.
	APartirDe string `json:"a_partir_de"`
}

// horizonte é a última competência gerada: dezembro do ano seguinte.
func (s *Store) horizonte() string { return fmt.Sprintf("%04d-12", s.hoje().Year()+1) }

func proxMes(c string) string {
	t, _ := time.Parse("2006-01", c)
	return t.AddDate(0, 1, 0).Format("2006-01")
}

// dataNoMes monta AAAA-MM-DD limitando o dia ao fim do mês.
func dataNoMes(comp string, dia int) string {
	t, _ := time.Parse("2006-01", comp)
	ultimo := t.AddDate(0, 1, -1).Day()
	if dia > ultimo {
		dia = ultimo
	}
	return fmt.Sprintf("%s-%02d", comp, dia)
}

func (s *Store) validarRecorrencia(ctx context.Context, d *DadosRecorrencia, criando bool) error {
	l := Dados{Descricao: d.Descricao, Valor: d.Valor, Data: "2000-01-01", Competencia: "2000-01", ContaID: d.ContaID}
	if err := s.validar(ctx, &l); err != nil {
		return err
	}
	d.Descricao = l.Descricao
	if d.Dia < 1 || d.Dia > 31 {
		return invalido("dia do mês deve estar entre 1 e 31")
	}
	if criando {
		if err := ValidarCompetencia(d.Inicio); err != nil {
			return err
		}
	}
	if d.Fim != nil {
		if *d.Fim == "" {
			d.Fim = nil
		} else if err := ValidarCompetencia(*d.Fim); err != nil {
			return err
		}
	}
	return nil
}

// CriarRecorrencia grava a recorrência e gera os meses até o horizonte.
func (s *Store) CriarRecorrencia(ctx context.Context, d DadosRecorrencia) (Recorrencia, error) {
	if err := s.validarRecorrencia(ctx, &d, true); err != nil {
		return Recorrencia{}, err
	}
	if d.Fim != nil && *d.Fim < d.Inicio {
		return Recorrencia{}, invalido("fim antes do início")
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Recorrencia{}, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `INSERT INTO recorrencia(inicio, fim, gerar_desde) VALUES (?, ?, ?)`, d.Inicio, d.Fim, d.Inicio)
	if err != nil {
		return Recorrencia{}, err
	}
	id, _ := res.LastInsertId()
	if _, err := tx.ExecContext(ctx, `INSERT INTO recorrencia_versao(recorrencia_id, a_partir_de, descricao, valor, conta_id, dia, variavel)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, id, d.Inicio, d.Descricao, d.Valor, d.ContaID, d.Dia, d.Variavel); err != nil {
		return Recorrencia{}, err
	}
	if err := tx.Commit(); err != nil {
		return Recorrencia{}, err
	}
	if err := s.Sincronizar(ctx); err != nil {
		return Recorrencia{}, err
	}
	return s.ObterRecorrencia(ctx, id)
}

// AlterarRecorrencia grava uma nova vigência a partir de APartirDe (não antes do
// mês atual) e atualiza os meses gerados desde então que não foram ajustados à mão.
func (s *Store) AlterarRecorrencia(ctx context.Context, id int64, d DadosRecorrencia) (Recorrencia, error) {
	if err := s.validarRecorrencia(ctx, &d, false); err != nil {
		return Recorrencia{}, err
	}
	atual, err := s.ObterRecorrencia(ctx, id)
	if err != nil {
		return Recorrencia{}, err
	}
	if d.APartirDe == "" {
		d.APartirDe = s.mesAtual()
	}
	if err := ValidarCompetencia(d.APartirDe); err != nil {
		return Recorrencia{}, err
	}
	if d.APartirDe < s.mesAtual() {
		return Recorrencia{}, invalido("meses passados não mudam: escolha %s ou depois", s.mesAtual())
	}
	if d.APartirDe < atual.Inicio {
		d.APartirDe = atual.Inicio
	}
	if d.Fim != nil && *d.Fim < atual.Inicio {
		return Recorrencia{}, invalido("fim antes do início")
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Recorrencia{}, err
	}
	defer tx.Rollback()
	// A mudança nova substitui vigências agendadas depois dela.
	if _, err := tx.ExecContext(ctx, `DELETE FROM recorrencia_versao WHERE recorrencia_id = ? AND a_partir_de >= ?`, id, d.APartirDe); err != nil {
		return Recorrencia{}, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO recorrencia_versao(recorrencia_id, a_partir_de, descricao, valor, conta_id, dia, variavel)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, id, d.APartirDe, d.Descricao, d.Valor, d.ContaID, d.Dia, d.Variavel); err != nil {
		return Recorrencia{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE recorrencia SET fim = ? WHERE id = ?`, d.Fim, id); err != nil {
		return Recorrencia{}, err
	}
	// Meses já gerados a partir da mudança: reescreve os não ajustados.
	rows, err := tx.QueryContext(ctx, `SELECT id, recorrencia_mes FROM lancamento
		WHERE recorrencia_id = ? AND recorrencia_mes >= ? AND ajustado = 0`, id, d.APartirDe)
	if err != nil {
		return Recorrencia{}, err
	}
	type alvo struct {
		id  int64
		mes string
	}
	var alvos []alvo
	for rows.Next() {
		var a alvo
		if err := rows.Scan(&a.id, &a.mes); err != nil {
			rows.Close()
			return Recorrencia{}, err
		}
		alvos = append(alvos, a)
	}
	rows.Close()
	for _, a := range alvos {
		if _, err := tx.ExecContext(ctx, `UPDATE lancamento SET descricao = ?, valor = ?, conta_id = ?, data = ?,
			alterado_em = strftime('%Y-%m-%dT%H:%M:%SZ','now') WHERE id = ?`,
			d.Descricao, d.Valor, d.ContaID, dataNoMes(a.mes, d.Dia), a.id); err != nil {
			return Recorrencia{}, err
		}
	}
	if err := removerDepoisDoFim(ctx, tx, id, d.Fim); err != nil {
		return Recorrencia{}, err
	}
	if err := tx.Commit(); err != nil {
		return Recorrencia{}, err
	}
	if err := s.Sincronizar(ctx); err != nil {
		return Recorrencia{}, err
	}
	return s.ObterRecorrencia(ctx, id)
}

// removerDepoisDoFim apaga os meses gerados (não ajustados) depois do fim.
func removerDepoisDoFim(ctx context.Context, tx *sql.Tx, id int64, fim *string) error {
	if fim == nil {
		return nil
	}
	_, err := tx.ExecContext(ctx, `DELETE FROM lancamento WHERE recorrencia_id = ? AND recorrencia_mes > ? AND ajustado = 0`, id, *fim)
	return err
}

// PausarRecorrencia para de gerar meses e remove os previstos (data futura, não ajustados).
func (s *Store) PausarRecorrencia(ctx context.Context, id int64) (Recorrencia, error) {
	if _, err := s.ObterRecorrencia(ctx, id); err != nil {
		return Recorrencia{}, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Recorrencia{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE recorrencia SET pausada_em = strftime('%Y-%m-%dT%H:%M:%SZ','now') WHERE id = ? AND pausada_em IS NULL`, id); err != nil {
		return Recorrencia{}, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM lancamento WHERE recorrencia_id = ? AND ajustado = 0 AND data > ?`, id, s.hojeISO()); err != nil {
		return Recorrencia{}, err
	}
	if err := tx.Commit(); err != nil {
		return Recorrencia{}, err
	}
	return s.ObterRecorrencia(ctx, id)
}

// ReativarRecorrencia volta a gerar a partir do mês atual (os meses pausados ficam sem lançamento).
func (s *Store) ReativarRecorrencia(ctx context.Context, id int64) (Recorrencia, error) {
	if _, err := s.ObterRecorrencia(ctx, id); err != nil {
		return Recorrencia{}, err
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE recorrencia SET pausada_em = NULL, gerar_desde = MAX(gerar_desde, ?) WHERE id = ?`, s.mesAtual(), id); err != nil {
		return Recorrencia{}, err
	}
	if err := s.Sincronizar(ctx); err != nil {
		return Recorrencia{}, err
	}
	return s.ObterRecorrencia(ctx, id)
}

// EncerrarRecorrencia define o fim no mês informado (padrão: mês atual).
func (s *Store) EncerrarRecorrencia(ctx context.Context, id int64, fim string) (Recorrencia, error) {
	r, err := s.ObterRecorrencia(ctx, id)
	if err != nil {
		return Recorrencia{}, err
	}
	if fim == "" {
		fim = s.mesAtual()
	}
	if err := ValidarCompetencia(fim); err != nil {
		return Recorrencia{}, err
	}
	if fim < r.Inicio {
		return Recorrencia{}, invalido("fim antes do início")
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Recorrencia{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE recorrencia SET fim = ? WHERE id = ?`, fim, id); err != nil {
		return Recorrencia{}, err
	}
	if err := removerDepoisDoFim(ctx, tx, id, &fim); err != nil {
		return Recorrencia{}, err
	}
	if err := tx.Commit(); err != nil {
		return Recorrencia{}, err
	}
	return s.ObterRecorrencia(ctx, id)
}

// ExcluirRecorrencia remove a recorrência e os meses previstos; os lançamentos
// passados ou ajustados ficam, sem vínculo.
func (s *Store) ExcluirRecorrencia(ctx context.Context, id int64) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM lancamento WHERE recorrencia_id = ? AND ajustado = 0 AND data > ?`, id, s.hojeISO()); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM recorrencia WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrRecorrenciaNaoEncontrada
	}
	return tx.Commit()
}

// versoes carrega as vigências de uma recorrência, em ordem.
func (s *Store) versoes(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, id int64) ([]Versao, error) {
	rows, err := q.QueryContext(ctx, `SELECT a_partir_de, descricao, valor, conta_id, dia, variavel FROM recorrencia_versao
		WHERE recorrencia_id = ? ORDER BY a_partir_de`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Versao
	for rows.Next() {
		var v Versao
		var vr int
		if err := rows.Scan(&v.APartirDe, &v.Descricao, &v.Valor, &v.ContaID, &v.Dia, &vr); err != nil {
			return nil, err
		}
		v.Variavel = vr == 1
		out = append(out, v)
	}
	return out, rows.Err()
}

// vigente devolve a versão que vale na competência (a primeira, se nenhuma começou).
func vigente(vs []Versao, comp string) Versao {
	v := vs[0]
	for _, x := range vs {
		if x.APartirDe <= comp {
			v = x
		}
	}
	return v
}

type linhaRec struct {
	id                 int64
	inicio, gerarDesde string
	fim, pausada       *string
}

func (s *Store) carregarRec(ctx context.Context, where string, args ...any) ([]linhaRec, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, inicio, fim, gerar_desde, pausada_em FROM recorrencia `+where+` ORDER BY id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []linhaRec
	for rows.Next() {
		var r linhaRec
		if err := rows.Scan(&r.id, &r.inicio, &r.fim, &r.gerarDesde, &r.pausada); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) montar(ctx context.Context, r linhaRec) (Recorrencia, error) {
	vs, err := s.versoes(ctx, s.DB, r.id)
	if err != nil {
		return Recorrencia{}, err
	}
	if len(vs) == 0 {
		return Recorrencia{}, fmt.Errorf("recorrência %d sem versão", r.id)
	}
	mes := s.mesAtual()
	v := vigente(vs, mes)
	out := Recorrencia{ID: r.id, Descricao: v.Descricao, Valor: v.Valor, ContaID: v.ContaID, Dia: v.Dia, Variavel: v.Variavel,
		Inicio: r.inicio, Fim: r.fim, PausadaEm: r.pausada, Situacao: "ativa"}
	for i := range vs {
		if vs[i].APartirDe > mes && vs[i].APartirDe > v.APartirDe {
			out.ProximaMudanca = &vs[i]
			break
		}
	}
	switch {
	case r.fim != nil && *r.fim < mes:
		out.Situacao = "encerrada"
	case r.pausada != nil:
		out.Situacao = "pausada"
	}
	if v.ContaID != nil {
		var nome string
		var ben int
		if err := s.DB.QueryRowContext(ctx, `SELECT nome, tipo = 'beneficio' FROM conta WHERE id = ?`, *v.ContaID).Scan(&nome, &ben); err == nil {
			out.ContaNome = &nome
			out.Beneficio = ben == 1
		}
	}
	return out, nil
}

// ObterRecorrencia devolve uma recorrência.
func (s *Store) ObterRecorrencia(ctx context.Context, id int64) (Recorrencia, error) {
	rs, err := s.carregarRec(ctx, `WHERE id = ?`, id)
	if err != nil {
		return Recorrencia{}, err
	}
	if len(rs) == 0 {
		return Recorrencia{}, ErrRecorrenciaNaoEncontrada
	}
	return s.montar(ctx, rs[0])
}

// ListarRecorrencias devolve todas: ativas, pausadas e depois encerradas, por dia.
func (s *Store) ListarRecorrencias(ctx context.Context) ([]Recorrencia, error) {
	rs, err := s.carregarRec(ctx, "")
	if err != nil {
		return nil, err
	}
	out := []Recorrencia{}
	for _, r := range rs {
		x, err := s.montar(ctx, r)
		if err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	peso := map[string]int{"ativa": 0, "pausada": 1, "encerrada": 2}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if peso[a.Situacao] != peso[b.Situacao] {
			return peso[a.Situacao] < peso[b.Situacao]
		}
		if a.Dia != b.Dia {
			return a.Dia < b.Dia
		}
		return strings.ToLower(a.Descricao) < strings.ToLower(b.Descricao)
	})
	return out, nil
}

// Sincronizar gera os meses que faltam de cada recorrência ativa, até o horizonte.
// Meses excluídos à mão (pulos) e meses já gerados não são tocados.
func (s *Store) Sincronizar(ctx context.Context) error {
	rs, err := s.carregarRec(ctx, `WHERE pausada_em IS NULL`)
	if err != nil {
		return err
	}
	hor := s.horizonte()
	for _, r := range rs {
		ate := hor
		if r.fim != nil && *r.fim < ate {
			ate = *r.fim
		}
		de := r.inicio
		if r.gerarDesde > de {
			de = r.gerarDesde
		}
		if de > ate {
			continue
		}
		if err := s.gerar(ctx, r.id, de, ate); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) gerar(ctx context.Context, id int64, de, ate string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	existe := map[string]bool{}
	rows, err := tx.QueryContext(ctx, `SELECT recorrencia_mes FROM lancamento WHERE recorrencia_id = ?
		UNION SELECT competencia FROM recorrencia_pulo WHERE recorrencia_id = ?`, id, id)
	if err != nil {
		return err
	}
	for rows.Next() {
		var m string
		if err := rows.Scan(&m); err != nil {
			rows.Close()
			return err
		}
		existe[m] = true
	}
	rows.Close()
	vs, err := s.versoes(ctx, tx, id)
	if err != nil {
		return err
	}
	if len(vs) == 0 {
		return nil
	}
	novos := 0
	for m := de; m <= ate; m = proxMes(m) {
		if existe[m] {
			continue
		}
		v := vigente(vs, m)
		if _, err := tx.ExecContext(ctx, `INSERT INTO lancamento(descricao, valor, data, competencia, conta_id, origem, recorrencia_id, recorrencia_mes)
			VALUES (?, ?, ?, ?, ?, 'recorrencia', ?, ?)`, v.Descricao, v.Valor, dataNoMes(m, v.Dia), m, v.ContaID, id, m); err != nil {
			return err
		}
		novos++
	}
	if novos == 0 {
		return nil
	}
	return tx.Commit()
}

// Proximas lista os próximos lançamentos de recorrência a partir de hoje.
func (s *Store) Proximas(ctx context.Context, limite int) ([]Lancamento, error) {
	if err := s.Sincronizar(ctx); err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, selectLanc+` WHERE l.recorrencia_id IS NOT NULL AND l.data >= ? ORDER BY l.data, l.id LIMIT ?`, s.hojeISO(), limite)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Lancamento{}
	for rows.Next() {
		l, err := s.scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}
