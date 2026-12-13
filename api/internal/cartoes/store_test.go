package cartoes

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/ThiagoPffer/piffer-financas/api/internal/db"
)

func TestCartoesECompras(t *testing.T) {
	ctx := context.Background()
	conn, err := db.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := db.Migrate(ctx, conn); err != nil {
		t.Fatal(err)
	}
	r, _ := conn.Exec(`INSERT INTO conta(nome, tipo) VALUES ('Cresol', 'corrente')`)
	contaID, _ := r.LastInsertId()
	s := New(conn)
	s.Now = func() time.Time { return time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC) }

	k, err := s.Criar(ctx, DadosCartao{Nome: "Cresol", DiaFechamento: 3, DiaVencimento: 10, ContaID: &contaID})
	if err != nil || k.ContaNome == nil || *k.ContaNome != "Cresol" {
		t.Fatalf("criar: %+v %v", k, err)
	}
	if _, err := s.Criar(ctx, DadosCartao{Nome: "cresol", DiaFechamento: 3, DiaVencimento: 10}); !errors.Is(err, ErrNomeDuplicado) {
		t.Fatalf("duplicado: %v", err)
	}
	var v *ErrValidacao
	if _, err := s.Criar(ctx, DadosCartao{Nome: "X", DiaFechamento: 0, DiaVencimento: 10}); !errors.As(err, &v) {
		t.Fatalf("dia inválido: %v", err)
	}

	// Reserva Ecoar 10x de 375 em 10/12/2026 -> 1ª parcela na fatura de janeiro.
	c, err := s.CriarCompra(ctx, DadosCompra{CartaoID: k.ID, Descricao: "Reserva Ecoar", Data: "2026-12-10", ValorTotal: -375000, Parcelas: 10}, "")
	if err != nil || c.PrimeiraFatura != "2027-01" || len(c.Lista) != 10 || c.Lista[9].Fatura != "2027-10" {
		t.Fatalf("compra: %+v %v", c, err)
	}
	// À vista no período da fatura de janeiro.
	s.CriarCompra(ctx, DadosCompra{CartaoID: k.ID, Descricao: "Spotify", Data: "2026-12-04", ValorTotal: -2390}, "")
	// Importada a partir de uma parcela do meio: 7/10 em janeiro -> primeira fatura em julho/2026.
	s.CriarCompra(ctx, DadosCompra{CartaoID: k.ID, Descricao: "Compras 1", Data: "2026-06-20", ValorTotal: -61820, Parcelas: 10, PrimeiraFatura: "2026-07"}, "importado")

	d, err := s.Detalhe(ctx, k.ID, "2027-01")
	if err != nil {
		t.Fatal(err)
	}
	if d.Total != -37500-2390-6182 || len(d.Itens) != 3 || d.Situacao != "aberta" {
		t.Fatalf("fatura jan: total=%d itens=%+v situação=%s", d.Total, d.Itens, d.Situacao)
	}
	if d.Comprometido[0].Competencia != "2027-02" || d.Comprometido[0].Total != -37500-6182 || d.Comprometido[3].Total != -37500 {
		t.Fatalf("comprometido: %+v", d.Comprometido)
	}
	dez, _ := s.Detalhe(ctx, k.ID, "2026-12")
	if dez.Situacao != "fechada" {
		t.Fatalf("dezembro deveria estar fechada: %+v", dez.Fatura)
	}

	// Editar recria as parcelas.
	c2, err := s.AlterarCompra(ctx, c.ID, DadosCompra{CartaoID: k.ID, Descricao: "Reserva Ecoar", Data: "2026-12-10", ValorTotal: -375000, Parcelas: 5})
	if err != nil || len(c2.Lista) != 5 || c2.Lista[0].Valor != -75000 {
		t.Fatalf("alterar: %+v %v", c2, err)
	}

	res, err := s.Resumo(ctx, "2027-01")
	if err != nil || len(res) != 1 || res[0].Total != -75000-2390-6182 || res[0].Itens != 3 {
		t.Fatalf("resumo: %+v %v", res, err)
	}
	tot, err := s.TotaisNoAno(ctx, 2027)
	if err != nil || len(tot) != 5 || tot[0].Vencimento != "2027-01-10" || tot[0].ContaID == nil {
		t.Fatalf("totais: %+v %v", tot, err)
	}

	if err := s.Excluir(ctx, k.ID); !errors.Is(err, ErrTemCompras) {
		t.Fatalf("excluir com compras: %v", err)
	}
	if err := s.ExcluirCompra(ctx, c.ID); err != nil {
		t.Fatal(err)
	}
	var n int
	conn.QueryRow(`SELECT COUNT(1) FROM parcela WHERE compra_id = ?`, c.ID).Scan(&n)
	if n != 0 {
		t.Fatal("parcelas não foram apagadas em cascata")
	}
}
