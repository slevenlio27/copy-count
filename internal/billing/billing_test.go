package billing

import (
	"bytes"
	"testing"
	"time"

	"github.com/slevenlio27/copy-count/internal/store"
)

func i64(v int64) *int64 { return &v }

func setup(t *testing.T) (*store.Store, int64) {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	pid, _ := st.AddPrinter(store.Printer{Name: "Oficina", Mode: "manual", Profile: "custom"})
	other, _ := st.AddPrinter(store.Printer{Name: "Otra", Mode: "manual", Profile: "custom"})
	loc := time.UTC
	day := func(d int, h int) int64 { return time.Date(2026, 11, d, h, 0, 0, 0, loc).Unix() }
	// Oficina: del 1 al 3 de noviembre 10 a color y 40 B/N, 5 sin desglose.
	st.AddReading(store.Reading{PrinterID: pid, TS: day(1, 8), Total: i64(1000), Color: i64(100), Mono: i64(900), Source: "manual"})
	st.AddReading(store.Reading{PrinterID: pid, TS: day(3, 18), Total: i64(1055), Color: i64(110), Mono: i64(940), Source: "manual"})
	st.AddReading(store.Reading{PrinterID: other, TS: day(1, 8), Total: i64(10), Source: "manual"})
	st.AddReading(store.Reading{PrinterID: other, TS: day(3, 18), Total: i64(999), Source: "manual"})
	if err := st.SetSettings(store.Settings{Currency: "$", CostColor: 0.5, CostMono: 0.1}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetBusiness(store.Business{Name: "Papelería Ñandú", TaxRate: 10, Prefix: "R", Footer: "Gracias"}); err != nil {
		t.Fatal(err)
	}
	cid, err := st.AddClient(store.Client{Name: "Acme S.A.", Printers: []int64{pid}})
	if err != nil {
		t.Fatal(err)
	}
	return st, cid
}

func TestBuildTotals(t *testing.T) {
	st, cid := setup(t)
	from := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	rc, err := Build(st, cid, from, time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC), from)
	if err != nil {
		t.Fatal(err)
	}
	if len(rc.Lines) != 1 || rc.Lines[0].Printer != "Oficina" {
		t.Fatalf("solo debe cobrar las impresoras del cliente: %+v", rc.Lines)
	}
	l := rc.Lines[0]
	// 10 color; 40 B/N + 5 sin desglose cobradas como B/N.
	if l.Color != 10 || l.Mono != 45 {
		t.Fatalf("copias: color=%d mono=%d", l.Color, l.Mono)
	}
	// 10*0.5 + 45*0.1 = 9.50; impuesto 10 % = 0.95; total 10.45
	if rc.Subtotal != 9.5 || rc.Tax != 0.95 || rc.Total != 10.45 {
		t.Fatalf("importes: %+v", rc)
	}
	if rc.Number != "R-0001-202611" {
		t.Fatalf("número: %s", rc.Number)
	}
}

func TestBuildErrors(t *testing.T) {
	st, cid := setup(t)
	d := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	if _, err := Build(st, 99, d, d, d); err == nil {
		t.Error("cliente inexistente debía fallar")
	}
	if _, err := Build(st, cid, d.AddDate(0, 0, 5), d, d); err == nil {
		t.Error("rango invertido debía fallar")
	}
	empty, _ := st.AddClient(store.Client{Name: "Sin impresoras"})
	if _, err := Build(st, empty, d, d, d); err == nil {
		t.Error("cliente sin impresoras debía fallar")
	}
}

func TestPDF(t *testing.T) {
	st, cid := setup(t)
	d := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	rc, err := Build(st, cid, d, d.AddDate(0, 1, -1), d)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range Langs() {
		b, err := rc.PDF(l)
		if err != nil {
			t.Fatalf("%s: %v", l, err)
		}
		if !bytes.HasPrefix(b, []byte("%PDF-")) || !bytes.Contains(b[len(b)-32:], []byte("%%EOF")) || len(b) < 1500 {
			t.Errorf("%s: PDF inválido (%d bytes)", l, len(b))
		}
	}
	// Muchas impresoras: debe paginar sin fallar.
	for i := 0; i < 80; i++ {
		rc.Lines = append(rc.Lines, rc.Lines[0])
	}
	if _, err := rc.PDF("en"); err != nil {
		t.Fatal(err)
	}
}
