// Package profiles contiene los perfiles de contadores por fabricante.
// Los datos viven en profiles.json para que cualquiera pueda ampliarlos.
package profiles

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Profile describe cómo leer los contadores de una familia de impresoras.
// Si OIDTotal está vacío se usa el estándar (prtMarkerLifeCount).
type Profile struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Vendor     string   `json:"vendor"`
	Enterprise int      `json:"enterprise,omitempty"` // número de empresa en sysObjectID (1.3.6.1.4.1.N)
	Match      []string `json:"match,omitempty"`      // expresiones sobre sysDescr/modelo; vacío = todo el fabricante
	OIDTotal   string   `json:"oidTotal,omitempty"`
	OIDColor   string   `json:"oidColor,omitempty"`
	OIDMono    string   `json:"oidMono,omitempty"`
	Verified   bool     `json:"verified"`
	Notes      string   `json:"notes,omitempty"`

	res []*regexp.Regexp
}

// StdTotal es prtMarkerLifeCount (Printer-MIB).
const StdTotal = ".1.3.6.1.2.1.43.10.2.1.4.1.1"

//go:embed profiles.json
var raw []byte

var all = mustLoad(raw)

func mustLoad(b []byte) []Profile {
	ps, err := Parse(b)
	if err != nil {
		panic("profiles.json: " + err.Error())
	}
	return ps
}

// Parse lee y valida una lista de perfiles en JSON.
func Parse(b []byte) ([]Profile, error) {
	var ps []Profile
	if err := json.Unmarshal(b, &ps); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for i := range ps {
		p := &ps[i]
		if p.ID == "" || p.Name == "" {
			return nil, fmt.Errorf("perfil %d: faltan id o name", i)
		}
		if seen[p.ID] {
			return nil, fmt.Errorf("id repetido %q", p.ID)
		}
		seen[p.ID] = true
		for _, m := range p.Match {
			re, err := regexp.Compile(m)
			if err != nil {
				return nil, fmt.Errorf("perfil %s: %w", p.ID, err)
			}
			p.res = append(p.res, re)
		}
	}
	return ps, nil
}

// All devuelve todos los perfiles integrados.
func All() []Profile { return append([]Profile(nil), all...) }

// ByID busca un perfil por id.
func ByID(id string) (Profile, bool) {
	for _, p := range all {
		if p.ID == id {
			return p, true
		}
	}
	return Profile{}, false
}

// OIDs devuelve los OID (con punto inicial) del perfil.
func (p Profile) OIDs() (total, color, mono string) {
	total = dot(p.OIDTotal)
	if total == "" {
		total = StdTotal
	}
	return total, dot(p.OIDColor), dot(p.OIDMono)
}

func dot(o string) string {
	o = strings.TrimSpace(o)
	if o != "" && !strings.HasPrefix(o, ".") {
		o = "." + o
	}
	return o
}

// Enterprise extrae el número de empresa de un sysObjectID (1.3.6.1.4.1.N...).
func Enterprise(sysObjectID string) int {
	const pre = "1.3.6.1.4.1."
	s := strings.TrimPrefix(sysObjectID, ".")
	if !strings.HasPrefix(s, pre) {
		return 0
	}
	s = s[len(pre):]
	if i := strings.IndexByte(s, '.'); i >= 0 {
		s = s[:i]
	}
	n, _ := strconv.Atoi(s)
	return n
}

var vendorWords = []struct {
	re *regexp.Regexp
	id string
}{
	{regexp.MustCompile(`(?i)\bepson\b`), "epson-other"},
	{regexp.MustCompile(`(?i)\b(hp|hewlett)\b`), "hp"},
	{regexp.MustCompile(`(?i)\bkyocera\b`), "kyocera"},
	{regexp.MustCompile(`(?i)\bcanon\b`), "canon"},
	{regexp.MustCompile(`(?i)\bxerox\b`), "xerox"},
	{regexp.MustCompile(`(?i)\blexmark\b`), "lexmark"},
	{regexp.MustCompile(`(?i)\bricoh\b`), "ricoh"},
	{regexp.MustCompile(`(?i)\bbrother\b`), "brother"},
}

// Detect elige el perfil según sysObjectID y los textos descriptivos (sysDescr,
// modelo, hrDeviceDescr). Devuelve false si no reconoce la marca.
func Detect(sysObjectID string, texts ...string) (Profile, bool) {
	text := strings.Join(texts, " ")
	if ent := Enterprise(sysObjectID); ent != 0 {
		for _, p := range all {
			if p.Enterprise == ent && p.matches(text) {
				return p, true
			}
		}
	}
	// Sin sysObjectID útil: se intenta por nombre del fabricante.
	for _, w := range vendorWords {
		if w.re.MatchString(text) {
			ent := 0
			if p, ok := ByID(w.id); ok {
				ent = p.Enterprise
			}
			for _, p := range all {
				if p.Enterprise == ent && p.matches(text) {
					return p, true
				}
			}
		}
	}
	return Profile{}, false
}

func (p Profile) matches(text string) bool {
	if len(p.res) == 0 {
		return true
	}
	for _, re := range p.res {
		if re.MatchString(text) {
			return true
		}
	}
	return false
}

// Check valida que color + B/N ≈ total (tolerancia del 2 %, mínimo 2 páginas).
// Si no se puede comprobar (falta algún valor) devuelve true.
func Check(total, color, mono *int64) bool {
	if total == nil || color == nil || mono == nil {
		return true
	}
	diff := *color + *mono - *total
	if diff < 0 {
		diff = -diff
	}
	tol := *total / 50
	if tol < 2 {
		tol = 2
	}
	return diff <= tol
}
