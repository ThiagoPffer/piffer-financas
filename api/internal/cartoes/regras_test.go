package cartoes

import (
	"testing"
	"time"
)

func d(s string) time.Time { t, _ := time.Parse(time.DateOnly, s); return t }

func TestFaturaDaCompra(t *testing.T) {
	casos := []struct {
		data       string
		fech, venc int
		want       string
	}{
		{"2026-12-10", 3, 10, "2027-01"}, // Cresol: após o fechamento de dezembro -> fatura que vence em janeiro
		{"2026-12-03", 3, 10, "2026-12"}, // no dia do fechamento ainda entra
		{"2026-12-04", 3, 10, "2027-01"},
		{"2026-12-08", 8, 15, "2026-12"}, // Itaú: fecha 08 vence 15
		{"2026-12-09", 8, 15, "2027-01"},
		{"2026-12-20", 25, 5, "2027-01"}, // fecha 25, vence 5 do mês seguinte
		{"2026-12-26", 25, 5, "2027-02"},
		{"2027-02-28", 31, 10, "2027-03"}, // fechamento 31 vira 28 em fevereiro
		{"2027-01-31", 31, 10, "2027-02"},
	}
	for _, c := range casos {
		if got := FaturaDaCompra(d(c.data), c.fech, c.venc); got != c.want {
			t.Errorf("%s fecha %d vence %d: %s, quero %s", c.data, c.fech, c.venc, got, c.want)
		}
	}
}

func TestPeriodo(t *testing.T) {
	f, _ := PeriodoDaFatura("2027-01", 3, 10)
	if f.Inicio.Format(time.DateOnly) != "2026-12-04" || f.Fechamento.Format(time.DateOnly) != "2027-01-03" || f.Vencimento.Format(time.DateOnly) != "2027-01-10" {
		t.Fatalf("%+v", f)
	}
	f, _ = PeriodoDaFatura("2027-01", 25, 5)
	if f.Inicio.Format(time.DateOnly) != "2026-11-26" || f.Fechamento.Format(time.DateOnly) != "2026-12-25" || f.Vencimento.Format(time.DateOnly) != "2027-01-05" {
		t.Fatalf("%+v", f)
	}
}

func TestParcelar(t *testing.T) {
	p := Parcelar(-100000, 3, "2027-01")
	if p[0].Valor != -33334 || p[1].Valor != -33333 || p[2].Valor != -33333 || p[2].Fatura != "2027-03" {
		t.Fatalf("%+v", p)
	}
	p = Parcelar(-375000, 10, "2027-01")
	var s int64
	for _, x := range p {
		s += x.Valor
	}
	if s != -375000 || p[9].Fatura != "2027-10" {
		t.Fatalf("soma %d %+v", s, p)
	}
}
