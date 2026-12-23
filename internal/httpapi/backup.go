// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package httpapi

// Backups do banco: listar, fazer, baixar, apagar, configurar e restaurar. Só
// com a chave global: quem tem um backup pode assumir as conexões.

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"inova-conecta-go/internal/backup"
)

const (
	backupTimeout = 30 * time.Minute
	backupMaxSize = 8 << 30
	// backupKeyHeader leva a TOKEN_ENCRYPTION_KEY do servidor de origem.
	backupKeyHeader = "X-Backup-Key"
)

// SetBackups liga os backups.
func (s *Server) SetBackups(b *backup.Service) { s.backups = b }

func (s *Server) registerBackup(route func(string, access, http.HandlerFunc)) {
	on := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if s.backups == nil {
				writeError(w, http.StatusNotImplemented, "backup indisponível")
				return
			}
			// Arquivo grande: sem os prazos curtos do servidor.
			c := http.NewResponseController(w)
			_ = c.SetReadDeadline(time.Now().Add(backupTimeout))
			_ = c.SetWriteDeadline(time.Now().Add(backupTimeout))
			h(w, r)
		}
	}
	route("GET /server/backups", globalOnly, on(s.backupStatus))
	route("POST /server/backups", globalOnly, on(s.createBackup))
	route("PUT /server/backups/settings", globalOnly, on(s.saveBackupSettings))
	route("GET /server/backups/{name}", globalOnly, on(s.downloadBackup))
	route("DELETE /server/backups/{name}", globalOnly, on(s.deleteBackup))
	route("POST /server/backups/restore", globalOnly, on(s.stageRestore))
	route("DELETE /server/backups/restore", globalOnly, on(s.cancelRestore))
	route("POST /server/backups/restore/confirm", globalOnly, on(s.confirmRestore))
	route("POST /server/connections/resume", globalOnly, s.resumeConnections)
}

func (s *Server) backupError(w http.ResponseWriter, err error) {
	var invalid backup.InvalidError
	var tooBig *http.MaxBytesError
	switch {
	case errors.As(err, &invalid), errors.Is(err, backup.ErrNotBackup), errors.Is(err, backup.ErrCorrupt):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.As(err, &tooBig):
		writeError(w, http.StatusRequestEntityTooLarge, "arquivo grande demais")
	case errors.Is(err, backup.ErrWrongKey):
		// O painel pede a chave de origem ao ver este código.
		writeError(w, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, backup.ErrNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, backup.ErrBusy), errors.Is(err, backup.ErrNoUpload), errors.Is(err, backup.ErrSchema):
		writeError(w, http.StatusConflict, err.Error())
	default:
		s.log.Error("erro no backup", "erro", err)
		writeError(w, http.StatusInternalServerError, "falha no backup: veja os logs do servidor")
	}
}

type backupView struct {
	backup.Status
	Paused bool `json:"paused"`
}

func (s *Server) backupStatus(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	st, err := s.backups.Status(ctx, r.URL.Query().Get("s3") == "1")
	if err != nil {
		s.backupError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, backupView{Status: st, Paused: s.sessions.Paused()})
}

func (s *Server) createBackup(w http.ResponseWriter, r *http.Request) {
	var in struct {
		// Move: para as conexões antes (mudança de servidor).
		Move bool `json:"move"`
	}
	if r.ContentLength != 0 && !readJSON(w, r, &in) {
		return
	}
	// O backup termina mesmo se o navegador desistir de esperar.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), backupTimeout)
	defer cancel()
	kind := backup.KindManual
	if in.Move {
		kind = backup.KindMove
		if _, err := s.sessions.Pause(ctx); err != nil {
			s.fail(w, err)
			return
		}
	}
	item, err := s.backups.Create(ctx, kind)
	if err != nil {
		if in.Move { // sem backup não há mudança: volta como estava
			_ = s.sessions.Resume(ctx)
		}
		s.backupError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (s *Server) saveBackupSettings(w http.ResponseWriter, r *http.Request) {
	var in struct {
		backup.Settings
		SecretKey string `json:"s3SecretKey"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if err := s.backups.SaveSettings(ctx, in.Settings, strings.TrimSpace(in.SecretKey)); err != nil {
		s.backupError(w, err)
		return
	}
	s.log.Info("configuração do backup trocada", "ligado", in.Enabled, "horario", in.Time, "s3", in.S3.Enabled)
	s.backupStatus(w, r)
}

func (s *Server) downloadBackup(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	body, size, err := s.backups.Open(r.Context(), name)
	if err != nil {
		s.backupError(w, err)
		return
	}
	defer body.Close()
	s.log.Warn("backup baixado", "arquivo", name)
	h := w.Header()
	h.Set("Content-Type", "application/octet-stream")
	h.Set("Content-Disposition", `attachment; filename="`+name+`"`) // nome conferido em Open
	h.Set("Cache-Control", "no-store")
	if size > 0 {
		h.Set("Content-Length", strconv.FormatInt(size, 10))
	}
	_, _ = io.Copy(w, body)
}

func (s *Server) deleteBackup(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if err := s.backups.Delete(r.Context(), name); err != nil {
		s.backupError(w, err)
		return
	}
	s.log.Warn("backup apagado", "arquivo", name)
	w.WriteHeader(http.StatusNoContent)
}

// stageRestore recebe o arquivo no corpo (application/octet-stream) ou, em JSON,
// o nome de um backup guardado. Só confere: nada muda até confirmar.
func (s *Server) stageRestore(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimSpace(r.Header.Get(backupKeyHeader))
	var m backup.Manifest
	var err error
	if strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		var in struct {
			Name string `json:"name"`
		}
		if json.NewDecoder(io.LimitReader(r.Body, 4<<10)).Decode(&in) != nil {
			writeError(w, http.StatusBadRequest, "JSON inválido")
			return
		}
		m, err = s.backups.StageSaved(r.Context(), in.Name, key)
	} else {
		m, err = s.backups.Stage(r.Context(), http.MaxBytesReader(w, r.Body, backupMaxSize), key)
	}
	if err != nil {
		s.backupError(w, err)
		return
	}
	current, err := s.repo.List(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"backup": m, "currentConnections": len(current)})
}

func (s *Server) cancelRestore(w http.ResponseWriter, _ *http.Request) {
	if err := s.backups.Cancel(); err != nil {
		s.backupError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) confirmRestore(w http.ResponseWriter, r *http.Request) {
	if s.restart == nil {
		writeError(w, http.StatusNotImplemented, "reinício indisponível")
		return
	}
	m, err := s.backups.Confirm()
	if err != nil {
		s.backupError(w, err)
		return
	}
	s.log.Warn("restauração de backup confirmada", "feito_em", m.CreatedAt, "conexoes", m.Connections)
	s.restartServer(w, r)
}

func (s *Server) resumeConnections(w http.ResponseWriter, r *http.Request) {
	if err := s.sessions.Resume(r.Context()); err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"paused": false})
}
