// Package sincronizacao reaplica a importação a partir da planilha do Google Sheets,
// periodicamente, com as escolhas feitas no assistente de importação.
//
// Nesta etapa a planilha é a fonte: lançamentos, compras e recorrências importados
// são substituídos a cada mudança nela; o que foi lançado à mão no sistema fica.
package sincronizacao

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/ThiagoPffer/piffer-financas/api/internal/importacao"
	"github.com/ThiagoPffer/piffer-financas/api/internal/sheets"
)

// Fonte é de onde vem a planilha (o Google Drive, ou um dublê nos testes).
type Fonte interface {
	Versao(ctx context.Context, id string) (sheets.Info, error)
	Exportar(ctx context.Context, id string) ([]byte, error)
}

var (
	// ErrSemCredenciais: FIN_GOOGLE_CREDENCIAIS não configurado.
	ErrSemCredenciais = errors.New("sincronização indisponível: credenciais do Google não configuradas no servidor (FIN_GOOGLE_CREDENCIAIS)")
	// ErrSemPlanilha: nenhuma planilha escolhida.
	ErrSemPlanilha = errors.New("nenhuma planilha configurada para sincronizar")
	// ErrSemEscolhas: a planilha nunca passou pelo assistente de importação.
	ErrSemEscolhas = errors.New("faça a primeira importação pelo assistente: a sincronização reaproveita as escolhas de lá")
	// ErrEmAndamento: já há uma sincronização rodando.
	ErrEmAndamento = errors.New("já existe uma sincronização em andamento")
)

// Config é o que o usuário escolhe.
type Config struct {
	PlanilhaID string `json:"planilha_id"`
	Ativa      bool   `json:"ativa"`
	TemEscolha bool   `json:"escolhas_salvas"`
	Versao     string `json:"versao"`
}

// Registro é uma execução.
type Registro struct {
	Inicio       time.Time `json:"inicio"`
	Fim          time.Time `json:"fim"`
	OK           bool      `json:"ok"`
	SemMudanca   bool      `json:"sem_mudanca"`
	Versao       string    `json:"versao"`
	Lancamentos  int       `json:"lancamentos"`
	Compras      int       `json:"compras"`
	Divergencias int       `json:"divergencias"`
	Erro         string    `json:"erro,omitempty"`
}

// Servico executa e agenda a sincronização.
type Servico struct {
	DB        *sql.DB
	Import    *importacao.Store
	Fonte     Fonte // nil = sem credenciais
	Email     string
	Intervalo time.Duration
	Now       func() time.Time
	rodando   sync.Mutex
}

// New cria o serviço; fonte nil deixa a sincronização indisponível.
func New(db *sql.DB, imp *importacao.Store, fonte Fonte, email string, intervalo time.Duration) *Servico {
	if intervalo < time.Minute {
		intervalo = 15 * time.Minute
	}
	return &Servico{DB: db, Import: imp, Fonte: fonte, Email: email, Intervalo: intervalo, Now: time.Now}
}

// Disponivel diz se há credenciais.
func (s *Servico) Disponivel() bool { return s != nil && s.Fonte != nil }

// Config lê a configuração atual.
func (s *Servico) Config(ctx context.Context) (Config, error) {
	var c Config
	var esc sql.NullString
	err := s.DB.QueryRowContext(ctx, `SELECT planilha_id, ativa, escolhas, versao FROM sincronizacao_config WHERE id = 1`).
		Scan(&c.PlanilhaID, &c.Ativa, &esc, &c.Versao)
	c.TemEscolha = esc.Valid && esc.String != ""
	return c, err
}

// Configurar define a planilha (link ou id) e se a sincronização automática está ligada.
func (s *Servico) Configurar(ctx context.Context, planilha string, ativa bool) (Config, error) {
	id := ""
	if planilha != "" {
		var ok bool
		if id, ok = sheets.ExtrairID(planilha); !ok {
			return Config{}, &importacao.ErrValidacao{Msg: "link ou id da planilha do Google Sheets inválido"}
		}
	}
	if ativa && id == "" {
		return Config{}, &importacao.ErrValidacao{Msg: "informe a planilha antes de ligar a sincronização"}
	}
	atual, err := s.Config(ctx)
	if err != nil {
		return Config{}, err
	}
	versao := atual.Versao
	if id != atual.PlanilhaID {
		versao = "" // outra planilha: a próxima execução aplica tudo
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE sincronizacao_config SET planilha_id = ?, ativa = ?, versao = ? WHERE id = 1`, id, ativa, versao); err != nil {
		return Config{}, err
	}
	return s.Config(ctx)
}

// SalvarEscolhas guarda as escolhas do assistente (chamado após cada importação manual).
func (s *Servico) SalvarEscolhas(ctx context.Context, e importacao.Escolhas) error {
	e.Substituir = false
	e.DataSaldos = "" // na sincronização, o saldo atual entra na data do dia
	b, err := json.Marshal(e)
	if err != nil {
		return err
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE sincronizacao_config SET escolhas = ?, versao = '' WHERE id = 1`, string(b))
	return err
}

