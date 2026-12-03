package web

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/slevenlio27/copy-count/internal/store"
	"github.com/slevenlio27/copy-count/internal/update"
)

type fakeUpdater struct {
	checks, applies int
	err             error
}

func (f *fakeUpdater) Current() string { return "0.3.0" }
func (f *fakeUpdater) Check(ctx context.Context, force bool) update.Info {
	f.checks++
	return update.Info{Enabled: true, Current: "0.3.0", Latest: "0.4.0", Available: true, CanApply: true}
}
func (f *fakeUpdater) Apply(ctx context.Context) (string, error) {
	f.applies++
	return "0.4.0", f.err
}

func TestUpdateAPI(t *testing.T) {
	st, _ := store.Open(":memory:")
	defer st.Close()

	// sin Updater (pruebas, versión de desarrollo): nada que ofrecer
	h := (&Server{St: st}).Handler()
	var info update.Info
	json.Unmarshal(do(t, h, "GET", "/api/update", nil).Body.Bytes(), &info)
	if info.Available || info.Enabled {
		t.Errorf("sin updater: %+v", info)
	}
	if w := do(t, h, "POST", "/api/update/apply", map[string]any{}); w.Code != 400 {
		t.Errorf("apply sin updater: %d", w.Code)
	}

	fu := &fakeUpdater{}
	restarted := make(chan struct{}, 1)
	h = (&Server{St: st, Updater: fu, Restart: func() { restarted <- struct{}{} }}).Handler()
	json.Unmarshal(do(t, h, "GET", "/api/update", nil).Body.Bytes(), &info)
	if !info.Available || info.Latest != "0.4.0" {
		t.Errorf("get: %+v", info)
	}

	// desactivar la comprobación: ya no consulta
	w := do(t, h, "PUT", "/api/update", map[string]any{"enabled": false})
	json.Unmarshal(w.Body.Bytes(), &info)
	if w.Code != 200 || info.Enabled || info.Available {
		t.Errorf("desactivar: %d %+v", w.Code, info)
	}
	before := fu.checks
	do(t, h, "GET", "/api/update", nil)
	if fu.checks != before {
		t.Error("con la comprobación desactivada no debe consultar")
	}
	do(t, h, "PUT", "/api/update", map[string]any{"enabled": true})

	// aplicar: responde y luego reinicia
	w = do(t, h, "POST", "/api/update/apply", map[string]any{})
	if w.Code != 200 || fu.applies != 1 {
		t.Fatalf("apply: %d %s", w.Code, w.Body)
	}
	select {
	case <-restarted:
	case <-time.After(3 * time.Second):
		t.Error("no se reinició")
	}

	// error al aplicar: no reinicia
	fu.err = errors.New("la suma de verificación no coincide")
	w = do(t, h, "POST", "/api/update/apply", map[string]any{})
	if w.Code != 400 {
		t.Errorf("apply con error: %d", w.Code)
	}
	select {
	case <-restarted:
		t.Error("no debe reiniciar si falló")
	case <-time.After(1200 * time.Millisecond):
	}
}

func TestUpdateRequiresAdminForWrites(t *testing.T) {
	st, _ := store.Open(":memory:")
	defer st.Close()
	fu := &fakeUpdater{}
	srv := &Server{St: st, Auth: true, Updater: fu, Restart: func() {}}
	h := srv.Handler()
	// sin sesión y sin usuarios: modo cerrado (hay que crear el administrador)
	if w := do(t, h, "POST", "/api/update/apply", map[string]any{}); w.Code == 200 {
		t.Errorf("apply sin sesión no debe funcionar: %d", w.Code)
	}
	if fu.applies != 0 {
		t.Error("no debió aplicarse")
	}
}
