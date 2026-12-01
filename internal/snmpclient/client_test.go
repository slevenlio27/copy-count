package snmpclient

import (
	"testing"
	"time"

	"github.com/slevenlio27/copy-count/internal/snmpmock"
	"github.com/slevenlio27/copy-count/internal/store"
)

func TestPollGenericAndCustom(t *testing.T) {
	a := snmpmock.New("public")
	a.SetString(OIDSysDescr, "Impresora de prueba")
	a.SetCounter(OIDMarkerLifeCount, 12345)
	a.SetCounter(".1.3.6.1.4.1.99.1.1", 300)
	a.SetCounter(".1.3.6.1.4.1.99.1.2", 12045)
	addr, err := a.Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()

	c, err := Poll(store.Printer{Host: addr, Community: "public", Profile: "generic"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if c.Total == nil || *c.Total != 12345 || c.Color != nil || c.Descr != "Impresora de prueba" {
		t.Fatalf("lectura inesperada: %+v", c)
	}

	c, err = Poll(store.Printer{Host: addr, Community: "public", Profile: "custom",
		OIDTotal: "1.3.6.1.2.1.43.10.2.1.4.1.1", OIDColor: "1.3.6.1.4.1.99.1.1", OIDMono: "1.3.6.1.4.1.99.1.2"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if *c.Total != 12345 || *c.Color != 300 || *c.Mono != 12045 {
		t.Fatalf("lectura inesperada: %d %d %d", *c.Total, *c.Color, *c.Mono)
	}

	// OID inexistente: se ignora si hay otros contadores
	c, err = Poll(store.Printer{Host: addr, Community: "public", Profile: "custom",
		OIDTotal: "1.3.6.1.2.1.43.10.2.1.4.1.1", OIDColor: "1.3.6.1.4.1.99.9.9"}, 0)
	if err != nil || c.Color != nil || *c.Total != 12345 {
		t.Fatalf("esperaba total sin color: %+v %v", c, err)
	}

	// Comunidad incorrecta: error por timeout
	if _, err := Poll(store.Printer{Host: addr, Community: "otra", Profile: "generic"}, 300*1e6); err == nil {
		t.Fatal("esperaba error con comunidad incorrecta")
	}
}

func TestPollEpsonProfile(t *testing.T) {
	a := snmpmock.New("public")
	a.SetCounter(OIDMarkerLifeCount, 907)
	a.SetCounter(OIDEpsonColor, 370)
	a.SetCounter(OIDEpsonMono, 537)
	addr, err := a.Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	c, err := Poll(store.Printer{Host: addr, Community: "public", Profile: "epson"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if *c.Total != 907 || *c.Color != 370 || *c.Mono != 537 {
		t.Fatalf("lectura inesperada: %d %d %d", *c.Total, *c.Color, *c.Mono)
	}
}

// Agente que ignora las peticiones con más de un OID (como se sospecha de la
// Epson L3250): antes daba "request timeout", ahora cada OID va por separado.
func TestPollAgentIgnoresMultiVarbind(t *testing.T) {
	a := snmpmock.New("public")
	a.MaxVarbinds = 1
	a.SetString(OIDSysDescr, "EPSON L3250 Series")
	a.SetCounter(OIDMarkerLifeCount, 907)
	addr, err := a.Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	c, err := Poll(store.Printer{Host: addr, Community: "public", Profile: "generic"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if *c.Total != 907 || c.Descr != "EPSON L3250 Series" {
		t.Fatalf("lectura inesperada: %+v", c)
	}
}

// Agente lento: con el timeout de 3 s anterior fallaba; ahora tolera 3 s de retraso.
func TestPollSlowAgent(t *testing.T) {
	a := snmpmock.New("public")
	a.Delay = 3500 * time.Millisecond
	a.SetCounter(OIDMarkerLifeCount, 907)
	addr, err := a.Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	c, err := Poll(store.Printer{Host: addr, Community: "public", Profile: "generic"}, 0)
	if err != nil || *c.Total != 907 {
		t.Fatalf("esperaba lectura con agente lento: %+v %v", c, err)
	}
}
