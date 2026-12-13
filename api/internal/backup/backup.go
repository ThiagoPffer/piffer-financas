// Package backup faz cópias diárias consistentes do SQLite (VACUUM INTO) e
// mantém as mais recentes.
package backup

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const prefixo = "financas-"

// ErrDesativado: nenhum diretório de backup configurado.
var ErrDesativado = errors.New("backup desativado (FIN_BACKUP_DIR vazio)")

// Registro é uma execução de backup.
type Registro struct {
	Inicio  time.Time `json:"inicio"`
	Fim     time.Time `json:"fim"`
	Arquivo string    `json:"arquivo"`
	Bytes   int64     `json:"bytes"`
	OK      bool      `json:"ok"`
	Erro    string    `json:"erro,omitempty"`
}

// Servico executa e agenda os backups.
type Servico struct {
	DB     *sql.DB
	Dir    string
	Manter int
	Now    func() time.Time
	mu     sync.Mutex
}

// New cria o serviço. Dir vazio desativa.
func New(db *sql.DB, dir string, manter int) *Servico {
	if manter < 1 {
		manter = 1
	}
	return &Servico{DB: db, Dir: dir, Manter: manter, Now: time.Now}
}

// Executar grava uma cópia nova, registra o resultado e apaga as antigas.
func (s *Servico) Executar(ctx context.Context) (Registro, error) {
	if s.Dir == "" {
		return Registro{}, ErrDesativado
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	r := Registro{Inicio: s.Now().UTC()}
	nome := prefixo + r.Inicio.In(fuso).Format("20060102-150405") + ".db"
	r.Arquivo = nome
	err := s.copiar(ctx, filepath.Join(s.Dir, nome))
	r.Fim = s.Now().UTC()
	if err == nil {
		if st, e := os.Stat(filepath.Join(s.Dir, nome)); e == nil {
			r.Bytes = st.Size()
		}
		r.OK = true
	} else {
		r.Erro = err.Error()
	}
	var erroDB any
	if r.Erro != "" {
		erroDB = r.Erro
	}
	if _, e := s.DB.ExecContext(ctx, `INSERT INTO backup(inicio, fim, arquivo, bytes, ok, erro) VALUES (?, ?, ?, ?, ?, ?)`,
		r.Inicio.Format(time.RFC3339), r.Fim.Format(time.RFC3339), r.Arquivo, r.Bytes, r.OK, erroDB); e != nil && err == nil {
		err = e
	}
	if err != nil {
		return r, err
	}
	return r, s.limpar()
}

func (s *Servico) copiar(ctx context.Context, destino string) error {
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return err
	}
	tmp := destino + ".parcial"
	os.Remove(tmp)
	if _, err := s.DB.ExecContext(ctx, `VACUUM INTO ?`, tmp); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("vacuum into: %w", err)
	}
	return os.Rename(tmp, destino)
}

// Arquivos lista as cópias guardadas, da mais nova para a mais antiga.
func (s *Servico) Arquivos() ([]string, error) {
	if s.Dir == "" {
		return nil, ErrDesativado
	}
	es, err := os.ReadDir(s.Dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []string{}, nil
		}
		return nil, err
	}
	out := []string{}
	for _, e := range es {
		if !e.IsDir() && strings.HasPrefix(e.Name(), prefixo) && strings.HasSuffix(e.Name(), ".db") {
			out = append(out, e.Name())
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(out)))
	return out, nil
}

func (s *Servico) limpar() error {
	fs, err := s.Arquivos()
	if err != nil {
		return err
	}
	for i := s.Manter; i < len(fs); i++ {
		if err := os.Remove(filepath.Join(s.Dir, fs[i])); err != nil {
			return err
		}
	}
	return nil
}

// Ultimo devolve o registro mais recente (nil se nunca rodou).
func (s *Servico) Ultimo(ctx context.Context) (*Registro, error) {
	var r Registro
	var ini, fim string
	var erro sql.NullString
	err := s.DB.QueryRowContext(ctx, `SELECT inicio, fim, arquivo, bytes, ok, erro FROM backup ORDER BY id DESC LIMIT 1`).
		Scan(&ini, &fim, &r.Arquivo, &r.Bytes, &r.OK, &erro)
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

// UltimoOK devolve quando foi o último backup bem-sucedido (zero se nunca).
func (s *Servico) UltimoOK(ctx context.Context) (time.Time, error) {
	var ini sql.NullString
	err := s.DB.QueryRowContext(ctx, `SELECT MAX(inicio) FROM backup WHERE ok = 1`).Scan(&ini)
	if err != nil || !ini.Valid {
		return time.Time{}, err
	}
	return time.Parse(time.RFC3339, ini.String)
}

// Caminho devolve o caminho de uma cópia guardada (só nomes da lista, sem diretórios).
func (s *Servico) Caminho(nome string) (string, error) {
	fs, err := s.Arquivos()
	if err != nil {
		return "", err
	}
	for _, f := range fs {
		if f == nome {
			return filepath.Join(s.Dir, f), nil
		}
	}
	return "", os.ErrNotExist
}

var fuso = time.FixedZone("BRT", -3*3600)

// ProximaExecucao calcula o próximo horário hh:mm (Brasília) depois de agora.
func ProximaExecucao(agora time.Time, hora, minuto int) time.Time {
	a := agora.In(fuso)
	p := time.Date(a.Year(), a.Month(), a.Day(), hora, minuto, 0, 0, fuso)
	if !p.After(a) {
		p = p.AddDate(0, 0, 1)
	}
	return p
}

// Agendar roda o backup todo dia no horário, até o contexto acabar. Se o último
// backup bem-sucedido tem mais de 24 h (ou nunca houve), roda um minuto após iniciar.
func (s *Servico) Agendar(ctx context.Context, hora, minuto int, log *slog.Logger) {
	if s.Dir == "" {
		log.Warn("backup desativado: FIN_BACKUP_DIR vazio")
		return
	}
	rodar := func() {
		r, err := s.Executar(ctx)
		if err != nil {
			log.Error("backup falhou", "err", err)
			return
		}
		log.Info("backup", "arquivo", r.Arquivo, "bytes", r.Bytes)
	}
	if u, err := s.UltimoOK(ctx); err == nil && s.Now().Sub(u) > 24*time.Hour {
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Minute):
			rodar()
		}
	}
	for {
		prox := ProximaExecucao(s.Now(), hora, minuto)
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Until(prox)):
			rodar()
		}
	}
}
