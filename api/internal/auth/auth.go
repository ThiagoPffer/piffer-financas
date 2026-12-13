// Package auth implementa o login de usuário único, sessões por token e
// o bloqueio temporário após tentativas falhas.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const timeFmt = time.RFC3339

var (
	// ErrInvalid indica login ou senha incorretos (sem dizer qual).
	ErrInvalid = errors.New("login ou senha inválidos")
	// ErrNoSession indica token ausente, desconhecido ou expirado.
	ErrNoSession = errors.New("sessão inválida")
)

// InvalidError é o ErrInvalid com o número de tentativas antes do bloqueio.
type InvalidError struct{ Remaining int }

func (e *InvalidError) Error() string { return ErrInvalid.Error() }

// Is faz errors.Is(err, ErrInvalid) funcionar.
func (e *InvalidError) Is(target error) bool { return target == ErrInvalid }

// LockedError indica bloqueio por excesso de tentativas.
type LockedError struct{ Until time.Time }

func (e *LockedError) Error() string {
	return fmt.Sprintf("muitas tentativas; tente novamente após %s", e.Until.Format(timeFmt))
}

// Service concentra as regras de autenticação.
type Service struct {
	DB *sql.DB
	// SessionTTL é a validade de uma sessão sem uso.
	SessionTTL time.Duration
	// MaxFailures falhas dentro de Window bloqueiam o login por LockFor.
	MaxFailures int
	Window      time.Duration
	LockFor     time.Duration
	// Now permite fixar o relógio nos testes.
	Now func() time.Time
}

// New cria o serviço com os padrões: sessão de 7 dias sem uso,
// 5 falhas em 15 minutos bloqueiam por 15 minutos.
func New(db *sql.DB) *Service {
	return &Service{
		DB: db, SessionTTL: 7 * 24 * time.Hour,
		MaxFailures: 5, Window: 15 * time.Minute, LockFor: 15 * time.Minute,
		Now: time.Now,
	}
}

// hash usado quando não há usuário, para o tempo de resposta não revelar isso.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("dummy-password"), bcrypt.DefaultCost)

// MinPasswordLen é o tamanho mínimo de senha.
const MinPasswordLen = 10

// SetPassword cria ou substitui o usuário único e encerra todas as sessões.
func (s *Service) SetPassword(ctx context.Context, login, password string) error {
	if login == "" {
		return errors.New("login vazio")
	}
	if len(password) < MinPasswordLen {
		return &WeakPasswordError{Min: MinPasswordLen}
	}
	h, err := bcrypt.GenerateFromPassword([]byte(password), 12)
	if err != nil {
		return err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO usuario(id, login, senha_hash, atualizado_em) VALUES (1, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET login=excluded.login, senha_hash=excluded.senha_hash, atualizado_em=excluded.atualizado_em`,
		login, string(h), s.Now().UTC().Format(timeFmt)); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessao`); err != nil {
		return err
	}
	return tx.Commit()
}

// Login valida as credenciais e devolve um token de sessão novo.
func (s *Service) Login(ctx context.Context, login, password, origem, dispositivo string) (token string, expira time.Time, err error) {
	now := s.Now().UTC()
	if err := s.checkCredentials(ctx, now, login, password, origem); err != nil {
		return "", time.Time{}, err
	}
	token, expira, err = s.newSession(ctx, now, dispositivo)
	if err != nil {
		return "", time.Time{}, err
	}
	// Limpeza oportunista de registros antigos.
	_, _ = s.DB.ExecContext(ctx, `DELETE FROM sessao WHERE expira_em < ?`, now.Format(timeFmt))
	_, _ = s.DB.ExecContext(ctx, `DELETE FROM tentativa_login WHERE em < ?`, now.Add(-30*24*time.Hour).Format(timeFmt))
	return token, expira, nil
}

// checkCredentials aplica o bloqueio, confere login e senha e registra a tentativa.
// Se login for vazio, confere só a senha (usado na troca de senha).
func (s *Service) checkCredentials(ctx context.Context, now time.Time, login, password, origem string) error {
	until, locked, fails, err := s.lockState(ctx, now)
	if err != nil {
		return err
	}
	if locked {
		return &LockedError{Until: until}
	}

	var dbLogin, dbHash string
	err = s.DB.QueryRowContext(ctx, `SELECT login, senha_hash FROM usuario WHERE id = 1`).Scan(&dbLogin, &dbHash)
	if errors.Is(err, sql.ErrNoRows) {
		dbHash = string(dummyHash)
	} else if err != nil {
		return err
	}
	okPass := bcrypt.CompareHashAndPassword([]byte(dbHash), []byte(password)) == nil
	okLogin := dbLogin != "" && (login == "" || subtle.ConstantTimeCompare([]byte(dbLogin), []byte(login)) == 1)
	ok := okPass && okLogin

	if _, err := s.DB.ExecContext(ctx, `INSERT INTO tentativa_login(em, sucesso, origem) VALUES (?, ?, ?)`,
		now.Format(timeFmt), boolInt(ok), origem); err != nil {
		return err
	}
	if !ok {
		rem := s.MaxFailures - fails - 1
		if rem <= 0 {
			return &LockedError{Until: now.Add(s.LockFor)}
		}
		return &InvalidError{Remaining: rem}
	}
	return nil
}

func (s *Service) newSession(ctx context.Context, now time.Time, dispositivo string) (token string, expira time.Time, err error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", time.Time{}, err
	}
	token = base64.RawURLEncoding.EncodeToString(raw)
	expira = now.Add(s.SessionTTL)
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO sessao(token_hash, criada_em, usada_em, expira_em, dispositivo) VALUES (?, ?, ?, ?, ?)`,
		hashToken(token), now.Format(timeFmt), now.Format(timeFmt), expira.Format(timeFmt), dispositivo); err != nil {
		return "", time.Time{}, err
	}
	return token, expira, nil
}

// lockState aplica a regra: MaxFailures falhas consecutivas (sem sucesso
// entre elas) dentro de Window bloqueiam até a última falha + LockFor.
// Devolve também o número de falhas consecutivas recentes.
func (s *Service) lockState(ctx context.Context, now time.Time) (time.Time, bool, int, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT em, sucesso FROM tentativa_login WHERE em >= ? ORDER BY id DESC LIMIT ?`,
		now.Add(-s.Window).Format(timeFmt), s.MaxFailures)
	if err != nil {
		return time.Time{}, false, 0, err
	}
	defer rows.Close()
	var fails int
	var last time.Time
	for rows.Next() {
		var em string
		var ok int
		if err := rows.Scan(&em, &ok); err != nil {
			return time.Time{}, false, 0, err
		}
		if ok == 1 {
			break
		}
		if fails == 0 {
			last, _ = time.Parse(timeFmt, em)
		}
		fails++
	}
	if err := rows.Err(); err != nil {
		return time.Time{}, false, 0, err
	}
	if fails >= s.MaxFailures {
		until := last.Add(s.LockFor)
		if now.Before(until) {
			return until, true, fails, nil
		}
		fails = 0
	}
	return time.Time{}, false, fails, nil
}

