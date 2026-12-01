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
	a.SetCounter(".1.3.6.1.4.1.11.2.3.9.4.2.1.4.1.2.7", 300)
	a.SetCounter(".1.3.6.1.4.1.11.2.3.9.4.2.1.4.1.2.6", 700)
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
	a.SetCounter(".1.3.6.1.4.1.11.2.3.9.4.2.1.4.1.2.7", 12)
	a.SetCounter(".1.3.6.1.4.1.11.2.3.9.4.2.1.4.1.2.6", 40)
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
