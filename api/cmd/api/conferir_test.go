package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestBRL(t *testing.T) {
	for c, want := range map[int64]string{0: "R$ 0,00", 5: "R$ 0,05", 123456: "R$ 1.234,56", -427300: "-R$ 4.273,00", 100000000: "R$ 1.000.000,00"} {
		if got := brl(c); got != want {
			t.Errorf("brl(%d) = %q, quer %q", c, got, want)
		}
	}
	if proxMes("2023-12") != "2024-01" || proxMes("2024-01") != "2024-02" {
		t.Fatal("proxMes")
	}
}

func TestConferirArgumentos(t *testing.T) {
	var out bytes.Buffer
	if err := cmdConferir(nil, &out); err == nil || !strings.Contains(err.Error(), "-arquivo ou -planilha") {
		t.Fatalf("err = %v", err)
	}
	t.Setenv("FIN_GOOGLE_CREDENCIAIS", "")
	if err := cmdConferir([]string{"-planilha", "1COS7wVk1MTR8mO6e1uMHUmVlx2ywvMgbOBvmT4KbtC4"}, &out); err == nil || !strings.Contains(err.Error(), "FIN_GOOGLE_CREDENCIAIS") {
		t.Fatalf("err = %v", err)
	}
}
