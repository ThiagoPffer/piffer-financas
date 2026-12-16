package importacao

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/ThiagoPffer/piffer-financas/api/internal/cartoes"
)

// Blocos de origem de uma descrição.
const (
	BlocoMov       = "movimentacao"
	BlocoBeneficio = "beneficio"
	BlocoFatura    = "fatura"
	BlocoCartao    = "cartao"
)

// MinMesesRecorrencia é quantos meses seguidos, terminando no último mês da
// planilha, fazem uma descrição ser sugerida como recorrência.
const MinMesesRecorrencia = 3

var reParcela = regexp.MustCompile(`^(.*\S)\s+(\d{1,2})/(\d{1,2})$`)

// descricao agrupa as ocorrências de uma descrição num bloco (movimentação ou benefício).
type descricao struct {
	chave     string
	bloco     string
	texto     string
	meses     []string // competências com ocorrência, em ordem (pode repetir)
	valores   map[string]int64
	ocorr     int
	sequencia []string    // meses seguidos que terminam na última ocorrência
	dias      map[int]int // dia → ocorrências com data "(dd/mm)" na descrição
}

func chaveDesc(bloco, texto string) string { return bloco + ":" + chave(texto) }

// descricoes junta as linhas de movimentação e benefício por descrição.
func (p *Planilha) descricoes() []*descricao {
	idx := map[string]*descricao{}
	var ordem []*descricao
	add := func(bloco string, comp string, it Item) {
		k := chaveDesc(bloco, it.Descricao)
		d, ok := idx[k]
		if !ok {
			d = &descricao{chave: k, bloco: bloco, texto: it.Descricao, valores: map[string]int64{}, dias: map[int]int{}}
			idx[k] = d
			ordem = append(ordem, d)
		}
		d.ocorr++
		if len(it.Data) == 10 {
			if dia, err := strconv.Atoi(it.Data[8:]); err == nil {
				d.dias[dia]++
			}
		}
		if _, ja := d.valores[comp]; !ja {
			d.meses = append(d.meses, comp)
			d.valores[comp] = it.Valor
		}
	}
	for _, m := range p.Meses {
		for _, it := range m.Beneficio {
			add(BlocoBeneficio, m.Competencia, it)
		}
		for _, it := range m.Movimentacao {
			add(BlocoMov, m.Competencia, it)
		}
	}
	for _, d := range ordem {
		// sequência de meses consecutivos terminando na última ocorrência
		seq := []string{d.meses[len(d.meses)-1]}
		for i := len(d.meses) - 2; i >= 0; i-- {
			if cartoes.SomarMeses(d.meses[i], 1) != seq[0] {
				break
			}
			seq = append([]string{d.meses[i]}, seq...)
		}
		d.sequencia = seq
	}
	return ordem
}

// ultimoMes é a última competência com algum lançamento.
func (p *Planilha) ultimoMes() string {
	u := ""
	for _, m := range p.Meses {
		if len(m.Movimentacao) > 0 || len(m.Beneficio) > 0 || len(m.Faturas) > 0 {
			u = m.Competencia
		}
	}
	return u
}

func (p *Planilha) primeiroMes() string {
	for _, m := range p.Meses {
		if len(m.Movimentacao) > 0 || len(m.Beneficio) > 0 || len(m.Faturas) > 0 {
			return m.Competencia
		}
	}
	return ""
}

// sugerida diz se a descrição parece recorrência: aparece nos últimos meses seguidos.
func (d *descricao) sugerida(ultimo string) bool {
	return len(d.sequencia) >= MinMesesRecorrencia && d.sequencia[len(d.sequencia)-1] == ultimo
}

func (d *descricao) variavel() bool {
	v := d.valores[d.sequencia[0]]
	for _, m := range d.sequencia {
		if d.valores[m] != v {
			return true
		}
	}
	return false
}

// diaPlanilha é o dia mais frequente nas datas "(dd/mm)" da descrição (0 se nenhuma tem data).
// Empate: o menor dia.
func (d *descricao) diaPlanilha() int {
	melhor, n := 0, 0
	for dia, c := range d.dias {
		if c > n || (c == n && dia < melhor) {
			melhor, n = dia, c
		}
	}
	return melhor
}

func (d *descricao) ultimoValor() int64 { return d.valores[d.meses[len(d.meses)-1]] }

