package importacao

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/ThiagoPffer/piffer-financas/api/internal/cartoes"
)

// DiaRecorrencia é o dia usado nas recorrências e lançamentos importados:
// a planilha não guarda o dia de cada linha.
const DiaRecorrencia = 1

type execQ interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func dataNoMes(comp string, dia int) string {
	t, _ := time.Parse("2006-01", comp)
	if u := t.AddDate(0, 1, -1).Day(); dia > u {
		dia = u
	}
	return fmt.Sprintf("%s-%02d", comp, dia)
}

// Importar relê o arquivo e grava tudo numa transação, conforme as escolhas.
func (s *Store) Importar(ctx context.Context, dados []byte, e Escolhas) (Resultado, error) {
	p, err := Ler(dados)
	if err != nil {
		return Resultado{}, invalido("%s", err.Error())
	}
	if e.DataSaldos == "" {
		e.DataSaldos = s.hoje()
	}
	if _, err := time.Parse(time.DateOnly, e.DataSaldos); err != nil {
		return Resultado{}, invalido("data dos saldos inválida: %q", e.DataSaldos)
	}
	ja, err := s.jaImportado(ctx)
	if err != nil {
		return Resultado{}, err
	}
	if ja && !e.Substituir {
		return Resultado{}, ErrJaImportado
	}

	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Resultado{}, err
	}
	defer tx.Rollback()
	r := Resultado{RecorrenciasCriadas: []RecImportada{}}
	if e.Substituir {
		for _, q := range []string{
			`DELETE FROM lancamento WHERE recorrencia_id IN (SELECT id FROM recorrencia WHERE importada = 1)`,
			`DELETE FROM recorrencia WHERE importada = 1`,
			`DELETE FROM lancamento WHERE origem = 'importado'`,
			`DELETE FROM compra WHERE origem = 'importado'`,
		} {
			if _, err := tx.ExecContext(ctx, q); err != nil {
				return Resultado{}, err
			}
		}
	}

	if err := s.gravarContas(ctx, tx, p, e, &r); err != nil {
		return Resultado{}, err
	}
	benID, err := s.contaBeneficio(ctx, tx, p, e, &r)
	if err != nil {
		return Resultado{}, err
	}
	if err := resolverContas(ctx, tx, &e); err != nil {
		return Resultado{}, err
	}
	if err := s.gravarLancamentos(ctx, tx, p, e, benID, &r); err != nil {
		return Resultado{}, err
	}
	if err := s.gravarCompras(ctx, tx, p, e, &r); err != nil {
		return Resultado{}, err
	}
	if err := tx.Commit(); err != nil {
		return Resultado{}, err
	}
	if err := s.conferir(ctx, p, &r); err != nil {
		return Resultado{}, err
	}
	r.Avisos = append([]string{}, p.Avisos...)
	if err := s.registrar(ctx, p, e, &r); err != nil {
		return Resultado{}, err
	}
	return r, nil
}

func (s *Store) gravarContas(ctx context.Context, tx *sql.Tx, p *Planilha, e Escolhas, r *Resultado) error {
	esc := map[string]EscConta{}
	for _, c := range e.Contas {
		esc[chave(c.Nome)] = c
	}
	var ordem int
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(ordem), 0) FROM conta`).Scan(&ordem); err != nil {
		return err
	}
	for _, c := range p.Contas {
		tipo, moeda := grupoTipo(c)
		if x, ok := esc[chave(c.Nome)]; ok {
			if !x.Importar {
				continue
			}
			if x.Tipo != "" {
				tipo = x.Tipo
			}
			if x.Moeda != "" {
				moeda = x.Moeda
			}
		}
		switch tipo {
		case "corrente", "investimento", "nao_liquido", "beneficio":
		default:
			return invalido("tipo de conta inválido para %s: %q", c.Nome, tipo)
		}
		if moeda != "BRL" && moeda != "USD" {
			return invalido("moeda inválida para %s: %q", c.Nome, moeda)
		}
		id, err := s.idPorNome(ctx, tx, "conta", c.Nome)
		if err != nil {
			return err
		}
		if id == nil {
			ordem++
			res, err := tx.ExecContext(ctx, `INSERT INTO conta(nome, tipo, moeda, ordem) VALUES (?, ?, ?, ?)`, strings.TrimSpace(c.Nome), tipo, moeda, ordem)
			if err != nil {
				return err
			}
			n, _ := res.LastInsertId()
			id = &n
			r.ContasCriadas++
		}
		r.Contas++
		if _, err := tx.ExecContext(ctx, `INSERT INTO saldo(conta_id, data, valor, origem) VALUES (?, ?, ?, 'importado')
			ON CONFLICT(conta_id, data) DO UPDATE SET valor = excluded.valor, origem = 'importado'`, *id, e.DataSaldos, c.Saldo); err != nil {
			return err
		}
		r.Saldos++
		// Histórico da aba Saldos ("dd/mm/aaaa: R$ x"); a data dos saldos atuais prevalece.
		for _, h := range c.Historico {
			if h.Data == e.DataSaldos {
				continue
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO saldo(conta_id, data, valor, origem) VALUES (?, ?, ?, 'importado')
				ON CONFLICT(conta_id, data) DO UPDATE SET valor = excluded.valor, origem = 'importado'`, *id, h.Data, h.Valor); err != nil {
				return err
			}
			r.Saldos++
		}
	}
	return nil
}

