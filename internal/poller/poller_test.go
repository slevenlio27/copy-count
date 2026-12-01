package poller

import (
	"testing"

	"github.com/slevenlio27/copy-count/internal/snmpclient"
	"github.com/slevenlio27/copy-count/internal/snmpmock"
	"github.com/slevenlio27/copy-count/internal/store"
)

func TestPollOneSavesCountersAndSupplies(t *testing.T) {
	a := snmpmock.New("public")
	a.SetCounter(snmpclient.OIDMarkerLifeCount, 500)
	a.SetString(".1.3.6.1.2.1.43.11.1.1.6.1.1", "Black Toner")
	a.SetInt(".1.3.6.1.2.1.43.11.1.1.8.1.1", 100)
	a.SetInt(".1.3.6.1.2.1.43.11.1.1.9.1.1", 42)
	addr, err := a.Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	st, _ := store.Open(":memory:")
	defer st.Close()
	id, _ := st.AddPrinter(store.Printer{Name: "L", Host: addr, Profile: "generic"})
	p, _ := st.Printer(id)
	if err := PollOne(st, p); err != nil {
		t.Fatal(err)
	}
	sup, _ := st.Supplies()
	if len(sup) != 1 || sup[0].Percent == nil || *sup[0].Percent != 42 {
		t.Fatalf("%+v", sup)
	}
	// Una impresora sin consumibles no borra lo anterior ni falla la lectura.
	a2 := snmpmock.New("public")
	a2.SetCounter(snmpclient.OIDMarkerLifeCount, 600)
	addr2, _ := a2.Listen("127.0.0.1:0")
	defer a2.Close()
	id2, _ := st.AddPrinter(store.Printer{Name: "M", Host: addr2, Profile: "generic"})
	p2, _ := st.Printer(id2)
	if err := PollOne(st, p2); err != nil {
		t.Fatal(err)
	}
	if sup, _ = st.Supplies(); len(sup) != 1 {
		t.Fatalf("%+v", sup)
	}
}
