package httpapi

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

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
			if err := pki.RegistrarAcesso(r.Context(), s.DB, serial, time.Now()); err != nil {
				s.Log.Warn("registrar acesso do dispositivo", "err", err)
			}
		}
		next.ServeHTTP(w, r)
	})
}

// DispositivoView é um certificado como o cliente mostra em Configurações.
type DispositivoView struct {
	pki.Dispositivo
	// Situacao: ativo, revogado ou expirado.
	Situacao string `json:"situacao"`
	// Atual: é o certificado usado nesta requisição.
	Atual bool `json:"atual"`
}

func (s *Server) rotasDispositivos(mux *http.ServeMux) {
	h := func(pattern string, fn http.HandlerFunc) { mux.Handle(pattern, s.requireAuth(fn)) }
	h("GET /api/dispositivos", s.listarDispositivos)
	h("POST /api/dispositivos/{id}/revogar", s.revogarDispositivo)
}

func (s *Server) listarDispositivos(w http.ResponseWriter, r *http.Request) {
	if s.PKI == nil {
		WriteJSON(w, http.StatusOK, []DispositivoView{})
		return
	}
	ds, err := s.PKI.Listar(r.Context())
	if err != nil {
		s.internal(w, r, err)
		return
	}
	atual := pki.NormalizarSerial(r.Header.Get(hdrSerial))
	agora := time.Now().UTC().Format(time.RFC3339)
	out := make([]DispositivoView, 0, len(ds))
	for _, d := range ds {
		v := DispositivoView{Dispositivo: d, Situacao: "ativo", Atual: atual != "" && pki.NormalizarSerial(d.Serial) == atual}
		switch {
		case d.RevogadoEm != nil:
			v.Situacao = "revogado"
		case d.ExpiraEm < agora:
			v.Situacao = "expirado"
		}
		out = append(out, v)
	}
	WriteJSON(w, http.StatusOK, out)
}

// revogarDispositivo revoga outro dispositivo (ex.: notebook perdido). A API recusa o
// certificado na hora; o nginx passa a recusar no handshake depois de recarregar a CRL.
func (s *Server) revogarDispositivo(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_id", "id inválido")
		return
	}
	if s.PKI == nil {
		WriteError(w, http.StatusConflict, "pki_desativada", "certificados não configurados no servidor")
		return
	}
	var serial string
	if err := s.DB.QueryRowContext(r.Context(), `SELECT serial FROM dispositivo WHERE id = ?`, id).Scan(&serial); err != nil {
		WriteError(w, http.StatusNotFound, "not_found", "dispositivo não encontrado")
		return
	}
	if atual := pki.NormalizarSerial(r.Header.Get(hdrSerial)); atual != "" && atual == pki.NormalizarSerial(serial) {
		WriteError(w, http.StatusConflict, "dispositivo_atual", "não é possível revogar o certificado deste dispositivo por aqui; use outro dispositivo ou a VPS")
		return
	}
	if err := s.PKI.RevogarID(r.Context(), id); err != nil {
		if errors.Is(err, pki.ErrNaoEncontrado) {
			WriteError(w, http.StatusConflict, "ja_revogado", "o certificado já estava revogado")
			return
		}
		s.internal(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) rotasBackup(mux *http.ServeMux) {
	h := func(pattern string, fn http.HandlerFunc) { mux.Handle(pattern, s.requireAuth(fn)) }
	h("GET /api/backup", s.statusBackup)
	h("POST /api/backup", s.executarBackup)
	h("GET /api/backup/arquivo", s.baixarBackup)
}

func (s *Server) statusBackup(w http.ResponseWriter, r *http.Request) {
	out := map[string]any{"ativo": false, "ultimo": nil, "arquivos": []string{}, "externo": nil}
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
	ext, err := s.Backup.UltimoExterno()
	if err != nil {
		s.internal(w, r, err)
		return
	}
	out["externo"] = ext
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
