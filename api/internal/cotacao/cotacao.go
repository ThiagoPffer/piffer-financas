// Package cotacao obtém a PTAX de venda do dólar no Banco Central e guarda em cache.
package cotacao

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"sync"
	"time"
)

// URLPadrao é o serviço OData de PTAX do BCB.
const URLPadrao = "https://olinda.bcb.gov.br/olinda/servico/PTAX/versao/v1/odata"

// Cotacao de uma moeda em reais, com 4 casas (ValorE4 = valor × 10⁴).
type Cotacao struct {
	Moeda   string `json:"moeda"`
	Data    string `json:"data"`
	ValorE4 int64  `json:"valor_e4"`
	Fonte   string `json:"fonte"`
}

// ErrSemCotacao indica que não há cotação nem no cache nem no BCB.
var ErrSemCotacao = errors.New("sem cotação disponível")

// Service busca a PTAX no BCB no máximo uma vez a cada Intervalo e cai para o cache.
type Service struct {
	DB        *sql.DB
	BaseURL   string
	HTTP      *http.Client
	Intervalo time.Duration
	Now       func() time.Time

	mu          sync.Mutex
	ultimaBusca time.Time
}

// New cria o serviço com os padrões.
func New(db *sql.DB) *Service {
	return &Service{DB: db, BaseURL: URLPadrao, HTTP: &http.Client{Timeout: 10 * time.Second}, Intervalo: time.Hour, Now: time.Now}
}

// USD devolve a PTAX mais recente: atualiza pelo BCB se o cache não for de hoje.
// Sem cotação do dia (fim de semana, feriado, BCB fora), usa a última disponível.
func (s *Service) USD(ctx context.Context) (Cotacao, error) {
	hoje := s.Now().In(brt).Format(time.DateOnly)
	c, err := s.ultima(ctx, "USD")
	if err == nil && c.Data == hoje {
		return c, nil
	}
	s.mu.Lock()
	buscar := s.Now().Sub(s.ultimaBusca) >= s.Intervalo
	if buscar {
		s.ultimaBusca = s.Now()
	}
	s.mu.Unlock()
	if buscar {
		if novas, ferr := s.buscar(ctx); ferr == nil {
			for _, n := range novas {
				_, _ = s.DB.ExecContext(ctx, `INSERT INTO cotacao(moeda, data, valor_e4, fonte) VALUES ('USD', ?, ?, 'PTAX/BCB')
					ON CONFLICT(moeda, data) DO UPDATE SET valor_e4 = excluded.valor_e4`, n.Data, n.ValorE4)
			}
			return s.ultima(ctx, "USD")
		}
	}
	if errors.Is(err, sql.ErrNoRows) {
		return Cotacao{}, ErrSemCotacao
	}
	return c, err
}

// Em devolve a última cotação com data <= data informada (para valores históricos).
func (s *Service) Em(ctx context.Context, moeda, data string) (Cotacao, error) {
	var c Cotacao
	err := s.DB.QueryRowContext(ctx, `SELECT moeda, data, valor_e4, fonte FROM cotacao WHERE moeda = ? AND data <= ? ORDER BY data DESC LIMIT 1`,
		moeda, data).Scan(&c.Moeda, &c.Data, &c.ValorE4, &c.Fonte)
	if errors.Is(err, sql.ErrNoRows) {
		return c, ErrSemCotacao
	}
	return c, err
}

func (s *Service) ultima(ctx context.Context, moeda string) (Cotacao, error) {
	var c Cotacao
	err := s.DB.QueryRowContext(ctx, `SELECT moeda, data, valor_e4, fonte FROM cotacao WHERE moeda = ? ORDER BY data DESC LIMIT 1`, moeda).
		Scan(&c.Moeda, &c.Data, &c.ValorE4, &c.Fonte)
	return c, err
}

var brt = time.FixedZone("BRT", -3*3600)

// buscar consulta os últimos 10 dias e devolve a PTAX de venda de fechamento de cada dia.
func (s *Service) buscar(ctx context.Context) ([]Cotacao, error) {
	fim := s.Now().In(brt)
	ini := fim.AddDate(0, 0, -10)
	q := url.Values{}
	q.Set("@dataInicial", "'"+ini.Format("01-02-2006")+"'")
	q.Set("@dataFinalCotacao", "'"+fim.Format("01-02-2006")+"'")
	q.Set("$format", "json")
	u := s.BaseURL + "/CotacaoDolarPeriodo(dataInicial=@dataInicial,dataFinalCotacao=@dataFinalCotacao)?" + q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	res, err := s.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("BCB respondeu %s", res.Status)
	}
	var body struct {
		Value []struct {
			CotacaoVenda    float64 `json:"cotacaoVenda"`
			DataHoraCotacao string  `json:"dataHoraCotacao"`
		} `json:"value"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		return nil, err
	}
	// Um valor por dia: o último boletim do dia (fechamento) prevalece.
	porDia := map[string]int64{}
	var ordem []string
	for _, v := range body.Value {
		if len(v.DataHoraCotacao) < 10 || v.CotacaoVenda <= 0 {
			continue
		}
		d := v.DataHoraCotacao[:10]
		if _, ok := porDia[d]; !ok {
			ordem = append(ordem, d)
		}
		porDia[d] = int64(math.Round(v.CotacaoVenda * 10000))
	}
	out := make([]Cotacao, 0, len(ordem))
	for _, d := range ordem {
		out = append(out, Cotacao{Moeda: "USD", Data: d, ValorE4: porDia[d], Fonte: "PTAX/BCB"})
	}
	return out, nil
}

// Converter aplica a cotação a centavos da moeda estrangeira, arredondando.
func Converter(centavos, valorE4 int64) int64 {
	return int64(math.Round(float64(centavos) * float64(valorE4) / 10000))
}
