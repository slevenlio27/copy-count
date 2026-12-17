package profiles

import "testing"

func ip(n int64) *int64 { return &n }

func TestEmbeddedProfilesValid(t *testing.T) {
	if len(All()) < 17 {
		t.Fatalf("faltan perfiles: %d", len(All()))
	}
	for _, v := range []string{"samsung", "sharp", "konica-minolta", "oki", "toshiba", "dell", "fujifilm", "pantum", "epson", "hp", "canon", "xerox", "lexmark", "ricoh", "kyocera", "brother", "generic"} {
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
		{".1.3.6.1.4.1.2435.2.3.9.1", `Brother NC-8300h, Firmware Ver.1.20, MODEL="MFC-L8650CDW"`, "brother"},
		{"", "Brother DCP-T520W", "brother"},
		{".1.3.6.1.4.1.11.2.3.9.1", "HP Color LaserJet Pro MFP M479fdw", "hp"},
		{".1.3.6.1.4.1.11.2.3.9.1", "HP OfficeJet Pro 9015e", "hp"},
		{"", "Hewlett-Packard HP LaserJet 4250", "hp"},
		{".1.3.6.1.4.1.1602.4.7", "Canon LBP664C", "canon"},
		{"", "Canon MF644Cdw", "canon"},
		{"", "Kyocera ECOSYS M2540", "kyocera"}, // sin sysObjectID: por texto
		{".1.3.6.1.4.1.236.11.5.1", "Samsung M2020 Series", "samsung"},
		{".1.3.6.1.4.1.2385.3.1.1", "SHARP MX-3070N", "sharp"},
		{".1.3.6.1.4.1.18334.1.1.1", "KONICA MINOLTA bizhub C250i", "konica-minolta"},
		{".1.3.6.1.4.1.2001.1.1", "OKI C332", "oki"},
		{".1.3.6.1.4.1.1129.2.3", "TOSHIBA e-STUDIO 2829A", "toshiba"},
		{".1.3.6.1.4.1.674.10898.1", "Dell Color Laser 3760", "dell"},
		{".1.3.6.1.4.1.297.1.1", "FUJIFILM Apeos C3070", "fujifilm"},
		{"", "Pantum M6500W Series", "pantum"},
		{"", "Develop ineo+ 258", "konica-minolta"},
		{"", "Savin MP C3003", "ricoh"},
		{"", "EPSON XP-2100 Series", "epson-other"},
		{"", "EPSON L3250 Series", "epson"},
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

func TestParseRechazaPerfilesMalos(t *testing.T) {
	bad := map[string]string{
		"id":        `[{"id":"Mi Perfil","name":"x"}]`,
		"oid":       `[{"id":"a","name":"x","oidColor":"abc","oidMono":"1.3.6.1.4.1.1.2"}]`,
		"solo uno":  `[{"id":"a","name":"x","oidColor":"1.3.6.1.4.1.1.2.3"}]`,
		"iguales":   `[{"id":"a","name":"x","oidColor":"1.3.6.1.4.1.1.2.3","oidMono":"1.3.6.1.4.1.1.2.3"}]`,
		"sin notas": `[{"id":"a","name":"x","oidColor":"1.3.6.1.4.1.1.2.3","oidMono":"1.3.6.1.4.1.1.2.4","verified":true}]`,
		"regex":     `[{"id":"a","name":"x","match":["("]}]`,
	}
	for name, js := range bad {
		if _, err := Parse([]byte(js)); err == nil {
			t.Errorf("%s: debía fallar", name)
		}
	}
	ok := `[{"id":"a-b","name":"x","oidColor":"1.3.6.1.4.1.1.2.3","oidMono":"1.3.6.1.4.1.1.2.4","verified":true,"notes":"hoja de uso"}]`
	if _, err := Parse([]byte(ok)); err != nil {
		t.Fatal(err)
	}
}

func TestDecodeBlobBrother(t *testing.T) {
	// 00 total 8698 (0x21FA), 01 B/N 3626 (0xE2A), 02 color 5072 (0x13D0), fin FF
	b := []byte{0, 1, 4, 0, 0, 0x21, 0xFA, 1, 1, 4, 0, 0, 0x0E, 0x2A, 2, 1, 4, 0, 0, 0x13, 0xD0, 0xFF, 0xFF, 0xFF, 0xFF}
	m, err := DecodeBlob(FormatBrotherTLV, b)
	if err != nil || m[0] != 8698 || m[1] != 3626 || m[2] != 5072 {
		t.Fatalf("%v %v", m, err)
	}
	if !Check(ip(m[0]), ip(m[2]), ip(m[1])) {
		t.Error("color + B/N debe cuadrar con el total")
	}
	if m, err := DecodeBlob(FormatBrotherTLV, []byte{0, 1, 4, 0, 0}); err == nil || len(m) != 0 {
		t.Error("un registro truncado debe dar error")
	}
	if _, err := DecodeBlob("otro", nil); err == nil {
		t.Error("formato desconocido")
	}
}

func TestPerfilesHPBrotherCanonNoVerificados(t *testing.T) {
	for _, id := range []string{"hp", "brother", "canon"} {
		p, ok := ByID(id)
		if !ok || p.Verified || p.Notes == "" {
			t.Fatalf("%s: debe existir, estar sin verificar y documentado (%+v)", id, p)
		}
	}
	hp, _ := ByID("hp")
	if _, c, m := hp.OIDs(); c != ".1.3.6.1.4.1.11.2.3.9.4.2.1.4.1.2.7.0" || m != ".1.3.6.1.4.1.11.2.3.9.4.2.1.4.1.2.6.0" {
		t.Errorf("hp: %s %s", c, m)
	}
	br, _ := ByID("brother")
	if br.BlobOID() != ".1.3.6.1.4.1.2435.2.3.9.4.2.1.5.5.10.0" || *br.Blob.Color != 2 || *br.Blob.Mono != 1 {
		t.Errorf("brother: %+v", br.Blob)
	}
}

func TestParseRechazaBlobMalo(t *testing.T) {
	for name, js := range map[string]string{
		"formato": `[{"id":"a","name":"x","blob":{"oid":"1.3.6.1.4.1.1.2.3.4","format":"x","mono":1}}]`,
		"oid":     `[{"id":"a","name":"x","blob":{"oid":"zz","format":"brother-tlv","mono":1}}]`,
		"vacio":   `[{"id":"a","name":"x","blob":{"oid":"1.3.6.1.4.1.1.2.3.4","format":"brother-tlv"}}]`,
		"mezcla":  `[{"id":"a","name":"x","oidColor":"1.3.6.1.4.1.1.2.3","oidMono":"1.3.6.1.4.1.1.2.4","blob":{"oid":"1.3.6.1.4.1.1.2.3.4","format":"brother-tlv","mono":1}}]`,
	} {
		if _, err := Parse([]byte(js)); err == nil {
			t.Errorf("%s: debía fallar", name)
		}
	}
}
