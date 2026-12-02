package web

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"

	"github.com/slevenlio27/copy-count/internal/store"
)

// downloadBackup entrega una copia consistente de la base de datos (incluye cuentas y
// contraseñas con hash, por eso solo la puede pedir un administrador).
func (s *Server) downloadBackup(w http.ResponseWriter, r *http.Request) {
	dir, err := os.MkdirTemp("", "copy-count-backup-")
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	defer os.RemoveAll(dir)
	tmp := filepath.Join(dir, "copy-count.db")
	if err := s.St.Backup(tmp); err != nil {
		fail(w, 500, err.Error())
		return
	}
	f, err := os.Open(tmp)
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	defer f.Close()
	st, _ := f.Stat()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="copy-count-`+s.now().Format("2006-01-02")+`.db"`)
	w.Header().Set("Content-Length", strconv.FormatInt(st.Size(), 10))
	w.Header().Set("Cache-Control", "no-store")
	io.Copy(w, f)
}

// uploadRestore valida la copia subida y la deja pendiente: se aplica al reiniciar Copy Count.
func (s *Server) uploadRestore(w http.ResponseWriter, r *http.Request) {
	if s.DBPath == "" {
		fail(w, 400, "restaurar no está disponible en este modo")
		return
	}
	body := http.MaxBytesReader(w, r.Body, 512<<20)
	tmp := s.DBPath + ".subida-tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	_, err = io.Copy(f, body)
	f.Close()
	if err != nil {
		os.Remove(tmp)
		fail(w, 400, "no se pudo recibir el archivo (máximo 512 MB)")
		return
	}
	info, err := store.Verify(tmp)
	if err != nil {
		os.Remove(tmp)
		fail(w, 400, "la copia no es válida: "+err.Error())
		return
	}
	if err := os.Rename(tmp, store.PendingRestorePath(s.DBPath)); err != nil {
		os.Remove(tmp)
		fail(w, 500, err.Error())
		return
	}
	ok(w, map[string]any{"pending": true, "printers": info.Printers, "readings": info.Readings, "users": info.Users})
}

// cancelRestore descarta una restauración pendiente.
func (s *Server) cancelRestore(w http.ResponseWriter, r *http.Request) {
	if s.DBPath != "" {
		os.Remove(store.PendingRestorePath(s.DBPath))
	}
	ok(w, map[string]bool{"pending": false})
}
