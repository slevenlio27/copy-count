package profiles

import "testing"

func ip(n int64) *int64 { return &n }

func TestEmbeddedProfilesValid(t *testing.T) {
	if len(All()) < 9 {
		t.Fatalf("faltan perfiles: %d", len(All()))
	}
	for _, v := range []string{"epson", "hp", "canon", "xerox", "lexmark", "ricoh", "kyocera", "brother", "generic"} {
		if _, ok := ByID(v); !ok {
			t.Errorf("falta el perfil %s", v)
		}
	}
	if p, _ := ByID("epson"); !p.Verified {
		t.Error("epson debe estar verificado")
	}
	if p, _ := ByID("hp"); p.Verified {
		t.Error("hp no está verificado")
	}
}

func TestDetect(t *testing.T) {
	cases := []struct{ oid, text, want string }{
		{".1.3.6.1.4.1.1248.1.1.3.1.3.8.2", "EPSON L3250 Series", "epson"},
		{"1.3.6.1.4.1.1248.1.1.3.1.3.8.2", "EPSON WF-C5790 Series", "epson-other"},
		{".1.3.6.1.4.1.11.2.3.9.1", "HP LaserJet Pro", "hp"},
		{".1.3.6.1.4.1.1602.4.7", "Canon iR-ADV", "canon"},
		{".1.3.6.1.4.1.253.8.62.1", "Xerox WorkCentre", "xerox"},
		{".1.3.6.1.4.1.641.1", "Lexmark MS521", "lexmark"},
		{".1.3.6.1.4.1.367.1.1", "RICOH MP C3003", "ricoh"},
		{".1.3.6.1.4.1.1347.41", "KYOCERA ECOSYS", "kyocera"},
		{".1.3.6.1.4.1.2435.2.3.9.1", "Brother HL-L2350DW", "brother"},
		{"", "Kyocera ECOSYS M2540", "kyocera"}, // sin sysObjectID: por texto
	}
	for _, c := range cases {
		p, ok := Detect(c.oid, c.text)
		if !ok || p.ID != c.want {
			t.Errorf("%q %q: obtuve %q (%v), esperaba %q", c.oid, c.text, p.ID, ok, c.want)
		}
	}
	if _, ok := Detect(".1.3.6.1.4.1.99999.1", "Desconocida"); ok {
		t.Error("no debería reconocer una marca desconocida")
	}
}

func TestCheck(t *testing.T) {
	if !Check(ip(907), ip(370), ip(537)) {
		t.Error("907 = 370+537 debe pasar")
	}
	if Check(ip(1000), ip(100), ip(100)) {
		t.Error("200 vs 1000 debe fallar")
	}
	if !Check(ip(1000), nil, ip(100)) || !Check(nil, ip(1), ip(2)) {
		t.Error("sin datos suficientes no se puede rechazar")
	}
}

func TestParseRejectsBad(t *testing.T) {
	if _, err := Parse([]byte(`[{"id":"a","name":"A"},{"id":"a","name":"B"}]`)); err == nil {
		t.Error("id repetido")
	}
	if _, err := Parse([]byte(`[{"id":"a","name":"A","match":["("]}]`)); err == nil {
		t.Error("regex inválida")
	}
}
