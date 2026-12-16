package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/ThiagoPffer/piffer-financas/api/internal/db"
	"github.com/ThiagoPffer/piffer-financas/api/internal/fluxo"
	"github.com/ThiagoPffer/piffer-financas/api/internal/importacao"
	"github.com/ThiagoPffer/piffer-financas/api/internal/sheets"
)

// conferir importa uma planilha num banco temporário, com as escolhas propostas pelo
// assistente, e confere o TOTAL de cada mês com o calculado pelo sistema.
// Não toca no banco da API. Uso: api conferir -arquivo planilha.xlsx
// ou, para testar também o acesso ao Google: api conferir -planilha <link ou id>
// (lê a conta de serviço de FIN_GOOGLE_CREDENCIAIS).
func conferir(args []string) error { return cmdConferir(args, os.Stdout) }

func cmdConferir(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("conferir", flag.ContinueOnError)
	arquivo := fs.String("arquivo", "", "planilha .xlsx")
	planilha := fs.String("planilha", "", "link ou id da planilha no Google Sheets (usa FIN_GOOGLE_CREDENCIAIS)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	ctx := context.Background()
	var dados []byte
	var err error
	switch {
	case *arquivo != "" && *planilha != "":
		return errors.New("use -arquivo ou -planilha, não os dois")
	case *arquivo != "":
		dados, err = os.ReadFile(*arquivo)
	case *planilha != "":
		dados, err = baixarPlanilha(ctx, *planilha, out)
	default:
		return errors.New("informe -arquivo ou -planilha")
	}
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "fin-conferir-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	conn, err := db.Open(filepath.Join(dir, "conferir.db"))
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := db.Migrate(ctx, conn); err != nil {
		return err
	}
	s := importacao.New(conn, fluxo.New(conn))
	a, err := s.Analisar(ctx, dados)
	if err != nil {
		return err
	}
	r, err := s.Importar(ctx, dados, importacao.EscolhasPadrao(a))
	if err != nil {
		return err
	}
	return imprimirConferencia(out, a, r)
}

// baixarPlanilha faz o mesmo caminho da sincronização: credenciais, token, versão e exportação.
func baixarPlanilha(ctx context.Context, ref string, out io.Writer) ([]byte, error) {
	caminho := os.Getenv("FIN_GOOGLE_CREDENCIAIS")
	if caminho == "" {
		return nil, errors.New("defina FIN_GOOGLE_CREDENCIAIS com o caminho do JSON da conta de serviço")
	}
	id, ok := sheets.ExtrairID(ref)
	if !ok {
		return nil, fmt.Errorf("link ou id da planilha inválido: %q", ref)
	}
	cred, err := sheets.LerCredenciais(caminho)
	if err != nil {
		return nil, err
	}
	fmt.Fprintf(out, "Conta de serviço: %s\n", cred.Email)
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	cli := sheets.Novo(cred)
	info, err := cli.Versao(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("ler a planilha no Drive (ela está compartilhada com a conta de serviço? a Drive API está ativa?): %w", err)
	}
	fmt.Fprintf(out, "Planilha: %s (versão %s, alterada em %s)\n", info.Nome, info.Versao, info.Modificada)
	dados, err := cli.Exportar(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("exportar .xlsx: %w", err)
	}
	fmt.Fprintf(out, "Exportação: %d KB\n", len(dados)/1024)
	return dados, nil
}

func imprimirConferencia(out io.Writer, a importacao.Analise, r importacao.Resultado) error {
	fmt.Fprintf(out, "Período: %s a %s (abas: %d)\n", a.Inicio, a.Fim, len(a.Abas))
	fmt.Fprintf(out, "Gravado: %d contas, %d saldos, %d lançamentos, %d compras, %d recorrências, %d cartões\n",
		r.Contas, r.Saldos, r.Lancamentos, r.Compras, r.Recorrencias, r.CartoesCriados)
	div := map[string]int{}
	for _, d := range r.Divergencias {
		div[d.Competencia[:4]]++
	}
	anos := map[string]bool{}
	for c := a.Inicio; c != "" && c <= a.Fim; c = proxMes(c) {
		anos[c[:4]] = true
	}
	lista := make([]string, 0, len(anos))
	for x := range anos {
		lista = append(lista, x)
	}
	sort.Strings(lista)
	fmt.Fprintf(out, "Meses com TOTAL conferidos: %d; divergentes: %d\n", r.MesesConferidos, len(r.Divergencias))
	for _, x := range lista {
		fmt.Fprintf(out, "  %s: %d divergência(s)\n", x, div[x])
	}
	for _, d := range r.Divergencias {
		fmt.Fprintf(out, "  ! %s planilha %s, sistema %s (diferença %s)\n", d.Competencia,
			brl(d.Planilha), brl(d.Sistema), brl(d.Sistema-d.Planilha))
	}
	for _, av := range r.Avisos {
		fmt.Fprintf(out, "  aviso: %s\n", av)
	}
	if len(r.Divergencias) > 0 {
		return fmt.Errorf("%d mês(es) com TOTAL divergente", len(r.Divergencias))
	}
	return nil
}

func proxMes(c string) string {
	var a, m int
	if _, err := fmt.Sscanf(c, "%d-%d", &a, &m); err != nil {
		return ""
	}
	if m++; m > 12 {
		a, m = a+1, 1
	}
	return fmt.Sprintf("%04d-%02d", a, m)
}

// brl formata centavos como R$ 1.234,56.
func brl(c int64) string {
	sinal := ""
	if c < 0 {
		sinal, c = "-", -c
	}
	inteiro := fmt.Sprint(c / 100)
	for i := len(inteiro) - 3; i > 0; i -= 3 {
		inteiro = inteiro[:i] + "." + inteiro[i:]
	}
	return fmt.Sprintf("%sR$ %s,%02d", sinal, inteiro, c%100)
}
