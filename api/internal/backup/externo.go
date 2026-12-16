package backup

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"
)

// ArqExterno é escrito pelo deploy/backup-offsite.sh no diretório de backup
// depois de cada cópia para fora da VPS (rclone).
const ArqExterno = "offsite-status.json"

// LimiteExterno: sem cópia externa bem-sucedida há mais que isso, o cliente alerta.
const LimiteExterno = 36 * time.Hour

// Externo é a última verificação da cópia externa.
type Externo struct {
	Quando  time.Time `json:"quando"`
	OK      bool      `json:"ok"`
	Arquivo string    `json:"arquivo,omitempty"`
	Destino string    `json:"destino,omitempty"`
	Erro    string    `json:"erro,omitempty"`
	// UltimoOK: última verificação bem-sucedida (o script mantém entre execuções).
	UltimoOK *time.Time `json:"ultimo_ok,omitempty"`
	// Atrasado: nenhuma cópia externa verificada nas últimas LimiteExterno horas.
	Atrasado bool `json:"atrasado"`
}

// UltimoExterno lê o status da cópia externa; nil se o script nunca rodou.
func (s *Servico) UltimoExterno() (*Externo, error) {
	if s.Dir == "" {
		return nil, nil
	}
	b, err := os.ReadFile(filepath.Join(s.Dir, ArqExterno))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var e Externo
	if err := json.Unmarshal(b, &e); err != nil {
		return &Externo{Erro: "status da cópia externa ilegível: " + err.Error(), Atrasado: true}, nil
	}
	ref := e.UltimoOK
	if e.OK {
		ref = &e.Quando
	}
	e.Atrasado = ref == nil || s.Now().Sub(*ref) > LimiteExterno
	return &e, nil
}