// compra agrupa as parcelas de uma compra no cartão.
type compra struct {
	cartao    string // chave do cartão
	descricao string
	parcelas  int
	primeira  string
	valores   map[int]int64 // n → valor observado
	data      string        // data da descrição "(dd/mm)", se houver
}

func (c *compra) chaveDesc() string {
	return BlocoCartao + ":" + chave(c.cartao) + ":" + chave(c.descricao)
}

// compras junta itens de fatura em compras: "Base n/N" vira uma compra de N parcelas;
// o resto é compra à vista.
func (p *Planilha) compras() ([]*compra, []string) {
	// O título do bloco pode trazer um nome diferente da linha do fluxo
	// ("Fatura itaú - detalhamento" × "Fatura Itaú GPA"): vale o da linha.
	apelido := map[string]string{}
	for _, m := range p.Meses {
		for _, fa := range m.Faturas {
			if fa.Linha != "" {
				apelido[chave(fa.Cabecalho)] = fa.Cartao
			}
		}
	}
	idx := map[string]*compra{}
	var out []*compra
	var nomes []string
	vistos := map[string]bool{}
	for _, m := range p.Meses {
		for _, fa := range m.Faturas {
			if len(fa.Itens) == 0 {
				continue
			}
			if n, ok := apelido[chave(fa.Cabecalho)]; ok && fa.Linha == "" {
				fa.Cartao = n
			}
			kc := chave(fa.Cartao)
			if !vistos[kc] {
				vistos[kc] = true
				nomes = append(nomes, fa.Cartao)
			}
			for _, it := range fa.Itens {
				if x := reParcela.FindStringSubmatch(it.Descricao); x != nil {
					n, _ := strconv.Atoi(x[2])
					tot, _ := strconv.Atoi(x[3])
					if tot >= 2 && tot <= 72 && n >= 1 && n <= tot {
						primeira := cartoes.SomarMeses(m.Competencia, -(n - 1))
						k := fmt.Sprintf("%s|%s|%d|%s", kc, chave(x[1]), tot, primeira)
						c, ok := idx[k]
						if !ok {
							c = &compra{cartao: kc, descricao: x[1], parcelas: tot, primeira: primeira, valores: map[int]int64{}}
							idx[k] = c
							out = append(out, c)
						}
						if _, dup := c.valores[n]; !dup {
							c.valores[n] = it.Valor
							continue
						}
						// mesma parcela duas vezes no mês: trata como outra compra
					}
				}
				out = append(out, &compra{cartao: kc, descricao: it.Descricao, parcelas: 1, primeira: m.Competencia,
					valores: map[int]int64{1: it.Valor}, data: it.Data})
			}
		}
	}
	return out, nomes
}

// parcelasFinais devolve as parcelas a gravar: os valores observados e, fora do
// período da planilha, o valor mais comum (para prever as parcelas futuras).
func (c *compra) parcelasFinais(de, ate string) []cartoes.Parcela {
	freq := map[int64]int{}
	var comum int64
	for _, v := range c.valores {
		freq[v]++
		if freq[v] > freq[comum] || (freq[v] == freq[comum] && v < comum) {
			comum = v
		}
	}
	var out []cartoes.Parcela
	for n := 1; n <= c.parcelas; n++ {
		fat := cartoes.SomarMeses(c.primeira, n-1)
		if v, ok := c.valores[n]; ok {
			out = append(out, cartoes.Parcela{N: n, Valor: v, Fatura: fat})
		} else if fat < de || fat > ate {
			out = append(out, cartoes.Parcela{N: n, Valor: comum, Fatura: fat})
		}
	}
	return out
}

// grupoTipo sugere o tipo da conta pela seção da aba Saldos e pelo nome.
func grupoTipo(c ContaPlanilha) (tipo, moeda string) {
	switch c.Grupo {
	case "nao_liquido":
		return "nao_liquido", "BRL"
	case "dolar":
		return "corrente", "USD"
	}
	k := chave(c.Nome)
	for _, p := range []string{"cdb", "rdc", "lci", "lca", "tesouro", "poupanca", "invest", "fundo", "acoes", "previd", "cri", "cra", "debenture"} {
		for _, w := range strings.Fields(k) {
			if strings.HasPrefix(w, p) {
				return "investimento", "BRL"
			}
		}
	}
	return "corrente", "BRL"
}
