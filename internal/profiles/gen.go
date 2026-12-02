package profiles

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Entry es una línea de un snmpwalk.
type Entry struct {
	OID   string // sin punto inicial, numérico: 1.3.6.1...
	Type  string // INTEGER, Counter32, STRING, OID...
	Value string
}

// Hints son datos que da quien contribuye. Si indica los contadores de color y
// B/N que muestra la propia impresora (hoja de uso), el perfil se puede
// identificar sin ambigüedad.
type Hints struct {
	ID     string
	Name   string
	Vendor string
	Color  *int64
	Mono   *int64
}

// Candidate es un posible par de OID de color y B/N.
type Candidate struct {
	OIDColor string `json:"oidColor"`
	OIDMono  string `json:"oidMono"`
	Color    int64  `json:"color"`
	Mono     int64  `json:"mono"`
	Reason   string `json:"reason"`
}

// Suggestion es el resultado de analizar un snmpwalk.
type Suggestion struct {
	Profile    Profile     `json:"profile"`
	Total      *int64      `json:"total"`
	Model      string      `json:"model"`
	Candidates []Candidate `json:"candidates"`
	Warnings   []string    `json:"warnings"`
}

var lineRe = regexp.MustCompile(`^(\S+) = (?:([A-Za-z0-9-]+): ?)?(.*)$`)

func normOID(s string) (string, bool) {
	s = strings.TrimPrefix(s, ".")
	if strings.HasPrefix(s, "iso.") {
		s = "1." + s[4:]
	}
	if s == "" || s[0] < '0' || s[0] > '9' {
		return "", false
	}
	return s, true
}

// ParseWalk lee la salida de `snmpwalk -On` (o la de net-snmp con "iso.…").
// Ignora líneas vacías y comentarios (#). Falla si no reconoce ninguna línea.
func ParseWalk(r io.Reader) ([]Entry, error) {
	var out []Entry
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	bad := 0
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		m := lineRe.FindStringSubmatch(line)
		if m == nil {
			bad++
			continue
		}
		oid, ok := normOID(m[1])
		if !ok {
			bad++
			continue
		}
		v := strings.TrimSpace(m[3])
		if m[2] == "OID" {
			v, _ = normOID(v)
		}
		out = append(out, Entry{OID: oid, Type: m[2], Value: strings.Trim(v, `"`)})
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, errors.New("no se reconoció ninguna línea; usa `snmpwalk -v2c -c public -On IP 1.3.6.1.2.1.43` y `… 1.3.6.1.4.1`")
	}
	return out, nil
}

// ParseHints lee la línea "# hints: id=epson color=370 mono=537" de un volcado (si existe).
func ParseHints(walk string) Hints {
	var h Hints
	for _, line := range strings.Split(walk, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "# hints:") {
			continue
		}
		for _, kv := range strings.Fields(strings.TrimPrefix(line, "# hints:")) {
			k, v, _ := strings.Cut(kv, "=")
			switch k {
			case "id":
				h.ID = v
			case "name":
				h.Name = strings.ReplaceAll(v, "_", " ")
			case "vendor":
				h.Vendor = v
			case "color", "mono":
				if n, err := strconv.ParseInt(v, 10, 64); err == nil {
					if k == "color" {
						h.Color = &n
					} else {
						h.Mono = &n
					}
				}
			}
		}
	}
	return h
}

func isCounter(t string) bool {
	switch t {
	case "Counter32", "Counter64", "Gauge32", "INTEGER", "Unsigned32":
		return true
	}
	return false
}

func counterRank(t string) int { // prefiere contadores reales a enteros genéricos
	if t == "Counter32" || t == "Counter64" {
		return 0
	}
	return 1
}

func commonPrefix(a, b string) int {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	n := 0
	for n < len(pa) && n < len(pb) && pa[n] == pb[n] {
		n++
	}
	return n
}

var slugRe = regexp.MustCompile(`[^a-z0-9]+`)

func slug(s string) string {
	return strings.Trim(slugRe.ReplaceAllString(strings.ToLower(s), "-"), "-")
}

func parseInt(s string) (int64, bool) {
	n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	return n, err == nil
}

type counter struct {
	oid string
	val int64
	typ string
}