// Executar baixa a planilha e reaplica a importação. Sem forcar, não faz nada se a
// versão da planilha não mudou desde a última sincronização.
func (s *Servico) Executar(ctx context.Context, forcar bool) (Registro, error) {
	if !s.Disponivel() {
		return Registro{}, ErrSemCredenciais
	}
	if !s.rodando.TryLock() {
		return Registro{}, ErrEmAndamento
	}
	defer s.rodando.Unlock()
	cfg, err := s.Config(ctx)
	if err != nil {
		return Registro{}, err
	}
	if cfg.PlanilhaID == "" {
		return Registro{}, ErrSemPlanilha
	}
	var esc sql.NullString
	if err := s.DB.QueryRowContext(ctx, `SELECT escolhas FROM sincronizacao_config WHERE id = 1`).Scan(&esc); err != nil {
		return Registro{}, err
	}
	if !esc.Valid || esc.String == "" {
		return Registro{}, ErrSemEscolhas
	}
	var e importacao.Escolhas
	if err := json.Unmarshal([]byte(esc.String), &e); err != nil {
		return Registro{}, err
	}

	r := Registro{Inicio: s.Now().UTC()}
	falhou := func(err error) (Registro, error) {
		r.Erro = err.Error()
		r.Fim = s.Now().UTC()
		if gerr := s.gravar(ctx, r); gerr != nil {
			return r, gerr
		}
		return r, err
	}
	info, err := s.Fonte.Versao(ctx, cfg.PlanilhaID)
	if err != nil {
		return falhou(err)
	}
	r.Versao = info.Versao
	if !forcar && info.Versao != "" && info.Versao == cfg.Versao {
		r.OK, r.SemMudanca, r.Fim = true, true, s.Now().UTC()
		return r, s.gravar(ctx, r)
	}
	dados, err := s.Fonte.Exportar(ctx, cfg.PlanilhaID)
	if err != nil {
		return falhou(err)
	}
	e.Substituir, e.Origem, e.Arquivo = true, "sheets", info.Nome
	res, err := s.Import.Importar(ctx, dados, e)
	if err != nil {
		return falhou(err)
	}
	r.OK, r.Fim = true, s.Now().UTC()
	r.Lancamentos, r.Compras, r.Divergencias = res.Lancamentos, res.Compras, len(res.Divergencias)
	if _, err := s.DB.ExecContext(ctx, `UPDATE sincronizacao_config SET versao = ? WHERE id = 1`, info.Versao); err != nil {
		return r, err
	}
	return r, s.gravar(ctx, r)
}

func (s *Servico) gravar(ctx context.Context, r Registro) error {
	// Execuções sem mudança não precisam de histórico: só a mais recente fica.
	if r.SemMudanca {
		if _, err := s.DB.ExecContext(ctx, `DELETE FROM sincronizacao WHERE sem_mudanca = 1`); err != nil {
			return err
		}
	}
	var erro any
	if r.Erro != "" {
		erro = r.Erro
	}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO sincronizacao(inicio, fim, ok, sem_mudanca, versao, lancamentos, compras, divergencias, erro)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, r.Inicio.Format(time.RFC3339), r.Fim.Format(time.RFC3339), r.OK, r.SemMudanca, r.Versao,
		r.Lancamentos, r.Compras, r.Divergencias, erro)
	return err
}

// Ultima devolve a execução mais recente (nil se nunca rodou).
func (s *Servico) Ultima(ctx context.Context) (*Registro, error) {
	var r Registro
	var ini, fim string
	var erro sql.NullString
	err := s.DB.QueryRowContext(ctx, `SELECT inicio, fim, ok, sem_mudanca, versao, lancamentos, compras, divergencias, erro
		FROM sincronizacao ORDER BY id DESC LIMIT 1`).Scan(&ini, &fim, &r.OK, &r.SemMudanca, &r.Versao, &r.Lancamentos, &r.Compras, &r.Divergencias, &erro)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	r.Inicio, _ = time.Parse(time.RFC3339, ini)
	r.Fim, _ = time.Parse(time.RFC3339, fim)
	r.Erro = erro.String
	return &r, nil
}

// UltimaAplicada é a última execução que trouxe mudanças (ou falhou).
func (s *Servico) UltimaAplicada(ctx context.Context) (*Registro, error) {
	var ini string
	err := s.DB.QueryRowContext(ctx, `SELECT inicio FROM sincronizacao WHERE sem_mudanca = 0 AND ok = 1 ORDER BY id DESC LIMIT 1`).Scan(&ini)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	t, _ := time.Parse(time.RFC3339, ini)
	return &Registro{Inicio: t}, nil
}

// Agendar roda a sincronização a cada Intervalo enquanto estiver ativa.
func (s *Servico) Agendar(ctx context.Context, log *slog.Logger) {
	if !s.Disponivel() {
		log.Info("sincronização com Google Sheets desativada: FIN_GOOGLE_CREDENCIAIS vazio")
		return
	}
	t := time.NewTicker(s.Intervalo)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			cfg, err := s.Config(ctx)
			if err != nil || !cfg.Ativa {
				continue
			}
			r, err := s.Executar(ctx, false)
			switch {
			case err != nil:
				log.Error("sincronização falhou", "err", err)
			case !r.SemMudanca:
				log.Info("sincronização", "lancamentos", r.Lancamentos, "compras", r.Compras, "divergencias", r.Divergencias)
			}
		}
	}
}
