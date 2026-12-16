package importacao

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"github.com/ThiagoPffer/piffer-financas/api/internal/db"
	"github.com/ThiagoPffer/piffer-financas/api/internal/fluxo"
)

// mesPlanilha descreve uma coluna de mês da planilha de teste.
type mesPlanilha struct {
	nome   string
	va     [][2]any // descrição, valor
	mov    [][2]any
	fatura [][2]any // itens do cartão
}

// planilhaTeste monta um .xlsx no formato da planilha real: pares de colunas por mês,
// blocos VA/VR, Movimentações (com a linha de fatura apontando para o TOTAL do detalhamento).
func planilhaTeste(t *testing.T, abas map[string][]mesPlanilha) []byte {
	t.Helper()
	f := excelize.NewFile()
	f.SetSheetName("Sheet1", "Saldos")
	set := func(aba, c string, v any) {
		if err := f.SetCellValue(aba, c, v); err != nil {
			t.Fatal(err)
		}
	}
	set("Saldos", "A1", "Total líquido")
	set("Saldos", "B1", "Inter")
	set("Saldos", "C1", "CDB Banco")
	set("Saldos", "B2", 1423.5)
	set("Saldos", "C2", 41023)
	set("Saldos", "A8", "Total não-líquido")
	set("Saldos", "B8", "FGTS")
	set("Saldos", "B9", 49239)
	set("Saldos", "A15", "Dólar - cot. R$ 5,7")
	set("Saldos", "B15", "Conta USD")
	set("Saldos", "B16", 5023)
	for aba, ms := range abas {
		f.NewSheet(aba)
		for i, m := range ms {
			cd, _ := excelize.ColumnNumberToName(2*i + 1)
			cv, _ := excelize.ColumnNumberToName(2*i + 2)
			set(aba, cd+"1", m.nome)
			set(aba, cd+"2", "VA/VR")
			r := 3
			for _, x := range m.va {
				set(aba, fmt.Sprintf("%s%d", cd, r), x[0])
				set(aba, fmt.Sprintf("%s%d", cv, r), x[1])
				r++
			}
			set(aba, fmt.Sprintf("%s%d", cd, r), "GASTOS")
			set(aba, fmt.Sprintf("%s%d", cd, r+1), "TOTAL")
			set(aba, fmt.Sprintf("%s%d", cd, r+2), "SALDO")
			set(aba, cd+"10", "Movimentações financeiras")
			r = 11
			var total float64
			for _, x := range m.mov {
				set(aba, fmt.Sprintf("%s%d", cd, r), x[0])
				set(aba, fmt.Sprintf("%s%d", cv, r), x[1])
				total += toF(x[1])
				r++
			}
			var totFat float64
			for _, x := range m.fatura {
				totFat += toF(x[1])
			}
			if len(m.fatura) > 0 {
				set(aba, fmt.Sprintf("%s%d", cd, r), "Fatura Cartão X")
				set(aba, fmt.Sprintf("%s%d", cv, r), totFat)
				f.SetCellFormula(aba, fmt.Sprintf("%s%d", cv, r), fmt.Sprintf("%s52", cv))
				total += totFat
			}
			set(aba, cd+"49", "TOTAL")
			set(aba, cv+"49", total)
			set(aba, cd+"50", "ACUMULADO NO ANO")
			set(aba, cd+"51", "Fatura cartão x - detalhamento")
			set(aba, cd+"52", "TOTAL")
			set(aba, cv+"52", totFat)
			for j, x := range m.fatura {
				set(aba, fmt.Sprintf("%s%d", cd, 53+j), x[0])
				set(aba, fmt.Sprintf("%s%d", cv, 53+j), x[1])
			}
		}
	}
	b, err := f.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func toF(v any) float64 {
	switch x := v.(type) {
	case int:
		return float64(x)
	case float64:
		return x
	}
	return 0
}

func arquivoPadrao(t *testing.T) []byte {
	return planilhaTeste(t, map[string][]mesPlanilha{
		"Fluxo 2026": {
			{nome: "Novembro", va: [][2]any{{"Recarga alelo", 3000}}, mov: [][2]any{{"Salário", 6924}, {"Celesc", -350}, {"Avulso", -10}},
				fatura: [][2]any{{"Notebook 1/3", -100.01}, {"Tênis 2/2", -50}}},
			{nome: "Dezembro", va: [][2]any{{"Recarga alelo", 3000}, {"Mercado", 0}}, mov: [][2]any{{"Salário", 6924}, {"Celesc", -360}},
				fatura: [][2]any{{"Notebook 2/3", -100}, {"Cafe", -14}}},
		},
		"Fluxo 2027": {
			{nome: "Janeiro", va: [][2]any{{"Recarga alelo", 3000}}, mov: [][2]any{{"Salário", 6924}, {"Celesc", -370}},
				fatura: [][2]any{{"Notebook 3/3", -100}}},
			{nome: "Fevereiro", va: [][2]any{{"Recarga alelo", 3000}, {"(25/02) Mercado", -120.5}}, mov: [][2]any{{"Salário", 7000}, {"Celesc", -370}}},
		},
	})
}

func novoStore(t *testing.T) *Store {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	if _, err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatal(err)
	}
	agora := func() time.Time { return time.Date(2027, 1, 15, 12, 0, 0, 0, time.UTC) }
	fl := fluxo.New(conn)
	fl.Now, fl.Cartao.Now = agora, agora
	s := New(conn, fl)
	s.Now = agora
	return s
}

