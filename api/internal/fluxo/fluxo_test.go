package fluxo

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/xuri/excelize/v2"

	"github.com/ThiagoPffer/piffer-financas/api/internal/cartoes"

	"github.com/ThiagoPffer/piffer-financas/api/internal/db"
)

func novo(t *testing.T) (*Store, int64, int64) {
	t.Helper()
	ctx := context.Background()
	conn, err := db.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	if _, err := db.Migrate(ctx, conn); err != nil {
		t.Fatal(err)
	}
	r, _ := conn.Exec(`INSERT INTO conta(nome, tipo) VALUES ('Inter', 'corrente')`)
	inter, _ := r.LastInsertId()
	r, _ = conn.Exec(`INSERT INTO conta(nome, tipo) VALUES ('Alelo', 'beneficio')`)
	alelo, _ := r.LastInsertId()
	return New(conn), inter, alelo
}

func TestVisoes(t *testing.T) {
	ctx := context.Background()
	s, inter, alelo := novo(t)
	add := func(desc string, v int64, data string, conta *int64) Lancamento {
		t.Helper()
		l, err := s.Criar(ctx, Dados{Descricao: desc, Valor: v, Data: data, ContaID: conta}, "")
		if err != nil {
			t.Fatal(err)
		}
		return l
	}
	// Janeiro e fevereiro do modelo (sem faturas).
	for _, m := range []string{"2027-01", "2027-02"} {
		add("Salário", 692400, m+"-05", &inter)
		add("Capital Social Cresol", 40000, m+"-05", nil)
		add("Financiamento", -100000, m+"-10", nil)
		add("Condomínio", -30000, m+"-10", &inter)
		add("Celesc", -36000, m+"-15", &inter)
		add("Gás", -2957, m+"-15", &inter)
		add("Gasto fixo xpto", -15001, m+"-20", &inter)
		add("Aluguel Impressora", -15000, m+"-25", nil)
		add("Recarga alelo", 300000, m+"-01", &alelo)
	}
	add("Mercado", -124000, "2027-01-12", &alelo)
	add("Restaurantes", -61000, "2027-01-20", &alelo)
	// Competência diferente da data: pago em dezembro, conta em janeiro.
	add("Seguro", -10000, "2026-12-28", &inter)
	seg, _ := s.Alterar(ctx, 21, Dados{Descricao: "Seguro", Valor: -10000, Data: "2026-12-28", Competencia: "2027-01", ContaID: &inter})
	if seg.Competencia != "2027-01" {
		t.Fatalf("competência: %+v", seg)
	}

	m, err := s.VisaoMes(ctx, 2027, 1)
	if err != nil {
		t.Fatal(err)
	}
	// 6924 + 400 - 1000 - 300 - 360 - 29,57 - 150,01 - 150 - 100 = 5234,42
	if m.Resumo.Total != 523442 || m.Resumo.Entradas != 732400 || m.Resumo.AcumuladoAno != 523442 || len(m.Lancamentos) != 9 {
		t.Fatalf("jan: %+v (%d lanç.)", m.Resumo, len(m.Lancamentos))
	}
	if m.Beneficio.Total != 115000 || m.Beneficio.Gastos != -185000 || m.Beneficio.Saldo != 115000 || len(m.Beneficio.Lancamentos) != 3 {
		t.Fatalf("VA jan: %+v", m.Beneficio)
	}
	f, _ := s.VisaoMes(ctx, 2027, 2)
	// fevereiro sem o seguro: 5334,42; acumulado 10568,84. VA: 1150 + 3000.
	if f.Resumo.Total != 533442 || f.Resumo.AcumuladoAno != 1056884 || f.Beneficio.Saldo != 415000 {
		t.Fatalf("fev: %+v %+v", f.Resumo, f.Beneficio)
	}

	a, err := s.VisaoAno(ctx, 2027)
	if err != nil {
		t.Fatal(err)
	}
	// Ordem da primeira aparição: o Seguro (data 28/12) vem antes do Salário.
	if len(a.Movimentacao.Linhas) != 9 || a.Movimentacao.Linhas[1].Descricao != "Salário" || a.Movimentacao.Linhas[1].Total != 1384800 {
		t.Fatalf("grade: %+v", a.Movimentacao.Linhas)
	}
	if a.Movimentacao.Linhas[1].Valores[2] != nil || *a.Movimentacao.Linhas[1].Valores[1] != 692400 {
		t.Fatal("valores por mês errados")
	}
	if a.Acumulado[11] != 1056884 || a.BenefGastos[0] != -185000 || a.BenefSaldo[11] != 415000 {
		t.Fatalf("acumulados: %v %v %v", a.Acumulado, a.BenefGastos, a.BenefSaldo)
	}

	// Saldo do benefício atravessa o ano.
	n, _ := s.VisaoMes(ctx, 2028, 1)
	if n.Beneficio.Saldo != 415000 || n.Resumo.AcumuladoAno != 0 {
		t.Fatalf("2028: %+v %+v", n.Resumo, n.Beneficio)
	}

	var buf bytes.Buffer
	if err := ExportarXLSX(&buf, a); err != nil {
		t.Fatal(err)
	}
	x, err := excelize.OpenReader(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := x.GetCellValue("Fluxo 2027", "A3"); v != "Salário" {
		t.Fatalf("xlsx A3=%q", v)
	}
	if v, _ := x.GetCellValue("Fluxo 2027", "C3"); v != "6,924.00" {
		t.Fatalf("xlsx C3=%q", v)
	}
}

func TestValidacao(t *testing.T) {
	ctx := context.Background()
	s, _, _ := novo(t)
	var v *ErrValidacao
	casos := []Dados{
		{Descricao: "", Valor: 1, Data: "2027-01-01"},
		{Descricao: "x", Valor: 0, Data: "2027-01-01"},
		{Descricao: "x", Valor: 1, Data: "01/01/2027"},
		{Descricao: "x", Valor: 1, Data: "2027-01-01", Competencia: "2027-13"},
		{Descricao: "x", Valor: 1, Data: "2027-01-01", ContaID: ptr(99)},
	}
	for i, d := range casos {
		if _, err := s.Criar(ctx, d, ""); !errors.As(err, &v) {
			t.Errorf("caso %d: %v", i, err)
		}
	}
	if err := s.Excluir(ctx, 42); !errors.Is(err, ErrNaoEncontrado) {
		t.Fatal(err)
	}
	if _, err := s.VisaoMes(ctx, 2027, 13); !errors.As(err, &v) {
		t.Fatal("mês 13")
	}
}

func ptr(v int64) *int64 { return &v }

func TestFaturaNoFluxo(t *testing.T) {
	ctx := context.Background()
	s, inter, _ := novo(t)
	k, err := s.Cartao.Criar(ctx, cartoes.DadosCartao{Nome: "Cresol", DiaFechamento: 3, DiaVencimento: 10, ContaID: &inter})
	if err != nil {
		t.Fatal(err)
	}
	s.Cartao.CriarCompra(ctx, cartoes.DadosCompra{CartaoID: k.ID, Descricao: "Teclado", Data: "2026-12-08", ValorTotal: -19000, Parcelas: 8}, "")
	s.Criar(ctx, Dados{Descricao: "Salário", Valor: 692400, Data: "2027-01-05"}, "")
	m, err := s.VisaoMes(ctx, 2027, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Lancamentos) != 2 || m.Resumo.Total != 692400-2375 {
		t.Fatalf("mês: %+v", m)
	}
	f := m.Lancamentos[1]
	if f.Origem != "fatura" || f.Descricao != "Fatura Cresol" || f.CartaoID == nil || f.Data != "2027-01-10" || f.ID != 0 {
		t.Fatalf("linha de fatura: %+v", f)
	}
	a, _ := s.VisaoAno(ctx, 2027)
	if len(a.Movimentacao.Linhas) != 2 || a.Movimentacao.Linhas[1].Valores[7] == nil || a.Movimentacao.Linhas[1].Valores[8] != nil {
		t.Fatalf("grade: %+v", a.Movimentacao.Linhas)
	}
}
