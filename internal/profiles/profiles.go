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
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Vendor      string   `json:"vendor"`
	Enterprise  int      `json:"enterprise,omitempty"` // número de empresa en sysObjectID (1.3.6.1.4.1.N)
	Aliases     []string `json:"aliases,omitempty"`    // expresiones para reconocer la marca por texto si sysObjectID no sirve
	Match       []string `json:"match,omitempty"`      // expresiones sobre sysDescr/modelo; vacío = todo el fabricante
	OIDTotal    string   `json:"oidTotal,omitempty"`
	OIDColor    string   `json:"oidColor,omitempty"`
	OIDMono     string   `json:"oidMono,omitempty"`
	Verified    bool     `json:"verified"`
	Notes       string   `json:"notes,omitempty"`
	Contributor string   `json:"contributor,omitempty"` // quién verificó el perfil (usuario de GitHub, opcional)

	res, aliasRes []*regexp.Regexp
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
		if err := p.validate(); err != nil {
			return nil, err
		}
		for _, a := range p.Aliases {
			re, err := regexp.Compile(a)
			if err != nil {
				return nil, fmt.Errorf("perfil %s: %w", p.ID, err)
			}
			p.aliasRes = append(p.aliasRes, re)
		}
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
	// Sin sysObjectID útil: se intenta por el nombre del fabricante.
	for _, p := range all {
		for _, re := range p.aliasRes {
			if re.MatchString(text) && p.matches(text) {
				return p, true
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

var (
	idRe  = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	oidRe = regexp.MustCompile(`^\.?[0-9]+(\.[0-9]+){5,}$`)
)

// validate aplica las reglas que debe cumplir todo perfil, incluidos los de la comunidad.
func (p Profile) validate() error {
	if !idRe.MatchString(p.ID) {
		return fmt.Errorf("perfil %q: el id debe ser minúsculas, números y guiones", p.ID)
	}
	for name, o := range map[string]string{"oidTotal": p.OIDTotal, "oidColor": p.OIDColor, "oidMono": p.OIDMono} {
		if o != "" && !oidRe.MatchString(o) {
			return fmt.Errorf("perfil %s: %s no es un OID numérico válido (%q)", p.ID, name, o)
		}
	}
	if (p.OIDColor == "") != (p.OIDMono == "") {
		return fmt.Errorf("perfil %s: oidColor y oidMono deben ir juntos", p.ID)
	}
	if p.OIDColor != "" && (p.OIDColor == p.OIDMono || p.OIDColor == p.OIDTotal || p.OIDMono == p.OIDTotal) {
		return fmt.Errorf("perfil %s: los OID de total, color y B/N deben ser distintos", p.ID)
	}
	if p.Verified && p.ID != "generic" && p.OIDColor == "" && p.OIDTotal == "" {
		return fmt.Errorf("perfil %s: no puede estar verificado sin OID propios", p.ID)
	}
	if p.Verified && strings.TrimSpace(p.Notes) == "" {
		return fmt.Errorf("perfil %s: un perfil verificado debe explicar en notes cómo se verificó", p.ID)
	}
	if p.Enterprise < 0 {
		return fmt.Errorf("perfil %s: enterprise inválido", p.ID)
	}
	return nil
}
