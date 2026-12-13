// Package secrets guarda segredos no cofre do sistema operacional
// (Gerenciador de Credenciais no Windows).
package secrets

import (
	"errors"
	"sync"

	"github.com/zalando/go-keyring"
)

const service = "piffer-financas"

// Chaves usadas pelo cliente.
const (
	KeyToken     = "token-sessao"
	KeyCertSenha = "senha-certificado"
)

// ErrNotFound indica segredo inexistente.
var ErrNotFound = errors.New("segredo não encontrado")

// Store abstrai o cofre para permitir testes.
type Store interface {
	Get(key string) (string, error)
	Set(key, value string) error
	Delete(key string) error
}

// Keyring usa o cofre do sistema.
type Keyring struct{}

func (Keyring) Get(key string) (string, error) {
	v, err := keyring.Get(service, key)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", ErrNotFound
	}
	return v, err
}

func (Keyring) Set(key, value string) error { return keyring.Set(service, key, value) }

func (Keyring) Delete(key string) error {
	err := keyring.Delete(service, key)
	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return err
}

// Memory guarda em memória (testes e fallback).
type Memory struct {
	mu sync.Mutex
	m  map[string]string
}

func (s *Memory) Get(key string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.m[key]
	if !ok {
		return "", ErrNotFound
	}
	return v, nil
}

func (s *Memory) Set(key, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.m == nil {
		s.m = map[string]string{}
	}
	s.m[key] = value
	return nil
}

func (s *Memory) Delete(key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.m, key)
	return nil
}