// Suggest analiza un snmpwalk y propone un perfil. No inventa nada: si no puede
// identificar los OID de color y B/N, lo dice en Warnings y deja el perfil solo con el total.
func Suggest(entries []Entry, h Hints) (Suggestion, error) {
	var s Suggestion
	byOID := map[string]Entry{}
	for _, e := range entries {
		byOID[e.OID] = e
	}
	if e, ok := byOID["1.3.6.1.2.1.43.10.2.1.4.1.1"]; ok {
		if n, ok := parseInt(e.Value); ok {
			s.Total = &n
		}
	}
	if s.Total == nil {
		return s, errors.New("el volcado no incluye el contador total estándar (1.3.6.1.2.1.43.10.2.1.4.1.1); haz también snmpwalk de 1.3.6.1.2.1.43")
	}
	// Empresa: del sysObjectID si está, si no del OID propietario más frecuente.
	ent := 0
	if e, ok := byOID["1.3.6.1.2.1.1.2.0"]; ok {
		ent = Enterprise(e.Value)
	}
	if ent == 0 {
		count := map[int]int{}
		for _, e := range entries {
			if n := Enterprise(e.OID); n != 0 {
				count[n]++
			}
		}
		best := 0
		for n, c := range count {
			if c > best {
				ent, best = n, c
			}
		}
	}
	// Modelo y nombre del fabricante.
	for _, oid := range []string{"1.3.6.1.4.1.1248.1.1.3.1.3.8.0", "1.3.6.1.2.1.25.3.2.1.3.1", "1.3.6.1.2.1.1.1.0"} {
		if e, ok := byOID[oid]; ok && e.Value != "" {
			s.Model = e.Value
			break
		}
	}
	vendor := h.Vendor
	if vendor == "" {
		for _, p := range all {
			if p.Enterprise == ent && p.Vendor != "" {
				vendor = p.Vendor
				break
			}
		}
	}
	if vendor == "" {
		s.Warnings = append(s.Warnings, "No se pudo deducir el fabricante; indícalo con el campo «fabricante».")
	}

	// Candidatos de contadores propietarios.
	var cs []counter
	prefix := ""
	if ent != 0 {
		prefix = fmt.Sprintf("1.3.6.1.4.1.%d.", ent)
	}
	for _, e := range entries {
		if prefix != "" && !strings.HasPrefix(e.OID, prefix) || !isCounter(e.Type) {
			continue
		}
		if n, ok := parseInt(e.Value); ok && n >= 0 {
			cs = append(cs, counter{e.OID, n, e.Type})
		}
	}
	p := Profile{ID: h.ID, Name: h.Name, Vendor: vendor, Enterprise: ent}
	if p.ID == "" {
		p.ID = slug(vendor + " " + s.Model)
	}
	if p.Name == "" {
		p.Name = strings.TrimSpace(vendor + " " + s.Model)
	}
	if s.Model != "" {
		p.Match = []string{`(?i)\b` + regexp.QuoteMeta(firstToken(s.Model)) + `\b`}
	}
	if vendor != "" {
		p.Aliases = []string{`(?i)\b` + regexp.QuoteMeta(strings.ToLower(vendor)) + `\b`}
	}
	p.Notes = "Generado automáticamente de un snmpwalk."

	switch {
	case h.Color != nil && h.Mono != nil:
		tt, tc, tm := *s.Total, *h.Color, *h.Mono
		if !Check(&tt, &tc, &tm) {
			s.Warnings = append(s.Warnings, fmt.Sprintf("Color (%d) + B/N (%d) no suman el total (%d); revisa que los valores sean de la misma hoja de uso que el volcado.", tc, tm, tt))
			break
		}
		s.Candidates = withHints(cs, *h.Color, *h.Mono)
		if len(s.Candidates) == 0 {
			s.Warnings = append(s.Warnings, fmt.Sprintf("Ningún par de contadores coincide con color=%d y B/N=%d. Revisa los valores de la hoja de uso o vuelve a hacer el volcado justo después de imprimirla.", *h.Color, *h.Mono))
		}
	case h.Color != nil || h.Mono != nil:
		s.Warnings = append(s.Warnings, "Indica color y B/N juntos para poder identificarlos.")
	default:
		s.Candidates = bySum(cs, *s.Total)
		s.Warnings = append(s.Warnings, "Sin los contadores de la hoja de uso no se puede saber cuál OID es color y cuál B/N: el orden de cada par es una suposición. Vuelve a ejecutar con color y B/N.")
	}
	if len(s.Candidates) > 0 {
		c := s.Candidates[0]
		p.OIDColor, p.OIDMono = c.OIDColor, c.OIDMono
		tt, tc, tm := *s.Total, c.Color, c.Mono
		if h.Color != nil && h.Mono != nil && Check(&tt, &tc, &tm) {
			p.Verified = true
			p.Notes = fmt.Sprintf("Contadores identificados con los valores de la hoja de uso (color %d, B/N %d; total %d).", c.Color, c.Mono, *s.Total)
		}
		if len(s.Candidates) > 1 {
			s.Warnings = append(s.Warnings, fmt.Sprintf("Hay %d pares posibles; se eligió el mejor clasificado. Prueba el perfil imprimiendo y comparando.", len(s.Candidates)))
		}
	}
	s.Profile = p
	return s, nil
}

