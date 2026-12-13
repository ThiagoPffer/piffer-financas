package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"golang.org/x/term"

	"github.com/ThiagoPffer/piffer-financas/api/internal/auth"
	"github.com/ThiagoPffer/piffer-financas/api/internal/config"
	"github.com/ThiagoPffer/piffer-financas/api/internal/db"
)

// setPassword cria ou troca o usuário único. A senha vem do terminal (sem eco)
// ou, se a entrada não for um terminal, da primeira linha do stdin.
// Uso: api set-password -login thiago
func setPassword(args []string) error {
	fs := flag.NewFlagSet("set-password", flag.ContinueOnError)
	login := fs.String("login", "", "login do usuário (obrigatório)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *login == "" {
		return errors.New("informe -login")
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	var password string
	fd := int(os.Stdin.Fd())
	if term.IsTerminal(fd) {
		fmt.Fprint(os.Stderr, "Nova senha: ")
		p1, err := term.ReadPassword(fd)
		fmt.Fprintln(os.Stderr)
		if err != nil {
			return err
		}
		fmt.Fprint(os.Stderr, "Repita a senha: ")
		p2, err := term.ReadPassword(fd)
		fmt.Fprintln(os.Stderr)
		if err != nil {
			return err
		}
		if string(p1) != string(p2) {
			return errors.New("as senhas não conferem")
		}
		password = string(p1)
	} else {
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil && line == "" {
			return fmt.Errorf("ler senha do stdin: %w", err)
		}
		password = strings.TrimRight(line, "\r\n")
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
	if err := auth.New(conn).SetPassword(ctx, *login, password); err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "senha definida; sessões anteriores encerradas")
	return nil
}
