package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"text/tabwriter"

	"github.com/ThiagoPffer/piffer-financas/api/internal/config"
	"github.com/ThiagoPffer/piffer-financas/api/internal/db"
	"github.com/ThiagoPffer/piffer-financas/api/internal/pki"
)

const usoPKI = `uso: api pki <comando>
  init                 cria a CA dos dispositivos e a CRL vazia
  emitir -nome X       emite o certificado do dispositivo X (.p12 com senha)
         [-dias 730]
  listar               lista os certificados emitidos
  revogar -nome X      revoga (por nome ou serial) e regera a CRL
  crl                  regera a CRL
Diretório: FIN_PKI_DIR; banco: FIN_DB_PATH.`

// cmdPKI roda na VPS: docker compose exec api api pki ...
func cmdPKI(args []string, out io.Writer) error {
	if len(args) == 0 {
		return errors.New(usoPKI)
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	conn, err := db.Open(cfg.DBPath)
	if err != nil {
		return err
	}
	defer conn.Close()
	ctx := context.Background()
	if _, err := db.Migrate(ctx, conn); err != nil {
		return err
	}
	p := pki.New(cfg.PKIDir, conn)
	fs := flag.NewFlagSet("pki "+args[0], flag.ContinueOnError)
	nome := fs.String("nome", "", "nome do dispositivo (ex.: notebook-thiago)")
	dias := fs.Int("dias", 730, "validade em dias")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	recarregar := "Recarregue o nginx para valer: sudo nginx -s reload"
	switch args[0] {
	case "init":
		if err := p.Init("piffer-financas CA"); err != nil {
			return err
		}
		fmt.Fprintf(out, "CA criada em %s (ca.crt e crl.pem vão para o nginx; ca.key não sai daí).\n", cfg.PKIDir)
	case "emitir":
		if *nome == "" {
			return errors.New("informe -nome")
		}
		e, err := p.Emitir(ctx, *nome, *dias)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "Certificado de %s emitido.\n  arquivo: %s\n  senha:   %s\n  validade: até %s\n  serial:  %s\n",
			e.Nome, e.Arquivo, e.Senha, e.ExpiraEm[:10], e.Serial)
		fmt.Fprintln(out, "A senha não fica guardada. Copie o .p12 para o dispositivo e importe em Configurações > Este dispositivo.")
	case "listar":
		ds, err := p.Listar(ctx)
		if err != nil {
			return err
		}
		tw := tabwriter.NewWriter(out, 0, 2, 2, ' ', 0)
		fmt.Fprintln(tw, "NOME\tEMITIDO\tEXPIRA\tSITUAÇÃO\tSERIAL")
		for _, d := range ds {
			sit := "ativo"
			if d.RevogadoEm != nil {
				sit = "revogado em " + (*d.RevogadoEm)[:10]
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", d.Nome, d.EmitidoEm[:10], d.ExpiraEm[:10], sit, d.Serial)
		}
		return tw.Flush()
	case "revogar":
		if *nome == "" {
			return errors.New("informe -nome (nome do dispositivo ou serial)")
		}
		n, err := p.Revogar(ctx, *nome)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "%d certificado(s) revogado(s); a API já recusa. %s\n", n, recarregar)
	case "crl":
		if err := p.GerarCRL(ctx); err != nil {
			return err
		}
		fmt.Fprintln(out, "CRL regerada. "+recarregar)
	default:
		return errors.New(usoPKI)
	}
	return nil
}
