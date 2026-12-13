package backup

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ThiagoPffer/piffer-financas/api/internal/db"
)

func TestExecutarELimpar(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	conn, err := db.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := db.Migrate(ctx, conn); err != nil {
		t.Fatal(err)
	}
	conn.Exec(`INSERT INTO conta(nome, tipo) VALUES ('Inter', 'corrente')`)
	s := New(conn, filepath.Join(dir, "bk"), 2)
	agora := time.Date(2026, 12, 13, 6, 0, 0, 0, time.UTC)
	s.Now = func() time.Time { agora = agora.Add(time.Hour); return agora }
	if u, _ := s.Ultimo(ctx); u != nil {
		t.Fatal("não deveria haver backup")
	}
	for i := 0; i < 3; i++ {
		if _, err := s.Executar(ctx); err != nil {
			t.Fatal(err)
		}
	}
	fs, _ := s.Arquivos()
	if len(fs) != 2 || fs[0] <= fs[1] {
		t.Fatalf("arquivos = %v", fs)
	}
	u, _ := s.Ultimo(ctx)
	if u == nil || !u.OK || u.Bytes == 0 || u.Arquivo != fs[0] {
		t.Fatalf("último = %+v", u)
	}
	// A cópia abre e tem os dados.
	p, err := s.Caminho(fs[0])
	if err != nil {
		t.Fatal(err)
	}
	cp, err := sql.Open("sqlite", "file:"+p+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer cp.Close()
	var n int
	if err := cp.QueryRow(`SELECT COUNT(1) FROM conta`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("cópia: %v %d", err, n)
	}
	if _, err := s.Caminho("../t.db"); !os.IsNotExist(err) {
		t.Fatal("caminho fora da lista deveria falhar")
	}
	if _, err := New(conn, "", 3).Executar(ctx); err != ErrDesativado {
		t.Fatalf("desativado: %v", err)
	}
}

func TestProximaExecucao(t *testing.T) {
	// 02:00 em Brasília (05:00 UTC) → 03:00 do mesmo dia
	p := ProximaExecucao(time.Date(2026, 12, 13, 5, 0, 0, 0, time.UTC), 3, 0)
	if p.UTC() != time.Date(2026, 12, 13, 6, 0, 0, 0, time.UTC) {
		t.Fatalf("p = %v", p.UTC())
	}
	// 03:00 em ponto → dia seguinte
	p = ProximaExecucao(time.Date(2026, 12, 13, 6, 0, 0, 0, time.UTC), 3, 0)
	if p.UTC() != time.Date(2026, 12, 14, 6, 0, 0, 0, time.UTC) {
		t.Fatalf("p = %v", p.UTC())
	}
}
