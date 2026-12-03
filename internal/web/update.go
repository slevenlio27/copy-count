package web

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/slevenlio27/copy-count/internal/update"
)

// Updater comprueba y aplica actualizaciones (lo implementa update.Checker).
type Updater interface {
	Check(ctx context.Context, force bool) update.Info
	Apply(ctx context.Context) (string, error)
	Current() string
}

const settingUpdateCheck = "update_check" // "off" desactiva la consulta a GitHub

func (s *Server) updateEnabled() bool {
	v, _ := s.St.Setting(settingUpdateCheck)
	return v != "off"
}

// getUpdate informa de si hay una versión nueva. ?force=1 ignora la caché.
func (s *Server) getUpdate(w http.ResponseWriter, r *http.Request) {
	if s.Updater == nil {
		ok(w, update.Info{})
		return
	}
	if !s.updateEnabled() {
		ok(w, update.Info{Enabled: false, Current: s.Updater.Current()})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	ok(w, s.Updater.Check(ctx, r.URL.Query().Get("force") == "1"))
}

// putUpdate activa o desactiva la comprobación automática de versiones.
func (s *Server) putUpdate(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Enabled bool `json:"enabled"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&in); err != nil {
		fail(w, 400, "JSON inválido")
		return
	}
	v := "on"
	if !in.Enabled {
		v = "off"
	}
	if err := s.St.SetSetting(settingUpdateCheck, v); err != nil {
		fail(w, 500, err.Error())
		return
	}
	s.getUpdate(w, r)
}

// applyUpdate descarga, verifica e instala la última versión y reinicia el programa.
// Solo administradores (cualquier escritura lo exige).
func (s *Server) applyUpdate(w http.ResponseWriter, r *http.Request) {
	if s.Updater == nil || s.Restart == nil {
		fail(w, 400, "las actualizaciones no están disponibles")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	ver, err := s.Updater.Apply(ctx)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	ok(w, map[string]any{"version": ver, "restarting": true})
	go func() {
		time.Sleep(700 * time.Millisecond) // deja salir la respuesta
		s.Restart()
	}()
}
