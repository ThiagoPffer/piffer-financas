package httpapi

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"

	"github.com/ThiagoPffer/piffer-financas/api/internal/backup"
	"github.com/ThiagoPffer/piffer-financas/api/internal/pki"
)

// Cabeçalhos definidos pelo nginx depois de validar o certificado do cliente
// (proxy_set_header sobrescreve o que vier do cliente).
const (
	hdrVerify = "X-Client-Verify"
	hdrSerial = "X-Client-Serial"
)

// dispositivo é a 2ª checagem do mTLS: exige o certificado validado pelo nginx
// (se configurado) e recusa seriais revogados mesmo que o nginx ainda não tenha
// recarregado a CRL. /api/health fica livre para o healthcheck do Docker.
func (s *Server) dispositivo(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/health" {
			next.ServeHTTP(w, r)
			return
		}
		if s.ExigirMTLS && r.Header.Get(hdrVerify) != "SUCCESS" {
			WriteError(w, http.StatusForbidden, "certificado", "certificado de dispositivo ausente ou inválido")
			return
		}
		if serial := r.Header.Get(hdrSerial); serial != "" {
			rev, err := pki.Revogado(r.Context(), s.DB, serial)
			if err != nil {
				s.internal(w, r, err)
				return
			}
			if rev {
				WriteError(w, http.StatusForbidden, "certificado", "certificado de dispositivo revogado")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) rotasBackup(mux *http.ServeMux) {
	h := func(pattern string, fn http.HandlerFunc) { mux.Handle(pattern, s.requireAuth(fn)) }
	h("GET /api/backup", s.statusBackup)
	h("POST /api/backup", s.executarBackup)
	h("GET /api/backup/arquivo", s.baixarBackup)
}

func (s *Server) statusBackup(w http.ResponseWriter, r *http.Request) {
	out := map[string]any{"ativo": false, "ultimo": nil, "arquivos": []string{}}
	if s.Backup == nil || s.Backup.Dir == "" {
		WriteJSON(w, http.StatusOK, out)
		return
	}
	out["ativo"] = true
	u, err := s.Backup.Ultimo(r.Context())
	if err != nil {
		s.internal(w, r, err)
		return
	}
	out["ultimo"] = u
	fs, err := s.Backup.Arquivos()
	if err != nil {
		s.internal(w, r, err)
		return
	}
	out["arquivos"] = fs
	WriteJSON(w, http.StatusOK, out)
}

func (s *Server) executarBackup(w http.ResponseWriter, r *http.Request) {
	if s.Backup == nil {
		WriteError(w, http.StatusConflict, "backup_desativado", backup.ErrDesativado.Error())
		return
	}
	reg, err := s.Backup.Executar(r.Context())
	if errors.Is(err, backup.ErrDesativado) {
		WriteError(w, http.StatusConflict, "backup_desativado", err.Error())
		return
	}
	if err != nil {
		s.Log.Error("backup manual falhou", "err", err)
		WriteError(w, http.StatusInternalServerError, "backup_falhou", "o backup falhou: "+reg.Erro)
		return
	}
	WriteJSON(w, http.StatusCreated, reg)
}

// baixarBackup envia uma cópia guardada (?nome=, padrão a mais recente).
func (s *Server) baixarBackup(w http.ResponseWriter, r *http.Request) {
	if s.Backup == nil || s.Backup.Dir == "" {
		WriteError(w, http.StatusConflict, "backup_desativado", backup.ErrDesativado.Error())
		return
	}
	nome := r.URL.Query().Get("nome")
	if nome == "" {
		fs, err := s.Backup.Arquivos()
		if err != nil {
			s.internal(w, r, err)
			return
		}
		if len(fs) == 0 {
			WriteError(w, http.StatusNotFound, "not_found", "nenhum backup guardado ainda")
			return
		}
		nome = fs[0]
	}
	p, err := s.Backup.Caminho(nome)
	if errors.Is(err, os.ErrNotExist) {
		WriteError(w, http.StatusNotFound, "not_found", "backup não encontrado")
		return
	}
	if err != nil {
		s.internal(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.sqlite3")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filepath.Base(p)+`"`)
	http.ServeFile(w, r, p)
}
