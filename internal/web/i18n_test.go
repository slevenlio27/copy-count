package web

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/slevenlio27/copy-count/internal/store"
)

// langs son los idiomas del panel además del español (idioma base, sin archivo).
// Para añadir uno: lang/XX.json, su nombre en LANGS de static/i18n.js y aquí.
var langs = []string{"en", "pt", "fr"}

func TestLangFiles(t *testing.T) {
	st, _ := store.Open(":memory:")
	defer st.Close()
	h := (&Server{St: st}).Handler()
	var en map[string]string
	for _, l := range langs {
		w := do(t, h, "GET", "/lang/"+l+".json", nil)
		if w.Code != 200 {
			t.Fatalf("%s: %d", l, w.Code)
		}
		var m map[string]string
		if err := json.Unmarshal(w.Body.Bytes(), &m); err != nil {
			t.Fatalf("%s: %v", l, err)
		}
		if l == "en" {
			en = m
		}
		if len(m) < 250 {
			t.Errorf("%s: solo %d textos", l, len(m))
		}
		for k, v := range m {
			if strings.TrimSpace(v) == "" {
				t.Errorf("%s: traducción vacía de %q", l, k)
			}
			if strings.Count(v, "{}") > strings.Count(k, "{}") {
				t.Errorf("%s: %q tiene más {} que el original", l, v)
			}
		}
	}
	// El inglés debe ser el más completo; los demás idiomas no deben dejar sin traducir lo que el inglés sí tiene.
	for _, l := range langs[1:] {
		w := do(t, h, "GET", "/lang/"+l+".json", nil)
		var m map[string]string
		json.Unmarshal(w.Body.Bytes(), &m)
		for k := range en {
			if _, ok := m[k]; !ok {
				t.Errorf("%s: falta la traducción de %q", l, k)
			}
		}
	}
	js := do(t, h, "GET", "/i18n.js", nil).Body.String()
	for _, l := range append([]string{"es"}, langs...) {
		if !regexp.MustCompile(`\b` + l + `: '`).MatchString(js) {
			t.Errorf("i18n.js no declara el idioma %s", l)
		}
	}
	idx := do(t, h, "GET", "/", nil)
	if idx.Code != http.StatusOK || !strings.Contains(idx.Body.String(), `id="lang"`) || !strings.Contains(idx.Body.String(), "/i18n.js") {
		t.Error("el panel debe cargar i18n.js y tener el selector de idioma")
	}
}
