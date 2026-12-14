package sincronizacao

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"github.com/ThiagoPffer/piffer-financas/api/internal/db"
	"github.com/ThiagoPffer/piffer-financas/api/internal/fluxo"
	"github.com/ThiagoPffer/piffer-financas/api/internal/importacao"
	"github.com/ThiagoPffer/piffer-financas/api/internal/sheets"
)

type fonteFalsa struct {
	versao  string
	arquivo []byte
	err     error
	exports int
}

func (f *fonteFalsa) Versao(context.Context, string) (sheets.Info, error) {
	return sheets.Info{Versao: f.versao}, f.err
}
func (f *fonteFalsa) Exportar(context.Context, string) ([]byte, error) {
	f.exports++
	return f.arquivo, f.err
}

func planilha(t *testing.T, salario float64) []byte {
	f := excelize.NewFile()
	f.SetSheetName("Sheet1", "Fluxo 2026")
	a := "Fluxo 2026"
	f.SetCellValue(a, "A1", "Novembro")
	f.SetCellValue(a, "A2", "Salário")
	f.SetCellValue(a, "B2", salario)
	f.SetCellValue(a, "A3", "Mercado")
	f.SetCellValue(a, "B3", -300)
	f.SetCellValue(a, "A10", "TOTAL")
	f.SetCellValue(a, "B10", salario-300)
	b, err := f.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestExecutar(t *testing.T) {
	ctx := context.Background()
	conn, err := db.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := db.Migrate(ctx, conn); err != nil {
		t.Fatal(err)
	}
	fl := fluxo.New(conn)
	imp := importacao.New(conn, fl)
	fonte := &fonteFalsa{versao: "1", arquivo: planilha(t, 5000)}

	semCred := New(conn, imp, nil, "", 0)
	if _, err := semCred.Executar(ctx, true); !errors.Is(err, ErrSemCredenciais) {
		t.Fatalf("sem credenciais: %v", err)
	}
	s := New(conn, imp, fonte, "sinc@x", time.Minute)
	if _, err := s.Executar(ctx, true); !errors.Is(err, ErrSemPlanilha) {
		t.Fatalf("sem planilha: %v", err)
	}
	if _, err := s.Configurar(ctx, "link ruim", false); err == nil {
		t.Fatal("link inválido aceito")
	}
	if _, err := s.Configurar(ctx, "https://docs.google.com/spreadsheets/d/1COS7wVk1MTR8mO6e1uMHUmVlx2ywvMgbOBvmT4KbtC4/edit", true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Executar(ctx, true); !errors.Is(err, ErrSemEscolhas) {
		t.Fatalf("sem escolhas: %v", err)
	}
	// Primeira importação pelo assistente: salva as escolhas.
	e := importacao.Escolhas{Descricoes: []importacao.EscDescricao{{Chave: "movimentacao:mercado", Tipo: "ignorar"}}, Substituir: true, DataSaldos: "2026-11-01"}
	if _, err := imp.Importar(ctx, fonte.arquivo, importacao.Escolhas{Descricoes: e.Descricoes}); err != nil {
		t.Fatal(err)
	}
	if err := s.SalvarEscolhas(ctx, e); err != nil {
		t.Fatal(err)
	}

	r, err := s.Executar(ctx, false)
	if err != nil || !r.OK || r.SemMudanca || r.Lancamentos != 1 {
		t.Fatalf("1ª sincronização: %v %+v", err, r)
	}
	// Mesma versão: nada muda e não baixa de novo.
	r, err = s.Executar(ctx, false)
	if err != nil || !r.SemMudanca || fonte.exports != 1 {
		t.Fatalf("sem mudança: %v %+v exports %d", err, r, fonte.exports)
	}
	// Planilha alterada: o lançamento importado é substituído, o manual fica.
	if _, err := conn.Exec(`INSERT INTO lancamento(descricao, valor, data, competencia, origem) VALUES ('Manual', -100, '2026-11-05', '2026-11', 'manual')`); err != nil {
		t.Fatal(err)
	}
	fonte.versao, fonte.arquivo = "2", planilha(t, 6000)
	if r, err = s.Executar(ctx, false); err != nil || r.SemMudanca {
		t.Fatalf("2ª sincronização: %v %+v", err, r)
	}
	var sal, manual, mercado int
	conn.QueryRow(`SELECT valor FROM lancamento WHERE descricao = 'Salário'`).Scan(&sal)
	conn.QueryRow(`SELECT COUNT(1) FROM lancamento WHERE descricao = 'Manual'`).Scan(&manual)
	conn.QueryRow(`SELECT COUNT(1) FROM lancamento WHERE descricao = 'Mercado'`).Scan(&mercado)
	if sal != 600000 || manual != 1 || mercado != 0 {
		t.Fatalf("salário %d manual %d mercado %d", sal, manual, mercado)
	}
	// Histórico de importações: assistente + 2 sincronizações (a sem mudança não entra).
	hs, _ := imp.ListarHistorico(ctx, 0)
	if len(hs) != 3 || hs[0].Origem != "sheets" || !hs[0].Substituiu || hs[2].Origem != "arquivo" {
		t.Fatalf("histórico: %+v", hs)
	}
	// Falha do Google fica registrada.
	fonte.err = sheets.ErrSemAcesso
	if _, err := s.Executar(ctx, true); !errors.Is(err, sheets.ErrSemAcesso) {
		t.Fatalf("erro: %v", err)
	}
	u, _ := s.Ultima(ctx)
	if u == nil || u.OK || u.Erro == "" {
		t.Fatalf("última: %+v", u)
	}
	a, _ := s.UltimaAplicada(ctx)
	if a == nil {
		t.Fatal("deveria haver uma sincronização aplicada")
	}
	var n int
	conn.QueryRow(`SELECT COUNT(1) FROM sincronizacao WHERE sem_mudanca = 1`).Scan(&n)
	if n > 1 {
		t.Fatalf("execuções sem mudança acumulando: %d", n)
	}
}
