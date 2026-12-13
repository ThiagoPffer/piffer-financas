package fluxo

import (
	"context"
	"testing"
	"time"
)

func lancsRec(t *testing.T, s *Store, id int64) map[string]Lancamento {
	t.Helper()
	rows, err := s.DB.Query(selectLanc+` WHERE l.recorrencia_id = ?`, id)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]Lancamento{}
	for rows.Next() {
		l, err := s.scan(rows)
		if err != nil {
			t.Fatal(err)
		}
		out[l.Competencia] = l
	}
	return out
}

func TestRecorrencias(t *testing.T) {
	ctx := context.Background()
	s, inter, _ := novo(t)
	s.Now = func() time.Time { return time.Date(2027, 1, 15, 12, 0, 0, 0, time.UTC) }

	r, err := s.CriarRecorrencia(ctx, DadosRecorrencia{Descricao: "Salário", Valor: 692400, ContaID: &inter, Dia: 5, Inicio: "2026-11"})
	if err != nil {
		t.Fatal(err)
	}
	ls := lancsRec(t, s, r.ID)
	// 2026-11 até o horizonte (dez do ano seguinte = 2028-12): 26 meses.
	if len(ls) != 26 || ls["2026-11"].Data != "2026-11-05" || ls["2028-12"].Valor != 692400 || ls["2027-01"].Origem != "recorrencia" {
		t.Fatalf("gerados = %d, %+v", len(ls), ls["2026-11"])
	}
	if ls["2027-01"].Previsto || !ls["2027-02"].Previsto {
		t.Fatal("previsto deveria valer só para data futura")
	}

	// Ajuste à mão em fevereiro; depois mudança a partir de fevereiro.
	fev := ls["2027-02"]
	if _, err := s.Alterar(ctx, fev.ID, Dados{Descricao: "Salário", Valor: 650000, Data: "2027-02-05", ContaID: &inter}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AlterarRecorrencia(ctx, r.ID, DadosRecorrencia{Descricao: "Salário", Valor: 700000, ContaID: &inter, Dia: 6, APartirDe: "2026-12"}); err == nil {
		t.Fatal("mudança no passado deveria falhar")
	}
	if _, err := s.AlterarRecorrencia(ctx, r.ID, DadosRecorrencia{Descricao: "Salário", Valor: 700000, ContaID: &inter, Dia: 31, APartirDe: "2027-02"}); err != nil {
		t.Fatal(err)
	}
	ls = lancsRec(t, s, r.ID)
	if ls["2027-01"].Valor != 692400 || ls["2027-02"].Valor != 650000 || !ls["2027-02"].Ajustado || ls["2027-03"].Valor != 700000 {
		t.Fatalf("depois da mudança: jan %d fev %d mar %d", ls["2027-01"].Valor, ls["2027-02"].Valor, ls["2027-03"].Valor)
	}
	if ls["2027-04"].Data != "2027-04-30" || ls["2027-03"].Data != "2027-03-31" {
		t.Fatalf("dia 31 deveria limitar ao fim do mês: %s", ls["2027-04"].Data)
	}

	// Mudança agendada aparece como próxima.
	x, err := s.AlterarRecorrencia(ctx, r.ID, DadosRecorrencia{Descricao: "Salário", Valor: 750000, ContaID: &inter, Dia: 5, APartirDe: "2027-05"})
	if err != nil {
		t.Fatal(err)
	}
	if x.Valor != 692400 || x.ProximaMudanca == nil || x.ProximaMudanca.APartirDe != "2027-02" {
		t.Fatalf("vigente/agendada: %+v %+v", x, x.ProximaMudanca)
	}

	// Excluir um mês: não volta na sincronização.
	if err := s.Excluir(ctx, ls["2027-04"].ID); err != nil {
		t.Fatal(err)
	}
	if err := s.Sincronizar(ctx); err != nil {
		t.Fatal(err)
	}
	if _, ok := lancsRec(t, s, r.ID)["2027-04"]; ok {
		t.Fatal("mês excluído voltou")
	}

	// Pausar remove previstos não ajustados; reativar volta a gerar (menos o mês excluído).
	if x, err = s.PausarRecorrencia(ctx, r.ID); err != nil || x.Situacao != "pausada" {
		t.Fatalf("pausar: %v %+v", err, x)
	}
	ls = lancsRec(t, s, r.ID)
	if len(ls) != 4 { // 2026-11, 2026-12, 2027-01 e fevereiro ajustado
		t.Fatalf("depois de pausar: %d", len(ls))
	}
	if x, err = s.ReativarRecorrencia(ctx, r.ID); err != nil || x.Situacao != "ativa" {
		t.Fatalf("reativar: %v %+v", err, x)
	}
	ls = lancsRec(t, s, r.ID)
	if _, ok := ls["2027-04"]; ok || ls["2027-05"].Valor != 750000 || ls["2027-03"].Valor != 700000 {
		t.Fatalf("reativada: abr presente=%v mai %d", ok, ls["2027-05"].Valor)
	}

	// Encerrar em junho remove o que vem depois.
	if x, err = s.EncerrarRecorrencia(ctx, r.ID, "2027-06"); err != nil {
		t.Fatal(err)
	}
	ls = lancsRec(t, s, r.ID)
	if _, ok := ls["2027-07"]; ok || ls["2027-06"].ID == 0 {
		t.Fatal("encerrar deveria manter até junho")
	}
	if x.Situacao != "ativa" || *x.Fim != "2027-06" {
		t.Fatalf("situação %s", x.Situacao)
	}

	// Grade: meses previstos marcados.
	a, err := s.VisaoAno(ctx, 2027)
	if err != nil {
		t.Fatal(err)
	}
	ln := a.Movimentacao.Linhas[0]
	if ln.Previstos[0] || ln.Previstos[1] || !ln.Previstos[2] {
		t.Fatalf("previstos = %v", ln.Previstos)
	}

	// Próximas a partir de hoje.
	px, err := s.Proximas(ctx, 2)
	if err != nil || len(px) != 2 || px[0].Data != "2027-02-05" {
		t.Fatalf("próximas: %v %+v", err, px)
	}

	// Excluir a recorrência mantém o passado e o ajustado, sem vínculo.
	if err := s.ExcluirRecorrencia(ctx, r.ID); err != nil {
		t.Fatal(err)
	}
	var n int
	s.DB.QueryRow(`SELECT COUNT(1) FROM lancamento WHERE origem = 'recorrencia' AND recorrencia_id IS NULL`).Scan(&n)
	if n != 4 {
		t.Fatalf("restaram %d", n)
	}
}

func TestRecorrenciaBeneficioEEncerrada(t *testing.T) {
	ctx := context.Background()
	s, _, alelo := novo(t)
	s.Now = func() time.Time { return time.Date(2027, 1, 15, 12, 0, 0, 0, time.UTC) }
	fim := "2027-03"
	if _, err := s.CriarRecorrencia(ctx, DadosRecorrencia{Descricao: "Recarga Alelo", Valor: 300000, ContaID: &alelo, Dia: 1, Inicio: "2027-01", Fim: &fim}); err != nil {
		t.Fatal(err)
	}
	m, err := s.VisaoMes(ctx, 2027, 3)
	if err != nil {
		t.Fatal(err)
	}
	if m.Resumo.Total != 0 || m.Beneficio.Saldo != 900000 {
		t.Fatalf("benefício: total %d saldo %d", m.Resumo.Total, m.Beneficio.Saldo)
	}
	s.Now = func() time.Time { return time.Date(2027, 5, 1, 12, 0, 0, 0, time.UTC) }
	rs, err := s.ListarRecorrencias(ctx)
	if err != nil || len(rs) != 1 || rs[0].Situacao != "encerrada" || !rs[0].Beneficio {
		t.Fatalf("lista: %v %+v", err, rs)
	}
	if _, err := s.CriarRecorrencia(ctx, DadosRecorrencia{Descricao: "X", Valor: -1, Dia: 0, Inicio: "2027-01"}); err == nil {
		t.Fatal("dia 0 deveria falhar")
	}
}
