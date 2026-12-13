// Package cartoes mantém cartões, compras parceladas e faturas.
package cartoes

import "time"

// diaNoMes limita o dia ao último dia do mês (ex.: fechamento 31 em fevereiro).
func diaNoMes(ano int, mes time.Month, dia int) time.Time {
	ultimo := time.Date(ano, mes+1, 0, 0, 0, 0, 0, time.UTC).Day()
	if dia > ultimo {
		dia = ultimo
	}
	return time.Date(ano, mes, dia, 0, 0, 0, 0, time.UTC)
}

// Fatura identifica uma fatura pelo mês de vencimento (AAAA-MM), que é a
// competência em que o total entra no fluxo.
type Fatura struct {
	Competencia string    `json:"competencia"`
	Inicio      time.Time `json:"periodo_inicio"`
	Fechamento  time.Time `json:"periodo_fim"`
	Vencimento  time.Time `json:"vencimento"`
}

// vencimentoAposFechamento indica se o vencimento cai no mês seguinte ao fechamento.
func vencimentoMesSeguinte(fech, venc int) bool { return venc <= fech }

// FaturaDaCompra devolve a competência da fatura em que cai uma compra feita na data:
// até o dia de fechamento (inclusive) entra na fatura que fecha naquele mês; depois, na seguinte.
func FaturaDaCompra(data time.Time, fech, venc int) string {
	f := diaNoMes(data.Year(), data.Month(), fech)
	if data.After(f) {
		f = diaNoMes(data.Year(), data.Month()+1, fech)
	}
	if vencimentoMesSeguinte(fech, venc) {
		f = time.Date(f.Year(), f.Month()+1, 1, 0, 0, 0, 0, time.UTC)
	}
	return f.Format("2006-01")
}

// PeriodoDaFatura calcula fechamento, início do período e vencimento de uma competência.
func PeriodoDaFatura(competencia string, fech, venc int) (Fatura, error) {
	c, err := time.Parse("2006-01", competencia)
	if err != nil {
		return Fatura{}, err
	}
	vencimento := diaNoMes(c.Year(), c.Month(), venc)
	mesFech := c.Month()
	if vencimentoMesSeguinte(fech, venc) {
		mesFech--
	}
	fechamento := diaNoMes(c.Year(), mesFech, fech)
	anterior := diaNoMes(c.Year(), mesFech-1, fech)
	return Fatura{Competencia: competencia, Inicio: anterior.AddDate(0, 0, 1), Fechamento: fechamento, Vencimento: vencimento}, nil
}

// SomarMeses soma n meses a uma competência AAAA-MM.
func SomarMeses(competencia string, n int) string {
	c, _ := time.Parse("2006-01", competencia)
	return c.AddDate(0, n, 0).Format("2006-01")
}

// Parcela gerada de uma compra.
type Parcela struct {
	N      int    `json:"n"`
	Valor  int64  `json:"valor"`
	Fatura string `json:"fatura"`
}

// Parcelar divide o total em n parcelas iguais; os centavos do arredondamento
// vão para a 1ª parcela. A parcela k cai na fatura primeira + (k-1) meses.
func Parcelar(total int64, n int, primeira string) []Parcela {
	base := total / int64(n)
	resto := total - base*int64(n)
	out := make([]Parcela, n)
	for i := range out {
		out[i] = Parcela{N: i + 1, Valor: base, Fatura: SomarMeses(primeira, i)}
	}
	out[0].Valor += resto
	return out
}
