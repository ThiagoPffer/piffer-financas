// Package importacao lê a planilha de finanças (.xlsx) e grava contas, saldos,
// lançamentos, compras parceladas e recorrências.
package importacao

import (
	"bytes"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/xuri/excelize/v2"
	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

// Planilha é o conteúdo lido do arquivo.
type Planilha struct {
	Abas   []string
	Contas []ContaPlanilha
	Meses  []Mes // em ordem de competência
	Avisos []string
	// Ignoradas são as linhas totalizadoras que não viram lançamento.
	Ignoradas []string
}

// ContaPlanilha vem da aba Saldos.
type ContaPlanilha struct {
	Nome      string
	Grupo     string // liquido, nao_liquido, dolar
	Saldo     int64  // centavos
	Historico []SaldoPlanilha
}

// SaldoPlanilha é um registro "dd/mm/aaaa: R$ x" abaixo do saldo atual.
type SaldoPlanilha struct {
	Data  string // AAAA-MM-DD
	Valor int64
}

// Item é uma linha com descrição e valor.
type Item struct {
	Descricao string
	Valor     int64
	Data      string // AAAA-MM-DD quando a descrição traz "(dd/mm)"; senão vazio
}

// Fatura é um bloco "Fatura X - detalhamento".
type Fatura struct {
	Cartao    string
	Cabecalho string // nome no título do bloco ("Fatura itaú - detalhamento" → "itaú")
	Total     int64
	Itens     []Item
	Linha     string // descrição da linha do fluxo que aponta para o TOTAL do bloco
	// LinhaValor é o valor da linha do fluxo (usado se o cartão for desconsiderado).
	LinhaValor int64
}

// Mes é uma coluna de mês de uma aba "Fluxo AAAA".
type Mes struct {
	Competencia  string
	Beneficio    []Item
	Movimentacao []Item // sem as linhas de fatura
	Faturas      []Fatura
	Total        *int64 // TOTAL da planilha, para conferência
	// ForaDoTotal soma as linhas totalizadoras ignoradas acima do TOTAL (ex.: "Acumulado"
	// do ano anterior em janeiro): a planilha as soma no TOTAL, o sistema não.
	ForaDoTotal int64
}

var (
	reAbaFluxo  = regexp.MustCompile(`^(?i)fluxo\s+(\d{4})$`)
	reDataDesc  = regexp.MustCompile(`^\((\d{1,2})/(\d{1,2})\)\s*(.+)$`)
	reRef       = regexp.MustCompile(`^=?\$?([A-Z]{1,3})\$?(\d+)$`)
	reCelula    = regexp.MustCompile(`\$?[A-Z]{1,3}\$?\d+`)
	reIntervalo = regexp.MustCompile(`\$?([A-Z]{1,3})\$?(\d+)\s*:\s*\$?([A-Z]{1,3})\$?(\d+)`)
	reHist      = regexp.MustCompile(`^(\d{1,2})/(\d{1,2})/(\d{4})\s*:\s*(?:R\$|US\$|\$)?\s*(-?[\d.]*\d(?:,\d+)?)$`)
	meses       = map[string]int{"janeiro": 1, "fevereiro": 2, "marco": 3, "abril": 4, "maio": 5, "junho": 6,
		"julho": 7, "agosto": 8, "setembro": 9, "outubro": 10, "novembro": 11, "dezembro": 12}
)

// chave normaliza texto: minúsculas, sem acentos e espaços repetidos.
func chave(s string) string {
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	r, _, _ := transform.String(t, strings.ToLower(strings.TrimSpace(s)))
	return strings.Join(strings.Fields(r), " ")
}

// centavos converte o valor cru da célula; ok=false se não for número.
func centavos(raw string) (int64, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, false
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return 0, false
	}
	return int64(math.Round(v * 100)), true
}

// Ler abre o .xlsx e interpreta as abas Saldos e "Fluxo AAAA".
func Ler(dados []byte) (*Planilha, error) {
	f, err := excelize.OpenReader(bytes.NewReader(dados))
	if err != nil {
		return nil, fmt.Errorf("arquivo não é uma planilha .xlsx válida")
	}
	defer f.Close()
	p := &Planilha{Abas: f.GetSheetList()}
	for _, aba := range p.Abas {
		if chave(aba) == "saldos" {
			if err := p.lerSaldos(f, aba); err != nil {
				return nil, err
			}
		}
	}
	anos := map[int]string{}
	for _, aba := range p.Abas {
		if m := reAbaFluxo.FindStringSubmatch(strings.TrimSpace(aba)); m != nil {
			ano, _ := strconv.Atoi(m[1])
			anos[ano] = aba
		}
	}
	if len(anos) == 0 {
		return nil, fmt.Errorf("nenhuma aba \"Fluxo AAAA\" encontrada")
	}
	lista := make([]int, 0, len(anos))
	for a := range anos {
		lista = append(lista, a)
	}
	sort.Ints(lista)
	for _, ano := range lista {
		if err := p.lerFluxo(f, anos[ano], ano); err != nil {
			return nil, err
		}
	}
	sort.SliceStable(p.Meses, func(i, j int) bool { return p.Meses[i].Competencia < p.Meses[j].Competencia })
	if len(p.Ignoradas) > 0 {
		p.Avisos = append(p.Avisos, "Linhas totalizadoras ignoradas (o sistema calcula esses valores): "+strings.Join(p.Ignoradas, ", "))
	}
	return p, nil
}