func (s *Store) contaBeneficio(ctx context.Context, tx *sql.Tx, p *Planilha, e Escolhas, r *Resultado) (*int64, error) {
	usado := false
	for _, m := range p.Meses {
		if len(m.Beneficio) > 0 {
			usado = true
			break
		}
	}
	if !usado {
		return nil, nil
	}
	if e.Beneficio.ContaID != nil {
		var tipo string
		if err := tx.QueryRowContext(ctx, `SELECT tipo FROM conta WHERE id = ?`, *e.Beneficio.ContaID).Scan(&tipo); err != nil {
			return nil, invalido("conta de benefício %d não existe", *e.Beneficio.ContaID)
		}
		if tipo != "beneficio" {
			return nil, invalido("a conta escolhida para VA/VR não é do tipo benefício")
		}
		return e.Beneficio.ContaID, nil
	}
	nome := strings.TrimSpace(e.Beneficio.Nome)
	if nome == "" {
		nome = "VA/VR"
	}
	id, err := s.idPorNome(ctx, tx, "conta", nome)
	if err != nil || id != nil {
		return id, err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO conta(nome, tipo, moeda, ordem) VALUES (?, 'beneficio', 'BRL', (SELECT COALESCE(MAX(ordem), 0) + 1 FROM conta))`, nome)
	if err != nil {
		return nil, err
	}
	n, _ := res.LastInsertId()
	r.ContasCriadas++
	return &n, nil
}

// resolverContas troca conta_nome (conta criada nesta importação) pelo id.
func resolverContas(ctx context.Context, tx *sql.Tx, e *Escolhas) error {
	busca := func(nome string) (*int64, error) {
		var id int64
		err := tx.QueryRowContext(ctx, `SELECT id FROM conta WHERE nome = ? COLLATE NOCASE AND arquivada_em IS NULL`, strings.TrimSpace(nome)).Scan(&id)
		if err == sql.ErrNoRows {
			return nil, invalido("conta %q não encontrada: marque-a para importar ou escolha outra", nome)
		}
		return &id, err
	}
	var err error
	for i := range e.Cartoes {
		if c := &e.Cartoes[i]; c.ContaID == nil && c.ContaNome != "" && !c.Ignorar {
			if c.ContaID, err = busca(c.ContaNome); err != nil {
				return err
			}
		}
	}
	for i := range e.Descricoes {
		if d := &e.Descricoes[i]; d.ContaID == nil && d.ContaNome != "" && d.Tipo != "ignorar" {
			if d.ContaID, err = busca(d.ContaNome); err != nil {
				return err
			}
		}
	}
	return nil
}

func ignorados(e Escolhas) map[string]bool {
	m := map[string]bool{}
	for _, c := range e.Cartoes {
		if c.Ignorar {
			m[chave(c.Nome)] = true
		}
	}
	return m
}

func (s *Store) gravarLancamentos(ctx context.Context, tx *sql.Tx, p *Planilha, e Escolhas, benID *int64, r *Resultado) error {
	esc := map[string]EscDescricao{}
	for _, d := range e.Descricoes {
		esc[d.Chave] = d
	}
	ultimo := p.ultimoMes()
	descs := p.descricoes()
	ign := ignorados(e)
	// Recorrências escolhidas (ou sugeridas, se a descrição não veio nas escolhas).
	type rec struct {
		id    int64
		meses map[string]bool
		valor int64
		dia   int
	}
	recs := map[string]*rec{}
	contaDe := func(d *descricao) *int64 {
		if d == nil {
			return nil
		}
		if d.bloco == BlocoBeneficio {
			return benID
		}
		if x, ok := esc[d.chave]; ok {
			return x.ContaID
		}
		return nil
	}
	for _, d := range descs {
		tipo := "avulso"
		if d.sugerida(ultimo) {
			tipo = "recorrencia"
		}
		if x, ok := esc[d.chave]; ok && x.Tipo != "" {
			tipo = x.Tipo
		}
		if tipo != "avulso" && tipo != "recorrencia" && tipo != "ignorar" {
			return invalido("tipo inválido para %s: %q", d.texto, tipo)
		}
		if tipo != "recorrencia" {
			continue
		}
		inicio := d.sequencia[0]
		fimSeq := d.sequencia[len(d.sequencia)-1]
		var fim any
		if fimSeq != ultimo {
			fim = fimSeq
		}
		valor := d.valores[fimSeq]
		dia := DiaRecorrencia
		if dp := d.diaPlanilha(); dp > 0 {
			dia = dp
		}
		if x, ok := esc[d.chave]; ok && x.Dia != 0 {
			if x.Dia < 1 || x.Dia > 31 {
				return invalido("dia inválido para %s: %d (use 1 a 31)", d.texto, x.Dia)
			}
			dia = x.Dia
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO recorrencia(inicio, fim, gerar_desde, importada) VALUES (?, ?, ?, 1)`, inicio, fim, inicio)
		if err != nil {
			return err
		}
		id, _ := res.LastInsertId()
		if _, err := tx.ExecContext(ctx, `INSERT INTO recorrencia_versao(recorrencia_id, a_partir_de, descricao, valor, conta_id, dia, variavel)
			VALUES (?, ?, ?, ?, ?, ?, ?)`, id, inicio, d.texto, valor, contaDe(d), dia, d.variavel()); err != nil {
			return err
		}
		x := &rec{id: id, meses: map[string]bool{}, valor: valor, dia: dia}
		for _, m := range d.sequencia {
			x.meses[m] = true
		}
		recs[d.chave] = x
		r.Recorrencias++
		r.RecorrenciasCriadas = append(r.RecorrenciasCriadas, RecImportada{ID: id, Chave: d.chave, Descricao: d.texto, Valor: valor,
			Dia: dia, Inicio: inicio, Meses: len(d.sequencia), Variavel: d.variavel()})
	}
	idx := map[string]*descricao{}
	for _, d := range descs {
		idx[d.chave] = d
	}
	inserir := func(bloco, comp string, it Item) error {
		d := idx[chaveDesc(bloco, it.Descricao)]
		if d != nil {
			if x, ok := esc[d.chave]; ok && x.Tipo == "ignorar" {
				return nil
			}
		}
		data := it.Data
		if data == "" {
			dia := DiaRecorrencia
			if d != nil {
				if x, ok := recs[d.chave]; ok {
					dia = x.dia
				}
			}
			data = dataNoMes(comp, dia)
		}
		var recID, recMes any
		ajustado := false
		if d == nil {
			// linha de fatura de cartão desconsiderado
		} else if x, ok := recs[d.chave]; ok && x.meses[comp] {
			recID, recMes = x.id, comp
			ajustado = it.Valor != x.valor
			delete(x.meses, comp) // só a primeira ocorrência do mês fica ligada
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO lancamento(descricao, valor, data, competencia, conta_id, origem, recorrencia_id, recorrencia_mes, ajustado)
			VALUES (?, ?, ?, ?, ?, 'importado', ?, ?, ?)`, it.Descricao, it.Valor, data, comp, contaDe(d), recID, recMes, ajustado)
		if err == nil {
			r.Lancamentos++
		}
		return err
	}
	for _, m := range p.Meses {
		for _, it := range m.Beneficio {
			if err := inserir(BlocoBeneficio, m.Competencia, it); err != nil {
				return err
			}
		}
		for _, it := range m.Movimentacao {
			if err := inserir(BlocoMov, m.Competencia, it); err != nil {
				return err
			}
		}
		for _, fa := range m.Faturas {
			if fa.Linha != "" && fa.LinhaValor != 0 && ign[chave(fa.Cartao)] {
				if err := inserir(BlocoFatura, m.Competencia, Item{Descricao: fa.Linha, Valor: fa.LinhaValor}); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (s *Store) gravarCompras(ctx context.Context, tx *sql.Tx, p *Planilha, e Escolhas, r *Resultado) error {
	cs, nomes := p.compras()
	if len(cs) == 0 {
		return nil
	}
	esc := map[string]EscCartao{}
	for _, c := range e.Cartoes {
		esc[chave(c.Nome)] = c
	}
	type cart struct {
		id         int64
		fech, venc int
	}
	cards := map[string]cart{}
	ign := ignorados(e)
	for _, n := range nomes {
		k := chave(n)
		if ign[k] {
			continue
		}
		var c cart
		err := tx.QueryRowContext(ctx, `SELECT id, dia_fechamento, dia_vencimento FROM cartao WHERE nome = ? COLLATE NOCASE`, n).Scan(&c.id, &c.fech, &c.venc)
		if err == sql.ErrNoRows {
			x, ok := esc[k]
			if !ok {
				x = EscCartao{Nome: n, DiaFechamento: 3, DiaVencimento: 10}
			}
			if x.DiaFechamento < 1 || x.DiaFechamento > 31 || x.DiaVencimento < 1 || x.DiaVencimento > 31 {
				return invalido("dias de fechamento e vencimento do cartão %s devem estar entre 1 e 31", n)
			}
			nome := n
			if nn := strings.TrimSpace(x.NovoNome); nn != "" {
				nome = nn
			}
			res, err := tx.ExecContext(ctx, `INSERT INTO cartao(nome, dia_fechamento, dia_vencimento, conta_id) VALUES (?, ?, ?, ?)`,
				nome, x.DiaFechamento, x.DiaVencimento, x.ContaID)
			if err != nil {
				return err
			}
			c.id, _ = res.LastInsertId()
			c.fech, c.venc = x.DiaFechamento, x.DiaVencimento
			r.CartoesCriados++
		} else if err != nil {
			return err
		}
		cards[k] = c
	}
	de, ate := p.primeiroMes(), p.ultimoMes()
	for _, c := range cs {
		k, ok := cards[c.cartao]
		if !ok {
			continue // cartão desconsiderado
		}
		ps := c.parcelasFinais(de, ate)
		if len(ps) == 0 {
			continue
		}
		var total int64
		for _, x := range ps {
			total += x.Valor
		}
		data := c.data
		if data == "" {
			f, _ := cartoes.PeriodoDaFatura(c.primeira, k.fech, k.venc)
			data = f.Fechamento.Format(time.DateOnly)
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO compra(cartao_id, descricao, data, valor_total, parcelas, primeira_fatura, origem)
			VALUES (?, ?, ?, ?, ?, ?, 'importado')`, k.id, c.descricao, data, total, c.parcelas, c.primeira)
		if err != nil {
			return err
		}
		id, _ := res.LastInsertId()
		for _, x := range ps {
			if _, err := tx.ExecContext(ctx, `INSERT INTO parcela(compra_id, n, valor, fatura) VALUES (?, ?, ?, ?)`, id, x.N, x.Valor, x.Fatura); err != nil {
				return err
			}
		}
		r.Compras++
	}
	return nil
}

// conferir compara o TOTAL de cada mês da planilha com o calculado pelo sistema.
func (s *Store) conferir(ctx context.Context, p *Planilha, r *Resultado) error {
	r.Divergencias = []Divergencia{}
	anos := map[int]bool{}
	for _, m := range p.Meses {
		a, _ := strconv.Atoi(m.Competencia[:4])
		anos[a] = true
	}
	totais := map[string]int64{}
	for a := range anos {
		v, err := s.Fluxo.VisaoAno(ctx, a)
		if err != nil {
			return err
		}
		for i, t := range v.Movimentacao.Totais {
			totais[fmt.Sprintf("%04d-%02d", a, i+1)] = t
		}
	}
	for _, m := range p.Meses {
		if m.Total == nil {
			continue
		}
		r.MesesConferidos++
		esperado := *m.Total - m.ForaDoTotal
		if totais[m.Competencia] != esperado {
			r.Divergencias = append(r.Divergencias, Divergencia{Competencia: m.Competencia, Planilha: esperado, Sistema: totais[m.Competencia]})
		}
	}
	return nil
}