func TestLer(t *testing.T) {
	p, err := Ler(arquivoPadrao(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Contas) != 4 || p.Contas[0].Saldo != 142350 || p.Contas[3].Grupo != "dolar" {
		t.Fatalf("contas = %+v", p.Contas)
	}
	if len(p.Meses) != 4 || p.Meses[0].Competencia != "2026-11" || p.Meses[3].Competencia != "2027-02" {
		t.Fatalf("meses = %d", len(p.Meses))
	}
	nov := p.Meses[0]
	if len(nov.Movimentacao) != 3 || len(nov.Faturas) != 1 || nov.Faturas[0].Cartao != "Cartão X" || nov.Faturas[0].Linha != "Fatura Cartão X" {
		t.Fatalf("novembro = %+v", nov)
	}
	if *nov.Total != 692400-35000-1000-15001 {
		t.Fatalf("total = %d", *nov.Total)
	}
	fev := p.Meses[3]
	if len(fev.Beneficio) != 2 || fev.Beneficio[1].Descricao != "Mercado" || fev.Beneficio[1].Data != "2027-02-25" {
		t.Fatalf("fevereiro VA = %+v", fev.Beneficio)
	}
	if len(p.Meses[1].Beneficio) != 1 {
		t.Fatal("valor zero deveria ser ignorado")
	}
	if _, err := Ler([]byte("não é xlsx")); err == nil {
		t.Fatal("arquivo inválido deveria falhar")
	}
}

func TestAnalisarEImportar(t *testing.T) {
	ctx := context.Background()
	s := novoStore(t)
	arq := arquivoPadrao(t)
	a, err := s.Analisar(ctx, arq)
	if err != nil {
		t.Fatal(err)
	}
	if a.Inicio != "2026-11" || a.Fim != "2027-02" || len(a.Contas) != 4 || a.Contas[1].Tipo != "investimento" || a.Contas[3].Moeda != "USD" {
		t.Fatalf("análise: %+v", a)
	}
	tipos := map[string]PropDescricao{}
	for _, d := range a.Descricoes {
		tipos[d.Chave] = d
	}
	if tipos["movimentacao:salario"].Tipo != "recorrencia" || !tipos["movimentacao:celesc"].Variavel || tipos["movimentacao:avulso"].Tipo != "avulso" ||
		tipos["beneficio:recarga alelo"].Tipo != "recorrencia" || tipos["fatura:fatura cartao x"].Tipo != "fatura" ||
		tipos["cartao:cartao x:notebook"].Parcelas != 3 || tipos["cartao:cartao x:cafe"].Tipo != "compra" {
		t.Fatalf("descrições: %+v", a.Descricoes)
	}
	if a.Contadores.Compras != 3 || a.Contadores.Recorrencias != 3 || len(a.Cartoes) != 1 || !a.Beneficio.Usado {
		t.Fatalf("contadores: %+v cartões %+v", a.Contadores, a.Cartoes)
	}

	e := Escolhas{
		Cartoes:    []EscCartao{{Nome: "Cartão X", DiaFechamento: 3, DiaVencimento: 10}},
		Descricoes: []EscDescricao{{Chave: "movimentacao:celesc", Tipo: "avulso"}},
	}
	r, err := s.Importar(ctx, arq, e)
	if err != nil {
		t.Fatal(err)
	}
	if r.Contas != 4 || r.ContasCriadas != 5 || r.Recorrencias != 2 || r.Compras != 3 || r.CartoesCriados != 1 || r.MesesConferidos != 4 {
		t.Fatalf("resultado: %+v", r)
	}
	if len(r.Divergencias) != 0 {
		t.Fatalf("divergências: %+v", r.Divergencias)
	}
	// Tênis 2/2 em nov: a 1ª parcela (out, antes da planilha) é criada para fechar a compra.
	var n int
	var total int64
	s.DB.QueryRow(`SELECT COUNT(1), SUM(p.valor) FROM parcela p JOIN compra c ON c.id = p.compra_id WHERE c.descricao = 'Tênis'`).Scan(&n, &total)
	if n != 2 || total != -10000 {
		t.Fatalf("tênis: %d parcelas, %d", n, total)
	}
	// Salário: ligado à recorrência; fevereiro (7000) é o valor da recorrência, jan fica ajustado.
	rs, err := s.Fluxo.ListarRecorrencias(ctx)
	if err != nil || len(rs) != 2 {
		t.Fatalf("recorrências: %v %d", err, len(rs))
	}
	m, err := s.Fluxo.VisaoMes(ctx, 2027, 2)
	if err != nil {
		t.Fatal(err)
	}
	var sal fluxo.Lancamento
	for _, l := range m.Lancamentos {
		if l.Descricao == "Salário" {
			sal = l
		}
	}
	if sal.RecorrenciaID == nil || sal.Valor != 700000 || !sal.Previsto || sal.Origem != "importado" {
		t.Fatalf("salário fev: %+v", sal)
	}
	if m.Beneficio.Saldo != 1200000-12050 {
		t.Fatalf("saldo VA: %d", m.Beneficio.Saldo)
	}
	// Sem pular nem duplicar: depois da planilha, a recorrência continua prevista.
	mar, _ := s.Fluxo.VisaoMes(ctx, 2027, 3)
	if len(mar.Lancamentos) != 1 || mar.Lancamentos[0].Origem != "recorrencia" || mar.Lancamentos[0].Valor != 700000 {
		t.Fatalf("março: %+v", mar.Lancamentos)
	}

	// Reimportar exige substituir e não duplica.
	if _, err := s.Importar(ctx, arq, e); !errors.Is(err, ErrJaImportado) {
		t.Fatalf("reimportar sem substituir: %v", err)
	}
	var antes int
	s.DB.QueryRow(`SELECT COUNT(1) FROM lancamento`).Scan(&antes)
	e.Substituir = true
	r2, err := s.Importar(ctx, arq, e)
	if err != nil || r2.ContasCriadas != 0 || r2.CartoesCriados != 0 || len(r2.Divergencias) != 0 {
		t.Fatalf("substituir: %v %+v", err, r2)
	}
	var depois int
	s.DB.QueryRow(`SELECT COUNT(1) FROM lancamento`).Scan(&depois)
	if antes != depois {
		t.Fatalf("lançamentos antes %d depois %d", antes, depois)
	}
	// Histórico: as duas importações, a mais recente primeiro, com o detalhe gravado.
	hs, err := s.ListarHistorico(ctx, 0)
	if err != nil || len(hs) != 2 || hs[0].ID != r2.HistoricoID || !hs[0].Substituiu || hs[1].Substituiu ||
		hs[0].Origem != "arquivo" || hs[0].Inicio == "" || hs[0].Resultado != nil {
		t.Fatalf("histórico: %v %+v", err, hs)
	}
	h, err := s.ObterHistorico(ctx, r2.HistoricoID)
	if err != nil || h.Resultado == nil || h.Resultado.Lancamentos != r2.Lancamentos || h.Resultado.MesesConferidos != r2.MesesConferidos {
		t.Fatalf("detalhe: %v %+v", err, h)
	}
	if _, err := s.ObterHistorico(ctx, 999); !errors.Is(err, ErrNaoEncontrado) {
		t.Fatalf("inexistente: %v", err)
	}
	a2, _ := s.Analisar(ctx, arq)
	if !a2.JaImportado || a2.Contas[0].ContaID == nil || a2.Cartoes[0].CartaoID == nil {
		t.Fatalf("segunda análise: %+v", a2)
	}
}

// comTotalizadores acrescenta linhas calculadas da planilha real (SALDO, TOTAL REAL,
// DIFERENÇA) antes e depois do TOTAL de novembro.
func comTotalizadores(t *testing.T, arq []byte) []byte {
	t.Helper()
	f, err := excelize.OpenReader(bytes.NewReader(arq))
	if err != nil {
		t.Fatal(err)
	}
	aba := "Fluxo 2026"
	f.SetCellValue(aba, "A40", "Sobra calculada")
	f.SetCellValue(aba, "B40", 6564)
	f.SetCellFormula(aba, "B40", "B11+B12")
	f.SetCellValue(aba, "A41", "Ajuste")
	f.SetCellValue(aba, "B41", 150)
	f.SetCellFormula(aba, "B41", "100+50")
	f.SetCellValue(aba, "A42", "SALDO")
	f.SetCellValue(aba, "B42", 999)
	f.SetCellValue(aba, "B50", 6564)
	b, err := f.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	// Linhas depois do TOTAL (TOTAL REAL, DIFERENÇA) ficam entre o TOTAL (49) e o detalhamento (51).
	f2, _ := excelize.OpenReader(bytes.NewReader(b.Bytes()))
	f2.SetCellValue(aba, "A50", "TOTAL REAL")
	f2.SetCellValue(aba, "B50", 7000)
	b2, _ := f2.WriteToBuffer()
	return b2.Bytes()
}

func TestLerIgnoraTotalizadores(t *testing.T) {
	p, err := Ler(comTotalizadores(t, arquivoPadrao(t)))
	if err != nil {
		t.Fatal(err)
	}
	nov := p.Meses[0]
	var descs []string
	for _, it := range nov.Movimentacao {
		descs = append(descs, it.Descricao)
	}
	if len(nov.Movimentacao) != 4 || descs[3] != "Ajuste" {
		t.Fatalf("movimentação = %v", descs)
	}
	if len(p.Ignoradas) != 3 || p.Ignoradas[0] != "Sobra calculada" || p.Ignoradas[1] != "SALDO" || p.Ignoradas[2] != "TOTAL REAL" {
		t.Fatalf("ignoradas = %v", p.Ignoradas)
	}
	if !strings.Contains(strings.Join(p.Avisos, "|"), "totalizadoras ignoradas") {
		t.Fatalf("avisos = %v", p.Avisos)
	}
}

func TestImportarCartaoIgnoradoERenomeado(t *testing.T) {
	ctx := context.Background()
	s := novoStore(t)
	arq := arquivoPadrao(t)
	// Cartão ignorado: sem cartão nem compras; a linha da fatura vira lançamento e o TOTAL fecha.
	r, err := s.Importar(ctx, arq, Escolhas{
		Cartoes:    []EscCartao{{Nome: "Cartão X", Ignorar: true}},
		Descricoes: []EscDescricao{{Chave: "movimentacao:avulso", Tipo: "ignorar"}, {Chave: "movimentacao:celesc", Tipo: "avulso", ContaNome: "Inter"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if r.Compras != 0 || r.CartoesCriados != 0 {
		t.Fatalf("resultado: %+v", r)
	}
	if len(r.Divergencias) != 1 || r.Divergencias[0].Competencia != "2026-11" || r.Divergencias[0].Planilha-r.Divergencias[0].Sistema != -1000 {
		t.Fatalf("só novembro difere, pelo Avulso ignorado: %+v", r.Divergencias)
	}
	var n int
	s.DB.QueryRow(`SELECT COUNT(1) FROM lancamento WHERE descricao = 'Fatura Cartão X' AND origem = 'importado'`).Scan(&n)
	if n != 3 {
		t.Fatalf("linhas de fatura como lançamento: %d", n)
	}
	var semConta int
	s.DB.QueryRow(`SELECT COUNT(1) FROM lancamento WHERE descricao = 'Celesc' AND conta_id IS NULL`).Scan(&semConta)
	if semConta != 0 {
		t.Fatal("Celesc deveria estar ligada à conta Inter criada na importação")
	}

	// Renomeado e ligado a uma conta criada na mesma importação.
	r, err = s.Importar(ctx, arq, Escolhas{Substituir: true,
		Cartoes: []EscCartao{{Nome: "Cartão X", NovoNome: "Nubank", DiaFechamento: 3, DiaVencimento: 10, ContaNome: "Inter"}}})
	if err != nil || r.CartoesCriados != 1 || len(r.Divergencias) != 0 {
		t.Fatalf("%v %+v", err, r)
	}
	var nome string
	var conta *int64
	s.DB.QueryRow(`SELECT nome, conta_id FROM cartao`).Scan(&nome, &conta)
	if nome != "Nubank" || conta == nil {
		t.Fatalf("cartão: %s %v", nome, conta)
	}
	if _, err := s.Importar(ctx, arq, Escolhas{Substituir: true, Descricoes: []EscDescricao{{Chave: "movimentacao:celesc", ContaNome: "Não existe"}}}); err == nil {
		t.Fatal("conta inexistente deveria falhar")
	}
}

// Layouts da planilha real: anos sem título de bloco (2 colunas por mês) e anos
// com coluna de marcação antes de cada mês e bloco "Plano orçamentário".
func TestLerLayoutsPorAno(t *testing.T) {
	f := excelize.NewFile()
	f.SetSheetName("Sheet1", "Saldos")
	set := func(aba, c string, v any) {
		if err := f.SetCellValue(aba, c, v); err != nil {
			t.Fatal(err)
		}
	}
	set("Saldos", "A1", "Total líquido")
	set("Saldos", "B1", "Inter")
	set("Saldos", "B2", 0.3)
	set("Saldos", "B4", "13/07/2026: R$ 4,10")
	set("Saldos", "B5", "25/08/2026: R$ 1.002,20")
	set("Saldos", "B6", "texto qualquer")
	set("Saldos", "A8", "Dólar - cot.")
	set("Saldos", "B8", "Inter (dólar)")
	set("Saldos", "B9", 172.1)
	set("Saldos", "B11", "01/12/2026: $172,10")

	// 2023: começa em agosto, sem títulos; fatura sem detalhamento.
	f.NewSheet("Fluxo 2023")
	set("Fluxo 2023", "A1", "Agosto")
	set("Fluxo 2023", "A2", "Quantia total")
	set("Fluxo 2023", "B2", 5979.34)
	set("Fluxo 2023", "A3", "Fatura C6")
	set("Fluxo 2023", "B3", -622.71)
	set("Fluxo 2023", "A10", "TOTAL")
	set("Fluxo 2023", "B10", 5356.63)
	set("Fluxo 2023", "A11", "ACUMULADO")
	set("Fluxo 2023", "B11", 5356.63)

	// 2026: marcação | descrição | valor por mês.
	a := "Fluxo 2026"
	f.NewSheet(a)
	set(a, "B1", "Janeiro")
	set(a, "B2", "Plano orçamentário")
	set(a, "B3", "Orçamento")
	set(a, "C3", 500)
	set(a, "B4", "Bolsa 1/2")
	set(a, "C4", -125.9)
	set(a, "B6", "VA/VR")
	set(a, "B7", "Recarga alelo")
	set(a, "C7", 1666.63)
	set(a, "B8", "TOTAL")
	set(a, "C8", 1666.63)
	set(a, "B10", "Movimentações financeiras")
	set(a, "A11", true)
	set(a, "B11", "Salário")
	set(a, "C11", 2127.18)
	set(a, "A12", true)
	set(a, "B12", "Fatura Itaú GPA")
	set(a, "C12", -50)
	f.SetCellFormula(a, "C12", "C21") // aponta para um item, não para o TOTAL
	set(a, "B15", "TOTAL")
	set(a, "C15", 2077.18)
	set(a, "B16", "SALDO")
	set(a, "C16", 9000)
	set(a, "B19", "Fatura itaú - detalhamento")
	set(a, "B20", "TOTAL")
	set(a, "C20", -80)
	set(a, "B21", "Gasolina")
	set(a, "C21", -50)
	set(a, "B22", "Spotify")
	set(a, "C22", -30)
	set(a, "E1", "Fevereiro")
	set(a, "E10", "Movimentações financeiras")
	set(a, "D11", true)
	set(a, "E11", "Salário")
	set(a, "F11", 2556.77)
	set(a, "E15", "TOTAL")
	set(a, "F15", 2556.77)
	buf, err := f.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	p, err := Ler(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Contas) != 2 || len(p.Contas[0].Historico) != 2 || p.Contas[0].Historico[1] != (SaldoPlanilha{"2026-08-25", 100220}) ||
		len(p.Contas[1].Historico) != 1 || p.Contas[1].Historico[0].Valor != 17210 {
		t.Fatalf("contas = %+v", p.Contas)
	}
	if len(p.Meses) != 3 || p.Meses[0].Competencia != "2023-08" || p.Meses[1].Competencia != "2026-01" || p.Meses[2].Competencia != "2026-02" {
		t.Fatalf("meses = %+v", p.Meses)
	}
	ago := p.Meses[0]
	if len(ago.Movimentacao) != 2 || ago.Movimentacao[1].Descricao != "Fatura C6" {
		t.Fatalf("2023 sem títulos: %+v", ago.Movimentacao)
	}
	jan := p.Meses[1]
	if len(jan.Movimentacao) != 1 || jan.Movimentacao[0].Descricao != "Salário" || len(jan.Beneficio) != 1 {
		t.Fatalf("2026 jan (plano orçamentário fora): mov %+v va %+v", jan.Movimentacao, jan.Beneficio)
	}
	if len(jan.Faturas) != 1 || jan.Faturas[0].Linha != "Fatura Itaú GPA" || jan.Faturas[0].Total != -8000 {
		t.Fatalf("fatura ligada pelo item: %+v", jan.Faturas)
	}
	if len(p.Meses[2].Movimentacao) != 1 || p.Meses[2].Movimentacao[0].Valor != 255677 {
		t.Fatalf("fevereiro: %+v", p.Meses[2].Movimentacao)
	}
	if !strings.Contains(strings.Join(p.Avisos, "|"), "aponta para um item do detalhamento") {
		t.Fatalf("avisos: %v", p.Avisos)
	}
}

// Planilha real (jan/2024): linha "Acumulado" do ano anterior dentro do SUM do TOTAL.
func TestLerAcumuladoDentroDoTotal(t *testing.T) {
	f, err := excelize.OpenReader(bytes.NewReader(arquivoPadrao(t)))
	if err != nil {
		t.Fatal(err)
	}
	aba := "Fluxo 2026"
	f.SetCellValue(aba, "A40", "Acumulado")
	f.SetCellValue(aba, "B40", 4273)
	f.SetCellValue(aba, "B49", 6564+4273-100.01-50) // TOTAL da planilha soma o acumulado
	f.SetCellFormula(aba, "B49", "SUM(B11:B45)")
	b, _ := f.WriteToBuffer()
	s := novoStore(t)
	r, err := s.Importar(context.Background(), b.Bytes(), Escolhas{Cartoes: []EscCartao{{Nome: "Cartão X", DiaFechamento: 3, DiaVencimento: 10}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Divergencias) != 0 {
		t.Fatalf("divergências: %+v", r.Divergencias)
	}
	if !strings.Contains(strings.Join(r.Avisos, "|"), "2026-11: o TOTAL da planilha inclui 4273,00") {
		t.Fatalf("avisos: %v", r.Avisos)
	}
}

// Linha "Fatura X" digitada à mão (sem fórmula) com o mesmo valor do TOTAL do detalhamento.
func TestLerFaturaSemFormula(t *testing.T) {
	f, err := excelize.OpenReader(bytes.NewReader(arquivoPadrao(t)))
	if err != nil {
		t.Fatal(err)
	}
	aba := "Fluxo 2026"
	f.SetCellFormula(aba, "B14", "") // Novembro: "Fatura Cartão X" passa a ser valor fixo
	b, _ := f.WriteToBuffer()
	p, err := Ler(b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	nov := p.Meses[0]
	if nov.Faturas[0].Linha != "Fatura Cartão X" || len(nov.Movimentacao) != 3 {
		t.Fatalf("fatura %+v, movimentação %+v", nov.Faturas[0], nov.Movimentacao)
	}
	// Valor diferente do TOTAL: continua lançamento comum.
	f.SetCellValue(aba, "B14", -1)
	b, _ = f.WriteToBuffer()
	if p, _ = Ler(b.Bytes()); p.Meses[0].Faturas[0].Linha != "" || len(p.Meses[0].Movimentacao) != 4 {
		t.Fatalf("valor diferente: %+v", p.Meses[0])
	}
}

// FIN-0017: dia da recorrência escolhido na revisão e descarte em lote (reimportação com as escolhas revistas).
func TestRevisarRecorrencias(t *testing.T) {
	ctx := context.Background()
	s := novoStore(t)
	arq := arquivoPadrao(t)
	a, err := s.Analisar(ctx, arq)
	if err != nil {
		t.Fatal(err)
	}
	e := EscolhasPadrao(a)
	r, err := s.Importar(ctx, arq, e)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.RecorrenciasCriadas) != 3 {
		t.Fatalf("criadas: %+v", r.RecorrenciasCriadas)
	}
	var diaSalario int
	s.DB.QueryRow(`SELECT v.dia FROM recorrencia_versao v WHERE v.descricao = 'Salário'`).Scan(&diaSalario)
	if diaSalario != DiaRecorrencia {
		t.Fatalf("dia padrão = %d", diaSalario)
	}
	// Revisão: salário no dia 5, Celesc descartada.
	for i := range e.Descricoes {
		switch e.Descricoes[i].Chave {
		case "movimentacao:salario":
			e.Descricoes[i].Dia = 5
		case "movimentacao:celesc":
			e.Descricoes[i].Tipo = "avulso"
		}
	}
	e.Substituir = true
	r, err = s.Importar(ctx, arq, e)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.RecorrenciasCriadas) != 2 || len(r.Divergencias) != 0 {
		t.Fatalf("depois da revisão: %+v %+v", r.RecorrenciasCriadas, r.Divergencias)
	}
	var n int
	s.DB.QueryRow(`SELECT COUNT(*) FROM recorrencia`).Scan(&n)
	if n != 2 {
		t.Fatalf("recorrências no banco = %d", n)
	}
	var datas []string
	rows, _ := s.DB.Query(`SELECT data FROM lancamento WHERE descricao = 'Salário' ORDER BY data`)
	for rows.Next() {
		var d string
		rows.Scan(&d)
		datas = append(datas, d)
	}
	rows.Close()
	if len(datas) < 4 || datas[0] != "2026-11-05" || datas[len(datas)-1][8:] != "05" {
		t.Fatalf("datas do salário: %v", datas)
	}
	s.DB.QueryRow(`SELECT COUNT(*) FROM lancamento WHERE descricao = 'Celesc' AND recorrencia_id IS NOT NULL`).Scan(&n)
	if n != 0 {
		t.Fatalf("Celesc ainda ligada a recorrência: %d", n)
	}
	// Dia inválido.
	e.Descricoes[0].Dia = 40
	for i := range e.Descricoes {
		if e.Descricoes[i].Chave == "movimentacao:salario" {
			e.Descricoes[i].Dia = 40
		}
	}
	if _, err := s.Importar(ctx, arq, e); err == nil || !strings.Contains(err.Error(), "dia inválido") {
		t.Fatalf("dia 40: %v", err)
	}
}

// Dia da recorrência vindo da planilha: "(dd/mm) Descrição".
func TestDiaRecorrenciaDaPlanilha(t *testing.T) {
	ctx := context.Background()
	s := novoStore(t)
	arq := planilhaTeste(t, map[string][]mesPlanilha{
		"Fluxo 2026": {
			{nome: "Outubro", mov: [][2]any{{"(10/10) Aluguel", -900}}},
			{nome: "Novembro", mov: [][2]any{{"(10/11) Aluguel", -900}}},
			{nome: "Dezembro", mov: [][2]any{{"Aluguel", -900}}},
		},
	})
	a, err := s.Analisar(ctx, arq)
	if err != nil {
		t.Fatal(err)
	}
	var prop PropDescricao
	for _, d := range a.Descricoes {
		if d.Chave == "movimentacao:aluguel" {
			prop = d
		}
	}
	if prop.Tipo != "recorrencia" || prop.Dia != 10 || !prop.DiaPlanilha {
		t.Fatalf("proposta: %+v", prop)
	}
	r, err := s.Importar(ctx, arq, EscolhasPadrao(a))
	if err != nil {
		t.Fatal(err)
	}
	if len(r.RecorrenciasCriadas) != 1 || r.RecorrenciasCriadas[0].Dia != 10 {
		t.Fatalf("criadas: %+v", r.RecorrenciasCriadas)
	}
	var data string
	s.DB.QueryRow(`SELECT data FROM lancamento WHERE competencia = '2026-12' AND descricao = 'Aluguel'`).Scan(&data)
	if data != "2026-12-10" {
		t.Fatalf("dezembro sem data na planilha: %q", data)
	}
}