func (p *Planilha) lerSaldos(f *excelize.File, aba string) error {
	rows, err := f.GetRows(aba, excelize.Options{RawCellValue: true})
	if err != nil {
		return err
	}
	// coluna → índice em p.Contas do grupo atual, para ligar o histórico
	atual := map[int]int{}
	for i, row := range rows {
		if len(row) == 0 {
			continue
		}
		for c, txt := range row {
			if j, ok := atual[c]; ok {
				if h, ok := historico(txt); ok {
					p.Contas[j].Historico = append(p.Contas[j].Historico, h)
				}
			}
		}
		a := chave(row[0])
		grupo := ""
		switch {
		case strings.HasPrefix(a, "total liquido"):
			grupo = "liquido"
		case strings.HasPrefix(a, "total nao-liquido"), strings.HasPrefix(a, "total nao liquido"):
			grupo = "nao_liquido"
		case strings.HasPrefix(a, "dolar"):
			grupo = "dolar"
		}
		if grupo == "" {
			continue
		}
		atual = map[int]int{}
		var valores []string
		if i+1 < len(rows) {
			valores = rows[i+1]
		}
		for c := 1; c < len(row); c++ {
			nome := strings.TrimSpace(row[c])
			if nome == "" || totalizador(chave(nome)) {
				continue
			}
			var v int64
			if c < len(valores) {
				v, _ = centavos(valores[c])
			}
			atual[c] = len(p.Contas)
			p.Contas = append(p.Contas, ContaPlanilha{Nome: nome, Grupo: grupo, Saldo: v})
		}
	}
	return nil
}

func cel(rows [][]string, r, c int) string {
	if r < len(rows) && c < len(rows[r]) {
		return strings.TrimSpace(rows[r][c])
	}
	return ""
}

func (p *Planilha) lerFluxo(f *excelize.File, aba string, ano int) error {
	rows, err := f.GetRows(aba, excelize.Options{RawCellValue: true})
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return nil
	}
	largura := 0
	for _, r := range rows {
		if len(r) > largura {
			largura = len(r)
		}
	}
	// O nome do mês marca a coluna das descrições; o valor fica na coluna seguinte.
	// Os anos variam (2 colunas por mês, ou 3 com uma coluna de marcação antes).
	for c := 0; c < largura; c++ {
		mes, ok := meses[chave(cel(rows, 0, c))]
		if !ok {
			continue
		}
		m, err := p.lerMes(f, aba, rows, c, ano, mes)
		if err != nil {
			return err
		}
		p.Meses = append(p.Meses, m)
	}
	return nil
}

