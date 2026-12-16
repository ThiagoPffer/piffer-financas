package backup

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestUltimoExterno(t *testing.T) {
	dir := t.TempDir()
	s := New(nil, dir, 3)
	agora := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	s.Now = func() time.Time { return agora }
	if e, err := s.UltimoExterno(); err != nil || e != nil {
		t.Fatalf("sem arquivo: %+v %v", e, err)
	}
	escrever := func(j string) *Externo {
		t.Helper()
		os.WriteFile(filepath.Join(dir, ArqExterno), []byte(j), 0o644)
		e, err := s.UltimoExterno()
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	if e := escrever(`{"quando":"2026-12-16T06:30:00Z","ok":true,"arquivo":"financas-x.db"}`); !e.OK || e.Atrasado {
		t.Fatalf("ok recente: %+v", e)
	}
	if e := escrever(`{"quando":"2026-12-16T06:30:00Z","ok":false,"erro":"rclone falhou","ultimo_ok":"2026-12-15T06:30:00Z"}`); e.OK || e.Atrasado {
		t.Fatalf("falha com ok de ontem: %+v", e)
	}
	if e := escrever(`{"quando":"2026-12-16T06:30:00Z","ok":false,"erro":"x","ultimo_ok":"2026-12-13T06:30:00Z"}`); !e.Atrasado {
		t.Fatalf("falha antiga: %+v", e)
	}
	if e := escrever(`{"quando":"2026-12-10T06:30:00Z","ok":true}`); !e.Atrasado {
		t.Fatalf("ok antigo (script parou): %+v", e)
	}
	if e := escrever(`lixo`); !e.Atrasado || e.Erro == "" {
		t.Fatalf("ilegível: %+v", e)
	}
}
