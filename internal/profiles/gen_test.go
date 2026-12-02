package profiles

import (
	"os"
	"strings"
	"testing"
)

func loadWalk(t *testing.T) ([]Entry, Hints) {
	t.Helper()
	b, err := os.ReadFile("testdata/epson.walk")
	if err != nil {
		t.Fatal(err)
	}
	es, err := ParseWalk(strings.NewReader(string(b)))
	if err != nil {
		t.Fatal(err)
	}
	return es, ParseHints(string(b))
}

func TestSuggestEpsonConHoja(t *testing.T) {
	es, h := loadWalk(t)
	if h.Color == nil || *h.Color != 370 || *h.Mono != 537 {
		t.Fatalf("hints mal leídos: %+v", h)
	}
	s, err := Suggest(es, h)
	if err != nil {
		t.Fatal(err)
	}
	if s.Total == nil || *s.Total != 907 {
		t.Fatalf("total: %v", s.Total)
	}
	p := s.Profile
	if p.OIDColor != "1.3.6.1.4.1.1248.1.2.2.27.1.1.3.1.1" || p.OIDMono != "1.3.6.1.4.1.1248.1.2.2.27.1.1.4.1.1" {
		t.Fatalf("OID: color=%s mono=%s (candidatos %+v)", p.OIDColor, p.OIDMono, s.Candidates)
	}
	if !p.Verified || p.Enterprise != 1248 || p.ID != "epson" {
		t.Fatalf("perfil: %+v", p)
	}
}

func TestSuggestSinHojaAdvierte(t *testing.T) {
	es, _ := loadWalk(t)
	s, err := Suggest(es, Hints{})
	if err != nil {
		t.Fatal(err)
	}
	if s.Profile.Verified {
		t.Fatal("sin hoja de uso no puede quedar verificado")
	}
	if len(s.Warnings) == 0 {
		t.Fatal("debe advertir")
	}
}

func TestSuggestValoresQueNoCoinciden(t *testing.T) {
	es, _ := loadWalk(t)
	c, m := int64(1), int64(2)
	s, err := Suggest(es, Hints{Color: &c, Mono: &m})
	if err != nil {
		t.Fatal(err)
	}
	if s.Profile.Verified || s.Profile.OIDColor != "" || len(s.Warnings) == 0 {
		t.Fatalf("no debe verificar: %+v", s)
	}
}

func TestParseWalkInvalido(t *testing.T) {
	if _, err := ParseWalk(strings.NewReader("hola\nmundo")); err == nil {
		t.Fatal("debe fallar")
	}
	if _, err := Suggest([]Entry{{OID: "1.3.6.1.2.1.1.1.0", Value: "x"}}, Hints{}); err == nil {
		t.Fatal("sin total debe fallar")
	}
}
