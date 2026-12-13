package fluxo

import (
	"context"
	"fmt"
	"sort"
	"strings"
)

// Resumo são os totais do mês fora do bloco de benefício.
type Resumo struct {
	Entradas     int64 `json:"entradas"`
	Saidas       int64 `json:"saidas"`
	Total        int64 `json:"total"`
	AcumuladoAno int64 `json:"acumulado_ano"`
}

// Beneficio é o bloco VA/VR: fica fora do TOTAL do mês.
type Beneficio struct {
	Lancamentos []Lancamento `json:"lancamentos"`
	Gastos      int64        `json:"gastos"` // soma dos negativos
	Total       int64        `json:"total"`
	Saldo       int64        `json:"saldo"` // acumulado de todos os meses até este
}

// Mes é a visão mensal.
type Mes struct {
	Competencia string       `json:"competencia"`
	Lancamentos []Lancamento `json:"lancamentos"`
	Resumo      Resumo       `json:"resumo"`
	Beneficio   Beneficio    `json:"beneficio"`
}

// Linha da grade anual: uma por descrição, um valor por mês (nil = sem lançamento).
type Linha struct {
	Descricao string     `json:"descricao"`
	Valores   [12]*int64 `json:"valores"`
	// Previstos marca os meses em que todos os lançamentos da célula são previstos.
	Previstos [12]bool `json:"previstos"`
	Total     int64    `json:"total"`
}

// BlocoAno agrupa linhas e totais por mês.
type BlocoAno struct {
	Linhas []Linha   `json:"linhas"`
	Totais [12]int64 `json:"totais"`
	Total  int64     `json:"total"`
}

// Ano é a visão anual (grade da planilha).
type Ano struct {
	Ano          int       `json:"ano"`
	Movimentacao BlocoAno  `json:"movimentacao"`
	Acumulado    [12]int64 `json:"acumulado"`
	Beneficio    BlocoAno  `json:"beneficio"`
	BenefGastos  [12]int64 `json:"beneficio_gastos"`
	BenefSaldo   [12]int64 `json:"beneficio_saldo"`
}

// VisaoMes monta o mês: lançamentos, TOTAL, ACUMULADO NO ANO e bloco de benefício.
func (s *Store) VisaoMes(ctx context.Context, ano, mes int) (Mes, error) {
	if mes < 1 || mes > 12 {
		return Mes{}, invalido("mês inválido: %d", mes)
	}
	a, todos, err := s.visaoAno(ctx, ano)
	if err != nil {
		return Mes{}, err
	}
	comp := fmt.Sprintf("%04d-%02d", ano, mes)
	m := Mes{Competencia: comp, Lancamentos: []Lancamento{}, Beneficio: Beneficio{Lancamentos: []Lancamento{}}}
	for _, l := range todos {
		if l.Competencia != comp {
			continue
		}
		if l.Beneficio {
			m.Beneficio.Lancamentos = append(m.Beneficio.Lancamentos, l)
			m.Beneficio.Total += l.Valor
			if l.Valor < 0 {
				m.Beneficio.Gastos += l.Valor
			}
			continue
		}
		m.Lancamentos = append(m.Lancamentos, l)
		if l.Valor > 0 {
			m.Resumo.Entradas += l.Valor
		} else {
			m.Resumo.Saidas += l.Valor
		}
	}
	m.Resumo.Total = m.Resumo.Entradas + m.Resumo.Saidas
	m.Resumo.AcumuladoAno = a.Acumulado[mes-1]
	m.Beneficio.Saldo = a.BenefSaldo[mes-1]
	return m, nil
}

// VisaoAno monta a grade do ano.
func (s *Store) VisaoAno(ctx context.Context, ano int) (Ano, error) {
	a, _, err := s.visaoAno(ctx, ano)
	return a, err
}

func (s *Store) visaoAno(ctx context.Context, ano int) (Ano, []Lancamento, error) {
	if ano < 2000 || ano > 2100 {
		return Ano{}, nil, invalido("ano inválido: %d", ano)
	}
	todos, err := s.doAno(ctx, ano)
	if err != nil {
		return Ano{}, nil, err
	}
	saldoAntes, err := s.saldoBeneficioAntes(ctx, ano)
	if err != nil {
		return Ano{}, nil, err
	}
	a := Ano{Ano: ano}
	var mov, ben []Lancamento
	for _, l := range todos {
		if l.Beneficio {
			ben = append(ben, l)
		} else {
			mov = append(mov, l)
		}
	}
	a.Movimentacao = bloco(mov)
	a.Beneficio = bloco(ben)
	var acc int64
	saldo := saldoAntes
	for i := 0; i < 12; i++ {
		acc += a.Movimentacao.Totais[i]
		a.Acumulado[i] = acc
		saldo += a.Beneficio.Totais[i]
		a.BenefSaldo[i] = saldo
	}
	for _, l := range ben {
		if l.Valor < 0 {
			a.BenefGastos[mes(l)] += l.Valor
		}
	}
	return a, todos, nil
}

func mes(l Lancamento) int {
	var m int
	fmt.Sscanf(l.Competencia[5:], "%d", &m)
	return m - 1
}

// bloco agrupa por descrição (sem diferenciar maiúsculas), mantendo a ordem da primeira aparição.
func bloco(ls []Lancamento) BlocoAno {
	b := BlocoAno{Linhas: []Linha{}}
	idx := map[string]int{}
	primeira := map[string]string{}
	for _, l := range ls {
		k := strings.ToLower(strings.TrimSpace(l.Descricao))
		i, ok := idx[k]
		if !ok {
			i = len(b.Linhas)
			idx[k] = i
			primeira[k] = l.Competencia + l.Data
			b.Linhas = append(b.Linhas, Linha{Descricao: l.Descricao})
		}
		m := mes(l)
		v := l.Valor
		if b.Linhas[i].Valores[m] != nil {
			v += *b.Linhas[i].Valores[m]
			b.Linhas[i].Previstos[m] = b.Linhas[i].Previstos[m] && l.Previsto
		} else {
			b.Linhas[i].Previstos[m] = l.Previsto
		}
		b.Linhas[i].Valores[m] = &v
		b.Linhas[i].Total += l.Valor
		b.Totais[m] += l.Valor
		b.Total += l.Valor
	}
	// Ordem estável: primeira aparição no ano (como as linhas da planilha).
	sort.SliceStable(b.Linhas, func(i, j int) bool {
		return primeira[strings.ToLower(strings.TrimSpace(b.Linhas[i].Descricao))] < primeira[strings.ToLower(strings.TrimSpace(b.Linhas[j].Descricao))]
	})
	return b
}
