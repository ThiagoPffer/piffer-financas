package contas

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/ThiagoPffer/piffer-financas/api/internal/db"
)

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
	s := New(conn)
	s.Now = func() time.Time { return time.Date(2027, 1, 20, 12, 0, 0, 0, time.UTC) }
	return s
}

func i64(v int64) *int64 { return &v }
func bptr(v bool) *bool  { return &v }

func TestContasESaldos(t *testing.T) {
	ctx := context.Background()
	s := novoStore(t)

	inter, err := s.Criar(ctx, NovaConta{Nome: "Inter", Tipo: Corrente, SaldoInicial: i64(142300), Data: "2026-12-01"})
	if err != nil {
		t.Fatal(err)
	}
	cdb, _ := s.Criar(ctx, NovaConta{Nome: "CDB Itaú", Tipo: Investimento, SaldoInicial: i64(4102300), Data: "2026-12-01"})
	fgts, _ := s.Criar(ctx, NovaConta{Nome: "FGTS", Tipo: NaoLiquido, SaldoInicial: i64(4923900), Data: "2026-12-01"})
	usd, _ := s.Criar(ctx, NovaConta{Nome: "Inter (dólar)", Tipo: Corrente, Moeda: "USD", SaldoInicial: i64(502300), Data: "2026-12-01"})
	fora, _ := s.Criar(ctx, NovaConta{Nome: "Reserva", Tipo: Corrente, SomaTotal: bptr(false), SaldoInicial: i64(100), Data: "2026-12-01"})

	if _, err := s.Criar(ctx, NovaConta{Nome: "inter", Tipo: Corrente}); !errors.Is(err, ErrNomeDuplicado) {
		t.Fatalf("duplicado: %v", err)
	}
	var v *ErrValidacao
	if _, err := s.Criar(ctx, NovaConta{Nome: "X", Tipo: "poupanca"}); !errors.As(err, &v) {
		t.Fatalf("tipo inválido: %v", err)
	}
	if _, err := s.Criar(ctx, NovaConta{Nome: "VA", Tipo: Beneficio, Moeda: "USD"}); !errors.As(err, &v) {
		t.Fatalf("benefício em USD: %v", err)
	}

	if _, err := s.RegistrarLote(ctx, "2027-01-10", "manual", []ItemLote{{inter.ID, 161000}, {cdb.ID, 4138000}}); err != nil {
		t.Fatal(err)
	}
	// Mesmo dia substitui.
	if _, err := s.RegistrarLote(ctx, "2027-01-10", "manual", []ItemLote{{inter.ID, 160000}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RegistrarLote(ctx, "2027-01-10", "manual", []ItemLote{{999, 1}}); !errors.As(err, &v) {
		t.Fatalf("conta inexistente: %v", err)
	}

	regs, total, err := s.Saldos(ctx, inter.ID, 10, 0)
	if err != nil || total != 2 || regs[0].Valor != 160000 || regs[0].Variacao == nil || *regs[0].Variacao != 17700 || regs[1].Variacao != nil {
		t.Fatalf("saldos=%+v total=%d err=%v", regs, total, err)
	}

	tot, err := s.TotaisEm(ctx, "2027-01-20")
	if err != nil {
		t.Fatal(err)
	}
	if tot.Liquido != 160000+4138000 || tot.NaoLiquido != 4923900 || tot.USD != 502300 || tot.ContasLiquido != 2 || tot.UltimoRegistro != "2027-01-10" {
		t.Fatalf("totais=%+v", tot)
	}
	ant, _ := s.TotaisEm(ctx, "2026-12-31")
	if ant.Liquido != 142300+4102300 {
		t.Fatalf("mês anterior=%+v", ant)
	}

	serie, err := s.SeriePatrimonio(ctx, 3)
	if err != nil || len(serie) != 3 || serie[0].Mes != "2026-11" || serie[0].Liquido != 0 || serie[2].Liquido != tot.Liquido {
		t.Fatalf("serie=%+v err=%v", serie, err)
	}
	sc, err := s.SerieConta(ctx, inter.ID, 0)
	if err != nil || len(sc) != 2 || *sc[0].Valor != 142300 || *sc[1].Valor != 160000 {
		t.Fatalf("serie conta=%+v err=%v", sc, err)
	}

	// Arquivar tira dos totais atuais, mas não do passado.
	if _, err := s.Alterar(ctx, cdb.ID, Alteracao{Arquivada: bptr(true)}); err != nil {
		t.Fatal(err)
	}
	tot, _ = s.TotaisEm(ctx, "2027-01-21")
	if tot.Liquido != 160000 {
		t.Fatalf("após arquivar=%+v", tot)
	}
	ativas, _ := s.Listar(ctx, false)
	todas, _ := s.Listar(ctx, true)
	if len(ativas) != 4 || len(todas) != 5 {
		t.Fatalf("ativas=%d todas=%d", len(ativas), len(todas))
	}

	if err := s.Excluir(ctx, fgts.ID); !errors.Is(err, ErrTemHistorico) {
		t.Fatalf("excluir com histórico: %v", err)
	}
	vazia, _ := s.Criar(ctx, NovaConta{Nome: "Nova", Tipo: Corrente})
	if err := s.Excluir(ctx, vazia.ID); err != nil {
		t.Fatal(err)
	}

	r, err := s.AlterarSaldo(ctx, regs[1].ID, "2026-12-02", 150000)
	if err != nil || r.Data != "2026-12-02" {
		t.Fatalf("alterar saldo: %+v %v", r, err)
	}
	if _, err := s.AlterarSaldo(ctx, regs[1].ID, "2027-01-10", 1); !errors.As(err, &v) {
		t.Fatalf("data duplicada: %v", err)
	}
	if err := s.ExcluirSaldo(ctx, regs[1].ID); err != nil {
		t.Fatal(err)
	}
	_ = usd
	_ = fora
}
