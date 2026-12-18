package snmpclient

import (
	"testing"

	"github.com/slevenlio27/copy-count/internal/snmpmock"
	"github.com/slevenlio27/copy-count/internal/store"
)

func agent(t *testing.T, sysOID, descr string) (*snmpmock.Agent, string) {
	t.Helper()
	a := snmpmock.New("public")
	a.SetOID(OIDSysObjectID, sysOID)
	a.SetString(OIDSysDescr, descr)
	addr, err := a.Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Close() })
	return a, addr
}

func TestDetectEpsonAndPoll(t *testing.T) {
	a, addr := agent(t, "1.3.6.1.4.1.1248.1.1.3.1.3.8.2", "EPSON Built-in")
	a.SetString(OIDEpsonModel, "L3250 Series")
	a.SetCounter(OIDMarkerLifeCount, 907)
	a.SetCounter(OIDEpsonColor, 370)
	a.SetCounter(OIDEpsonMono, 537)
	d, err := Detect(addr, "public", 0)
	if err != nil {
		t.Fatal(err)
	}
	if !d.Recognized || d.Profile.ID != "epson" || d.Model != "L3250 Series" {
		t.Fatalf("detección inesperada: %+v", d)
	}
	c, err := Poll(store.Printer{Host: addr, Community: "public", Profile: d.Profile.ID}, 0)
	if err != nil || *c.Color != 370 || *c.Mono != 537 || c.Warning != "" {
		t.Fatalf("lectura: %+v %v", c, err)
	}
}

func TestDetectHPAndKyoceraBrandProfiles(t *testing.T) {
	a, addr := agent(t, "1.3.6.1.4.1.11.2.3.9.1", "HP Color LaserJet")
	a.SetCounter(OIDMarkerLifeCount, 1000)
	a.SetCounter(".1.3.6.1.4.1.11.2.3.9.4.2.1.4.1.2.7.0", 300)
	a.SetCounter(".1.3.6.1.4.1.11.2.3.9.4.2.1.4.1.2.6.0", 700)
	d, err := Detect(addr, "public", 0)
	if err != nil || d.Profile.ID != "hp" {
		t.Fatalf("%+v %v", d, err)
	}
	c, err := Poll(store.Printer{Host: addr, Community: "public", Profile: "hp"}, 0)
	if err != nil || *c.Color != 300 || *c.Mono != 700 {
		t.Fatalf("%+v %v", c, err)
	}
}

