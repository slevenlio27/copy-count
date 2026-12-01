package snmpclient

import (
	"testing"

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
