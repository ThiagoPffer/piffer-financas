package auth

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/ThiagoPffer/piffer-financas/api/internal/db"
)

func newSvc(t *testing.T) (*Service, *time.Time) {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	if _, err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	s := New(conn)
	s.Now = func() time.Time { return now }
	return s, &now
}

func TestLoginEValidacao(t *testing.T) {
	ctx := context.Background()
	s, now := newSvc(t)

	if _, _, err := s.Login(ctx, "thiago", "qualquer-coisa", "", ""); !errors.Is(err, ErrInvalid) {
		t.Fatalf("sem usuário: err=%v", err)
	}
	if err := s.SetPassword(ctx, "thiago", "curta"); err == nil {
		t.Fatal("aceitou senha curta")
	}
	if err := s.SetPassword(ctx, "thiago", "senha-forte-123"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Login(ctx, "outro", "senha-forte-123", "", ""); !errors.Is(err, ErrInvalid) {
		t.Fatalf("login errado: err=%v", err)
	}
	tok, _, err := s.Login(ctx, "thiago", "senha-forte-123", "", "pc")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Validate(ctx, tok); err != nil {
		t.Fatal(err)
	}
	if err := s.Validate(ctx, tok+"x"); !errors.Is(err, ErrNoSession) {
		t.Fatalf("token adulterado: %v", err)
	}

	// Expiração deslizante: usar a sessão estende a validade.
	*now = now.Add(5 * 24 * time.Hour)
	if err := s.Validate(ctx, tok); err != nil {
		t.Fatal(err)
	}
	*now = now.Add(6 * 24 * time.Hour)
	if err := s.Validate(ctx, tok); err != nil {
		t.Fatalf("sessão deveria ter sido renovada: %v", err)
	}
	*now = now.Add(8 * 24 * time.Hour)
	if err := s.Validate(ctx, tok); !errors.Is(err, ErrNoSession) {
		t.Fatalf("sessão deveria ter expirado: %v", err)
	}

	tok2, _, _ := s.Login(ctx, "thiago", "senha-forte-123", "", "")
	if err := s.Logout(ctx, tok2); err != nil {
		t.Fatal(err)
	}
	if err := s.Validate(ctx, tok2); !errors.Is(err, ErrNoSession) {
		t.Fatal("logout não encerrou a sessão")
	}

	tok3, _, _ := s.Login(ctx, "thiago", "senha-forte-123", "", "")
	if err := s.SetPassword(ctx, "thiago", "outra-senha-456"); err != nil {
		t.Fatal(err)
	}
	if err := s.Validate(ctx, tok3); !errors.Is(err, ErrNoSession) {
		t.Fatal("troca de senha deveria encerrar sessões")
	}
}

func TestBloqueio(t *testing.T) {
	ctx := context.Background()
	s, now := newSvc(t)
	_ = s.SetPassword(ctx, "thiago", "senha-forte-123")

	var locked *LockedError
	for i := 0; i < 5; i++ {
		*now = now.Add(time.Minute)
		_, _, err := s.Login(ctx, "thiago", "errada", "", "")
		var inv *InvalidError
		switch {
		case i < 4 && errors.As(err, &inv) && inv.Remaining == 4-i:
		case i == 4 && errors.As(err, &locked):
		default:
			t.Fatalf("tentativa %d: %v", i, err)
		}
	}
	// Mesmo com a senha certa, está bloqueado.
	if _, _, err := s.Login(ctx, "thiago", "senha-forte-123", "", ""); !errors.As(err, &locked) {
		t.Fatalf("esperava bloqueio, veio %v", err)
	}
	*now = now.Add(16 * time.Minute)
	if _, _, err := s.Login(ctx, "thiago", "senha-forte-123", "", ""); err != nil {
		t.Fatalf("após bloqueio: %v", err)
	}
	// Um sucesso zera a contagem.
	for i := 0; i < 4; i++ {
		_, _, _ = s.Login(ctx, "thiago", "errada", "", "")
	}
	if _, _, err := s.Login(ctx, "thiago", "senha-forte-123", "", ""); err != nil {
		t.Fatalf("4 falhas não deveriam bloquear: %v", err)
	}
}

func TestTrocaSenhaELogoutAll(t *testing.T) {
	ctx := context.Background()
	s, _ := newSvc(t)
	_ = s.SetPassword(ctx, "thiago", "senha-forte-123")
	a, _, _ := s.Login(ctx, "thiago", "senha-forte-123", "", "pc")
	b, _, _ := s.Login(ctx, "thiago", "senha-forte-123", "", "cel")

	if err := s.ChangePassword(ctx, a, "errada", "nova-senha-789", ""); !errors.Is(err, ErrInvalid) {
		t.Fatalf("senha atual errada: %v", err)
	}
	var weak *WeakPasswordError
	if err := s.ChangePassword(ctx, a, "senha-forte-123", "curta", ""); !errors.As(err, &weak) {
		t.Fatalf("senha fraca: %v", err)
	}
	if err := s.ChangePassword(ctx, a, "senha-forte-123", "nova-senha-789", ""); err != nil {
		t.Fatal(err)
	}
	if err := s.Validate(ctx, a); err != nil {
		t.Fatal("sessão atual deveria continuar")
	}
	if err := s.Validate(ctx, b); !errors.Is(err, ErrNoSession) {
		t.Fatal("outra sessão deveria ter sido encerrada")
	}
	if _, _, err := s.Login(ctx, "thiago", "nova-senha-789", "", ""); err != nil {
		t.Fatal(err)
	}
	info, err := s.UserInfo(ctx)
	if err != nil || info.Login != "thiago" || info.UltimoLogin == nil || info.SessaoDias != 7 {
		t.Fatalf("info=%+v err=%v", info, err)
	}
	if err := s.LogoutAll(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.Validate(ctx, a); !errors.Is(err, ErrNoSession) {
		t.Fatal("logout-all não encerrou")
	}
}