// lerMes percorre a coluna de um mês: blocos VA/VR, Movimentações e detalhamentos de fatura.
func (p *Planilha) lerMes(f *excelize.File, aba string, rows [][]string, c, ano, mes int) (Mes, error) {
	m := Mes{Competencia: fmt.Sprintf("%04d-%02d", ano, mes)}
	colValor, _ := excelize.ColumnNumberToName(c + 2)
	const (
		nenhum = iota
		va
		mov
		fat
		posTotal
		ignorado
	)
	// Sem título de bloco (anos antigos), as linhas logo abaixo do mês são movimentações.
	estado := mov
	// Linha (1-based) do TOTAL de cada bloco de fatura → índice em m.Faturas.
	totalFatura := map[int]int{}
	// Linha (1-based) de cada item de detalhamento → índice em m.Faturas (referência errada na planilha).
	itemFatura := map[int]int{}
	type pendente struct {
		item Item
		ref  int // linha referenciada pela fórmula (0 se não for referência simples)
	}
	var movs []pendente
	// Linhas totalizadoras ignoradas no bloco de movimentações (linha 1-based → valor).
	foraTotal := map[int]int64{}
	for r := 1; r < len(rows); r++ {
		rotulo := cel(rows, r, c)
		k := chave(rotulo)
		raw := cel(rows, r, c+1)
		switch {
		case k == "va/vr" || k == "va" || k == "vr" || k == "va / vr":
			estado = va
			continue
		case strings.HasPrefix(k, "movimentac"):
			estado = mov
			continue
		case strings.HasPrefix(k, "plano orcament"):
			estado = ignorado // planejamento, não é lançamento
			continue
		case strings.Contains(k, "detalhamento"):
			estado = fat
			nome := rotulo
			if i := strings.Index(rotulo, " - "); i >= 0 {
				nome = rotulo[:i]
			}
			nome = strings.TrimSpace(nome)
			if strings.HasPrefix(strings.ToLower(nome), "fatura ") {
				nome = strings.TrimSpace(nome[len("fatura "):])
			}
			m.Faturas = append(m.Faturas, Fatura{Cartao: nome, Cabecalho: nome})
			continue
		}
		if k == "" {
			continue
		}
		switch estado {
		case va:
			if k == "gastos" || k == "total" || k == "saldo" {
				continue
			}
			if it, ok := item(rotulo, raw, ano, mes); ok {
				m.Beneficio = append(m.Beneficio, it)
			}
		case mov:
			if k == "total" {
				if v, ok := centavos(raw); ok {
					m.Total = &v
				}
				if fo, err := f.GetCellFormula(aba, fmt.Sprintf("%s%d", colValor, r+1)); err == nil {
					m.ForaDoTotal = somaNoIntervalo(fo, colValor, foraTotal)
				}
				// Depois do TOTAL vêm só totalizadores (acumulado, saldo, diferença...).
				estado = posTotal
				continue
			}
			if totalizador(k) {
				if v, ok := centavos(raw); ok && v != 0 {
					p.ignorar(rotulo)
					foraTotal[r+1] = v
				}
				continue
			}
			it, ok := item(rotulo, raw, ano, mes)
			if !ok {
				continue
			}
			ref := 0
			if fo, err := f.GetCellFormula(aba, fmt.Sprintf("%s%d", colValor, r+1)); err == nil && fo != "" {
				fo = strings.TrimSpace(fo)
				if x := reRef.FindStringSubmatch(fo); x != nil && x[1] == colValor {
					ref, _ = strconv.Atoi(x[2])
				} else if formulaTotalizadora(fo) {
					p.ignorar(rotulo)
					foraTotal[r+1] = it.Valor
					continue
				}
			}
			movs = append(movs, pendente{it, ref})
		case posTotal:
			if strings.HasPrefix(k, "acumulado") {
				continue // totalizador esperado, não precisa de aviso
			}
			if v, ok := centavos(raw); ok && v != 0 {
				p.ignorar(rotulo)
			}
		case fat:
			fa := &m.Faturas[len(m.Faturas)-1]
			if k == "total" {
				fa.Total, _ = centavos(raw)
				totalFatura[r+1] = len(m.Faturas) - 1
				continue
			}
			if it, ok := item(rotulo, raw, ano, mes); ok {
				fa.Itens = append(fa.Itens, it)
			}
			itemFatura[r+1] = len(m.Faturas) - 1
		}
	}
	for _, x := range movs {
		i, ok := totalFatura[x.ref]
		if j, noItem := itemFatura[x.ref]; !ok && noItem && x.ref > 0 {
			i, ok = j, true
			p.Avisos = append(p.Avisos, fmt.Sprintf("%s, %s: a linha aponta para um item do detalhamento, não para o TOTAL; o sistema usa o total da fatura (%s, a planilha usava %s)",
				m.Competencia, x.item.Descricao, fmtCent(m.Faturas[j].Total), fmtCent(x.item.Valor)))
		}
		if ok && x.ref > 0 {
			fa := &m.Faturas[i]
			fa.Linha = x.item.Descricao
			fa.LinhaValor = x.item.Valor
			if n := strings.TrimSpace(strings.TrimPrefix(x.item.Descricao, "Fatura ")); n != "" && n != x.item.Descricao {
				fa.Cartao = n
			}
			continue
		}
		m.Movimentacao = append(m.Movimentacao, x.item)
	}
	vincularFaturasPorNome(&m)
	for _, fa := range m.Faturas {
		var soma int64
		for _, it := range fa.Itens {
			soma += it.Valor
		}
		if soma != fa.Total {
			p.Avisos = append(p.Avisos, fmt.Sprintf("%s, fatura %s: soma dos itens (%s) difere do TOTAL (%s)",
				m.Competencia, fa.Cartao, fmtCent(soma), fmtCent(fa.Total)))
		}
		if fa.Linha == "" && len(fa.Itens) > 0 {
			p.Avisos = append(p.Avisos, fmt.Sprintf("%s, fatura %s: nenhuma linha do fluxo aponta para o TOTAL; o total entra como linha de fatura calculada",
				m.Competencia, fa.Cartao))
		}
	}
	if m.ForaDoTotal != 0 {
		p.Avisos = append(p.Avisos, fmt.Sprintf("%s: o TOTAL da planilha inclui %s de linhas totalizadoras (ex.: Acumulado do ano anterior); a conferência desconta esse valor",
			m.Competencia, fmtCent(m.ForaDoTotal)))
	}
	return m, nil
}