// Los OID del perfil no cuadran con el total: se descartan y se avisa.
func TestSanityFallsBackToTotal(t *testing.T) {
	a, addr := agent(t, "1.3.6.1.4.1.11.2.3.9.1", "HP LaserJet")
	a.SetCounter(OIDMarkerLifeCount, 5000)
	a.SetCounter(".1.3.6.1.4.1.11.2.3.9.4.2.1.4.1.2.7.0", 12)
	a.SetCounter(".1.3.6.1.4.1.11.2.3.9.4.2.1.4.1.2.6.0", 40)
	c, err := Poll(store.Printer{Host: addr, Community: "public", Profile: "hp"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if *c.Total != 5000 || c.Color != nil || c.Mono != nil || c.Warning == "" {
		t.Fatalf("esperaba solo total y aviso: %+v", c)
	}
}

func TestDetectUnknownBrandFallsBackToGeneric(t *testing.T) {
	a, addr := agent(t, "1.3.6.1.4.1.99999.1", "Impresora rara")
	a.SetCounter(OIDMarkerLifeCount, 10)
	d, err := Detect(addr, "public", 0)
	if err != nil || d.Recognized || d.Profile.ID != "generic" {
		t.Fatalf("%+v %v", d, err)
	}
}

func TestDetectNoAnswer(t *testing.T) {
	_, addr := agent(t, "1.3.6.1.4.1.11.1", "x")
	if _, err := Detect(addr, "mala", 300*1e6); err == nil {
		t.Fatal("esperaba error")
	}
}

func TestDetectAndPollTotalOnlyBrands(t *testing.T) {
	for _, c := range []struct{ oid, descr, want string }{
		{"1.3.6.1.4.1.236.11.5.1", "Samsung M2020", "samsung"},
		{"1.3.6.1.4.1.18334.1.1.1", "KONICA MINOLTA bizhub", "konica-minolta"},
		{"1.3.6.1.4.1.2001.1.1", "OKI C332", "oki"},
	} {
		a, addr := agent(t, c.oid, c.descr)
		a.SetCounter(OIDMarkerLifeCount, 321)
		d, err := Detect(addr, "public", 0)
		if err != nil || d.Profile.ID != c.want {
			t.Fatalf("%s: %+v %v", c.want, d, err)
		}
		r, err := Poll(store.Printer{Host: addr, Community: "public", Profile: d.Profile.ID}, 0)
		if err != nil || *r.Total != 321 || r.Color != nil || r.Mono != nil {
			t.Fatalf("%s: %+v %v", c.want, r, err)
		}
	}
}

// Datos sintéticos basados en los OID públicos documentados (ver profiles.json):
// NO provienen de hardware real.
func TestDetectCanonAndPoll(t *testing.T) {
	a, addr := agent(t, "1.3.6.1.4.1.1602.4.7", "Canon iR-ADV C3520")
	a.SetCounter(OIDMarkerLifeCount, 1500)
	a.SetCounter(".1.3.6.1.4.1.1602.1.11.1.3.1.4.106", 400)
	a.SetCounter(".1.3.6.1.4.1.1602.1.11.1.3.1.4.109", 1100)
	d, err := Detect(addr, "public", 0)
	if err != nil || d.Profile.ID != "canon" || d.Profile.Verified {
		t.Fatalf("%+v %v", d, err)
	}
	c, err := Poll(store.Printer{Host: addr, Community: "public", Profile: "canon"}, 0)
	if err != nil || *c.Total != 1500 || *c.Color != 400 || *c.Mono != 1100 || c.Warning != "" {
		t.Fatalf("%+v %v", c, err)
	}
}

// Canon antiguo: sin contadores 106/109 se queda solo con el total.
func TestCanonSinContadoresUsaTotal(t *testing.T) {
	a, addr := agent(t, "1.3.6.1.4.1.1602.4.1", "Canon iR2020")
	a.SetCounter(OIDMarkerLifeCount, 800)
	c, err := Poll(store.Printer{Host: addr, Community: "public", Profile: "canon"}, 0)
	if err != nil || *c.Total != 800 || c.Color != nil || c.Mono != nil {
		t.Fatalf("%+v %v", c, err)
	}
}

// Registros "id 01 04 valor32" como en el volcado público de una MFC-L8650CDW.
func brotherBlob(recs map[byte]uint32) string {
	var b []byte
	for _, id := range []byte{0, 1, 2} {
		if v, ok := recs[id]; ok {
			b = append(b, id, 1, 4, byte(v>>24), byte(v>>16), byte(v>>8), byte(v))
		}
	}
	return string(append(b, 0xFF, 0xFF, 0xFF, 0xFF))
}

const brotherBlobOID = ".1.3.6.1.4.1.2435.2.3.9.4.2.1.5.5.10.0"

func TestDetectBrotherColorAndPoll(t *testing.T) {
	a, addr := agent(t, "1.3.6.1.4.1.2435.2.3.9.1", `Brother NC-8300h, Firmware Ver.1.20, MODEL="MFC-L8650CDW"`)
	a.SetCounter(OIDMarkerLifeCount, 8698)
	a.SetString(brotherBlobOID, brotherBlob(map[byte]uint32{0: 8698, 1: 3626, 2: 5072}))
	d, err := Detect(addr, "public", 0)
	if err != nil || d.Profile.ID != "brother" || d.Profile.Verified {
		t.Fatalf("%+v %v", d, err)
	}
	c, err := Poll(store.Printer{Host: addr, Community: "public", Profile: "brother"}, 0)
	if err != nil || *c.Total != 8698 || *c.Color != 5072 || *c.Mono != 3626 || c.Warning != "" {
		t.Fatalf("%+v %v", c, err)
	}
}

func TestBrotherMonocromo(t *testing.T) {
	a, addr := agent(t, "1.3.6.1.4.1.2435.2.3.9.1", `Brother NC-8300h, MODEL="HL-L2350DW"`)
	a.SetCounter(OIDMarkerLifeCount, 500)
	a.SetString(brotherBlobOID, brotherBlob(map[byte]uint32{0: 500, 1: 500}))
	c, err := Poll(store.Printer{Host: addr, Community: "public", Profile: "brother"}, 0)
	if err != nil || *c.Total != 500 || c.Color != nil || *c.Mono != 500 {
		t.Fatalf("%+v %v", c, err)
	}
}

// Sin el bloque propietario (modelo/firmware distinto) queda el total estándar.
func TestBrotherSinBloque(t *testing.T) {
	a, addr := agent(t, "1.3.6.1.4.1.2435.2.3.9.1", "Brother HL-1110")
	a.SetCounter(OIDMarkerLifeCount, 42)
	c, err := Poll(store.Printer{Host: addr, Community: "public", Profile: "brother"}, 0)
	if err != nil || *c.Total != 42 || c.Color != nil || c.Mono != nil {
		t.Fatalf("%+v %v", c, err)
	}
}

func TestDetectHPInyeccionSoloTotal(t *testing.T) {
	a, addr := agent(t, "1.3.6.1.4.1.11.2.3.9.1", "HP DeskJet 2700 series")
	a.SetCounter(OIDMarkerLifeCount, 77)
	c, err := Poll(store.Printer{Host: addr, Community: "public", Profile: "hp"}, 0)
	if err != nil || *c.Total != 77 || c.Color != nil || c.Mono != nil {
		t.Fatalf("%+v %v", c, err)
	}
}
