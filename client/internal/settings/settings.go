// Package settings guarda a configuração local do cliente (sem segredos).
package settings

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

// Settings são as preferências persistidas em config.json.
type Settings struct {
	// APIURL é a URL base do servidor, ex.: https://financas.exemplo.com
	APIURL string `json:"api_url"`
	// Dispositivo identifica este computador nas sessões da API.
	Dispositivo string `json:"dispositivo"`
	// UltimaTela é reaberta após um novo login (ex.: sessão expirada).
	UltimaTela string `json:"ultima_tela"`
	// Usuario é o último login digitado.
	Usuario string `json:"usuario"`
}

// Store lê e grava Settings num diretório.
type Store struct {
	Dir string
	mu  sync.Mutex
}

// DefaultDir é %APPDATA%\piffer-financas no Windows.
func DefaultDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "piffer-financas"), nil
}

func (s *Store) path() string { return filepath.Join(s.Dir, "config.json") }

// CertPath é onde o certificado .p12 importado fica guardado.
func (s *Store) CertPath() string { return filepath.Join(s.Dir, "dispositivo.p12") }

// Load devolve as configurações; um arquivo ausente resulta em valores padrão.
func (s *Store) Load() (Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var st Settings
	b, err := os.ReadFile(s.path())
	if errors.Is(err, os.ErrNotExist) {
		st.Dispositivo, _ = os.Hostname()
		return st, nil
	}
	if err != nil {
		return st, err
	}
	err = json.Unmarshal(b, &st)
	if st.Dispositivo == "" {
		st.Dispositivo, _ = os.Hostname()
	}
	return st, err
}

// Save grava de forma atômica (arquivo temporário + rename).
func (s *Store) Save(st Settings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path())
}

// Update carrega, aplica fn e salva.
func (s *Store) Update(fn func(*Settings)) (Settings, error) {
	st, err := s.Load()
	if err != nil {
		return st, err
	}
	fn(&st)
	return st, s.Save(st)
}