// somaNoIntervalo soma os valores das linhas que a fórmula do TOTAL inclui
// (intervalos SUM(B2:B34) da coluna de valor).
func somaNoIntervalo(fo, col string, linhas map[int]int64) int64 {
	var soma int64
	for l, v := range linhas {
		for _, x := range reIntervalo.FindAllStringSubmatch(strings.ToUpper(fo), -1) {
			a, _ := strconv.Atoi(x[2])
			b, _ := strconv.Atoi(x[4])
			if x[1] == col && x[3] == col && l >= a && l <= b {
				soma += v
				break
			}
		}
	}
	return soma
}

// vincularFaturasPorNome liga ao bloco de detalhamento a linha "Fatura X" digitada à mão
// (sem fórmula apontando para o TOTAL) quando o nome e o valor batem com o bloco.
// Sem isso, o valor entraria duas vezes: como lançamento e como fatura calculada.
func vincularFaturasPorNome(m *Mes) {
	for i := range m.Faturas {
		fa := &m.Faturas[i]
		if fa.Linha != "" || len(fa.Itens) == 0 {
			continue
		}
		alvo := chave("fatura " + fa.Cabecalho)
		for j, it := range m.Movimentacao {
			if chave(it.Descricao) != alvo || it.Valor != fa.Total {
				continue
			}
			fa.Linha, fa.LinhaValor = it.Descricao, it.Valor
			m.Movimentacao = append(m.Movimentacao[:j], m.Movimentacao[j+1:]...)
			break
		}
	}
}

// item monta a linha; ignora valor vazio, não numérico ou zero.
func item(rotulo, raw string, ano, mes int) (Item, bool) {
	v, ok := centavos(raw)
	if !ok || v == 0 {
		return Item{}, false
	}
	it := Item{Descricao: strings.Join(strings.Fields(rotulo), " "), Valor: v}
	if x := reDataDesc.FindStringSubmatch(it.Descricao); x != nil {
		d, _ := strconv.Atoi(x[1])
		mm, _ := strconv.Atoi(x[2])
		a := ano
		if mm-mes > 6 {
			a--
		} else if mes-mm > 6 {
			a++
		}
		data := fmt.Sprintf("%04d-%02d-%02d", a, mm, d)
		if _, err := time.Parse(time.DateOnly, data); err == nil {
			it.Descricao = x[3]
			it.Data = data
		}
	}
	return it, true
}

func fmtCent(v int64) string {
	s := ""
	if v < 0 {
		s, v = "-", -v
	}
	return fmt.Sprintf("%s%d,%02d", s, v/100, v%100)
}

// totalizador diz se o rótulo é de uma linha calculada da planilha (não um lançamento).
func totalizador(k string) bool {
	switch k {
	case "total", "saldo", "gastos", "acumulado", "acumulado no ano", "resultado", "subtotal":
		return true
	}
	for _, p := range []string{"total ", "acumulado ", "diferenca", "saldo final", "saldo do mes", "saldo real"} {
		if strings.HasPrefix(k, p) {
			return true
		}
	}
	return false
}

// formulaTotalizadora: fórmula que soma ou combina outras células (SOMA, B10-B12...).
// Fórmula só com números (=100+50) ou que copia uma célula (=D10) continua sendo lançamento.
func formulaTotalizadora(fo string) bool {
	u := strings.ToUpper(fo)
	if strings.Contains(u, "SUM(") || strings.Contains(u, "SOMA(") || strings.Contains(u, "SUBTOTAL(") {
		return true
	}
	return len(reCelula.FindAllString(u, -1)) >= 2
}

func (p *Planilha) ignorar(rotulo string) {
	r := strings.Join(strings.Fields(rotulo), " ")
	for _, x := range p.Ignoradas {
		if chave(x) == chave(r) {
			return
		}
	}
	p.Ignoradas = append(p.Ignoradas, r)
}

// historico lê "dd/mm/aaaa: R$ 1.234,56" (ou "$172,10" nas contas em dólar).
func historico(txt string) (SaldoPlanilha, bool) {
	x := reHist.FindStringSubmatch(strings.TrimSpace(txt))
	if x == nil {
		return SaldoPlanilha{}, false
	}
	d, _ := strconv.Atoi(x[1])
	m, _ := strconv.Atoi(x[2])
	data := fmt.Sprintf("%s-%02d-%02d", x[3], m, d)
	if _, err := time.Parse(time.DateOnly, data); err != nil {
		return SaldoPlanilha{}, false
	}
	num := strings.ReplaceAll(strings.ReplaceAll(x[4], ".", ""), ",", ".")
	v, ok := centavos(num)
	if !ok {
		return SaldoPlanilha{}, false
	}
	return SaldoPlanilha{Data: data, Valor: v}, true
}
