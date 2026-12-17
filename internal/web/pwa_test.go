package web

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/slevenlio27/copy-count/internal/store"
)

func TestPWAAssets(t *testing.T) {
	st, _ := store.Open(":memory:")
	defer st.Close()
	// Con auth activa y sin sesión: los archivos de la app deben servirse sin login
	// (el navegador los pide sin cookies) y la API seguir protegida.
	srv := &Server{St: st, Auth: true}
	h := srv.Handler()

	m := do(t, h, "GET", "/manifest.webmanifest", nil)
	if m.Code != 200 || !strings.HasPrefix(m.Header().Get("Content-Type"), "application/manifest+json") {
		t.Fatalf("manifiesto: %d %q", m.Code, m.Header().Get("Content-Type"))
	}
	var man struct {
		Icons []struct{ Src, Sizes, Purpose string }
	}
	if err := json.Unmarshal(m.Body.Bytes(), &man); err != nil {
		t.Fatal(err)
	}
	var raw map[string]any
	_ = json.Unmarshal(m.Body.Bytes(), &raw)
	if raw["display"] != "standalone" || raw["start_url"] != "/" || raw["name"] == "" {
		t.Errorf("manifiesto incompleto: %v", raw)
	}
	var has192, has512, maskable bool
	for _, ic := range man.Icons {
		if ic.Sizes == "192x192" {
			has192 = true
		}
		if ic.Sizes == "512x512" {
			has512 = true
		}
		if ic.Purpose == "maskable" {
			maskable = true
		}
		if r := do(t, h, "GET", ic.Src, nil); r.Code != 200 {
			t.Errorf("icono %s: %d", ic.Src, r.Code)
		}
	}
	if !has192 || !has512 || !maskable {
		t.Error("faltan iconos 192, 512 o maskable")
	}
	if r := do(t, h, "GET", "/icons/apple-touch-icon.png", nil); r.Code != 200 {
		t.Errorf("apple-touch-icon: %d", r.Code)
	}

	sw := do(t, h, "GET", "/sw.js", nil)
	if sw.Code != 200 || sw.Header().Get("Cache-Control") != "no-cache" || !strings.Contains(sw.Header().Get("Content-Type"), "javascript") {
		t.Fatalf("sw.js: %d %v", sw.Code, sw.Header())
	}
	if !strings.Contains(sw.Body.String(), "'/api/'") {
		t.Error("el service worker debe excluir /api/ de la caché")
	}

	idx := do(t, h, "GET", "/", nil).Body.String()
	for _, want := range []string{`rel="manifest"`, `viewport-fit=cover`, `name="theme-color"`, `apple-touch-icon`, `serviceWorker`} {
		if !strings.Contains(idx, want) {
			t.Errorf("index.html sin %s", want)
		}
	}
	if strings.Contains(idx, "user-scalable") || strings.Contains(idx, "maximum-scale") {
		t.Error("no se debe desactivar el zoom")
	}
}