// Validate confere o token e renova a validade da sessão (expiração deslizante).
func (s *Service) Validate(ctx context.Context, token string) error {
	if token == "" {
		return ErrNoSession
	}
	now := s.Now().UTC()
	res, err := s.DB.ExecContext(ctx, `UPDATE sessao SET usada_em = ?, expira_em = ? WHERE token_hash = ? AND expira_em > ?`,
		now.Format(timeFmt), now.Add(s.SessionTTL).Format(timeFmt), hashToken(token), now.Format(timeFmt))
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNoSession
	}
	return nil
}

// Logout encerra a sessão do token.
func (s *Service) Logout(ctx context.Context, token string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM sessao WHERE token_hash = ?`, hashToken(token))
	return err
}

// LogoutAll encerra todas as sessões.
func (s *Service) LogoutAll(ctx context.Context) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM sessao`)
	return err
}

// ChangePassword troca a senha conferindo a atual (sujeito ao mesmo bloqueio do
// login) e encerra as demais sessões, mantendo a do token informado.
func (s *Service) ChangePassword(ctx context.Context, token, current, novo, origem string) error {
	if len(novo) < MinPasswordLen {
		return &WeakPasswordError{Min: MinPasswordLen}
	}
	now := s.Now().UTC()
	if err := s.checkCredentials(ctx, now, "", current, origem); err != nil {
		return err
	}
	h, err := bcrypt.GenerateFromPassword([]byte(novo), 12)
	if err != nil {
		return err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE usuario SET senha_hash = ?, atualizado_em = ? WHERE id = 1`, string(h), now.Format(timeFmt)); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessao WHERE token_hash <> ?`, hashToken(token)); err != nil {
		return err
	}
	return tx.Commit()
}

// WeakPasswordError indica senha nova curta demais.
type WeakPasswordError struct{ Min int }

func (e *WeakPasswordError) Error() string {
	return fmt.Sprintf("senha deve ter ao menos %d caracteres", e.Min)
}

// Info resume o usuário e a sessão para a tela de configurações.
type Info struct {
	Login       string     `json:"login"`
	UltimoLogin *time.Time `json:"ultimo_login,omitempty"`
	SessaoDias  int        `json:"sessao_expira_dias_sem_uso"`
}

// UserInfo devolve o login, o último login com sucesso e a validade da sessão.
func (s *Service) UserInfo(ctx context.Context) (Info, error) {
	info := Info{SessaoDias: int(s.SessionTTL / (24 * time.Hour))}
	if err := s.DB.QueryRowContext(ctx, `SELECT login FROM usuario WHERE id = 1`).Scan(&info.Login); err != nil {
		return info, err
	}
	var em sql.NullString
	if err := s.DB.QueryRowContext(ctx, `SELECT MAX(em) FROM tentativa_login WHERE sucesso = 1`).Scan(&em); err != nil {
		return info, err
	}
	if em.Valid {
		if t, err := time.Parse(timeFmt, em.String); err == nil {
			info.UltimoLogin = &t
		}
	}
	return info, nil
}

func hashToken(t string) string {
	h := sha256.Sum256([]byte(t))
	return hex.EncodeToString(h[:])
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