func firstToken(m string) string {
	f := strings.Fields(m)
	if len(f) == 0 {
		return m
	}
	return f[0]
}

func rank(c *Candidate, ct, mt string) {
	c.Reason = fmt.Sprintf("prefijo común de %d niveles", commonPrefix(c.OIDColor, c.OIDMono))
	_ = ct
	_ = mt
}

func sortCandidates(out []Candidate, types map[string]string) {
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		ra := counterRank(types[a.OIDColor]) + counterRank(types[a.OIDMono])
		rb := counterRank(types[b.OIDColor]) + counterRank(types[b.OIDMono])
		if ra != rb {
			return ra < rb
		}
		la, lb := len(strings.Split(a.OIDColor, ".")) == len(strings.Split(a.OIDMono, ".")), len(strings.Split(b.OIDColor, ".")) == len(strings.Split(b.OIDMono, "."))
		if la != lb {
			return la
		}
		pa, pb := commonPrefix(a.OIDColor, a.OIDMono), commonPrefix(b.OIDColor, b.OIDMono)
		if pa != pb {
			return pa > pb
		}
		return a.OIDColor < b.OIDColor
	})
}

func typesOf(cs []counter) map[string]string {
	m := map[string]string{}
	for _, c := range cs {
		m[c.oid] = c.typ
	}
	return m
}

func withHints(cs []counter, color, mono int64) []Candidate {
	var out []Candidate
	for _, a := range cs {
		if a.val != color {
			continue
		}
		for _, b := range cs {
			if b.val == mono && b.oid != a.oid {
				c := Candidate{OIDColor: a.oid, OIDMono: b.oid, Color: color, Mono: mono}
				rank(&c, a.typ, b.typ)
				out = append(out, c)
			}
		}
	}
	sortCandidates(out, typesOf(cs))
	return capN(out)
}

func bySum(cs []counter, total int64) []Candidate {
	var out []Candidate
	for i, a := range cs {
		if a.val == 0 || counterRank(a.typ) != 0 {
			continue
		}
		for _, b := range cs[i+1:] {
			if b.val == 0 || counterRank(b.typ) != 0 || a.oid == b.oid {
				continue
			}
			ta, tb, tt := a.val, b.val, total
			if !Check(&tt, &ta, &tb) || ta+tb != tt || commonPrefix(a.oid, b.oid) < 8 {
				continue
			}
			c := Candidate{OIDColor: a.oid, OIDMono: b.oid, Color: a.val, Mono: b.val}
			rank(&c, a.typ, b.typ)
			out = append(out, c)
		}
	}
	sortCandidates(out, typesOf(cs))
	return capN(out)
}

func capN(c []Candidate) []Candidate {
	if len(c) > 10 {
		return c[:10]
	}
	return c
}

// JSON devuelve el perfil sugerido como JSON listo para pegar en profiles.json.
func (s Suggestion) JSON() string {
	b, _ := json.MarshalIndent(s.Profile, "", "  ")
	return string(b)
}
