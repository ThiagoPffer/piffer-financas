package fluxo

import (
	"fmt"
	"io"

	"github.com/xuri/excelize/v2"
)

var nomesMes = [12]string{"Janeiro", "Fevereiro", "Março", "Abril", "Maio", "Junho", "Julho", "Agosto", "Setembro", "Outubro", "Novembro", "Dezembro"}

// ExportarXLSX escreve a grade anual numa planilha: uma linha por descrição,
// uma coluna por mês, com TOTAL, ACUMULADO NO ANO e o bloco VA/VR.
func ExportarXLSX(w io.Writer, a Ano) error {
	f := excelize.NewFile()
	defer f.Close()
	aba := fmt.Sprintf("Fluxo %d", a.Ano)
	if err := f.SetSheetName("Sheet1", aba); err != nil {
		return err
	}
	negrito, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}})
	moeda, _ := f.NewStyle(&excelize.Style{NumFmt: 4}) // #,##0.00
	moedaNeg, _ := f.NewStyle(&excelize.Style{NumFmt: 4, Font: &excelize.Font{Bold: true}})

	cel := func(col, lin int) string { c, _ := excelize.CoordinatesToCellName(col, lin); return c }
	lin := 1
	cab := func(titulo string) {
		f.SetCellValue(aba, cel(1, lin), titulo)
		for m := 0; m < 12; m++ {
			f.SetCellValue(aba, cel(m+2, lin), nomesMes[m])
		}
		f.SetCellValue(aba, cel(14, lin), "Ano")
		f.SetCellStyle(aba, cel(1, lin), cel(14, lin), negrito)
		lin++
	}
	linhas := func(ls []Linha) {
		for _, l := range ls {
			f.SetCellValue(aba, cel(1, lin), l.Descricao)
			for m, v := range l.Valores {
				if v != nil {
					f.SetCellValue(aba, cel(m+2, lin), float64(*v)/100)
				}
			}
			f.SetCellValue(aba, cel(14, lin), float64(l.Total)/100)
			f.SetCellStyle(aba, cel(2, lin), cel(14, lin), moeda)
			lin++
		}
	}
	totais := func(rot string, vs [12]int64, ano *int64) {
		f.SetCellValue(aba, cel(1, lin), rot)
		for m, v := range vs {
			f.SetCellValue(aba, cel(m+2, lin), float64(v)/100)
		}
		if ano != nil {
			f.SetCellValue(aba, cel(14, lin), float64(*ano)/100)
		}
		f.SetCellStyle(aba, cel(1, lin), cel(1, lin), negrito)
		f.SetCellStyle(aba, cel(2, lin), cel(14, lin), moedaNeg)
		lin++
	}

	cab("Movimentações financeiras")
	linhas(a.Movimentacao.Linhas)
	totais("TOTAL", a.Movimentacao.Totais, &a.Movimentacao.Total)
	totais("ACUMULADO NO ANO", a.Acumulado, nil)
	if len(a.Beneficio.Linhas) > 0 {
		lin++
		cab("VA/VR")
		linhas(a.Beneficio.Linhas)
		totais("GASTOS", a.BenefGastos, nil)
		totais("TOTAL", a.Beneficio.Totais, &a.Beneficio.Total)
		totais("SALDO", a.BenefSaldo, nil)
	}
	f.SetColWidth(aba, "A", "A", 34)
	f.SetColWidth(aba, "B", "N", 13)
	_, err := f.WriteTo(w)
	return err
}
