package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestCmdPKI(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("FIN_DB_PATH", filepath.Join(dir, "t.db"))
	t.Setenv("FIN_PKI_DIR", filepath.Join(dir, "pki"))
	var out bytes.Buffer
	for _, args := range [][]string{{"init"}, {"emitir", "-nome", "notebook-thiago"}, {"listar"}, {"revogar", "-nome", "notebook-thiago"}, {"crl"}} {
		if err := cmdPKI(args, &out); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
	}
	s := out.String()
	if !strings.Contains(s, "senha:") || !strings.Contains(s, "notebook-thiago") || !strings.Contains(s, "1 certificado(s) revogado(s)") {
		t.Fatal(s)
	}
	if err := cmdPKI(nil, &out); err == nil {
		t.Fatal("sem comando deveria falhar")
	}
}
