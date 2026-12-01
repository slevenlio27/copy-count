package summary

import (
	"testing"

	"github.com/slevenlio27/copy-count/internal/store"
)

func f(v float64) *float64 { return &v }

func TestCostsGlobalAndPerPrinter(t *testing.T) {
	st, _ := store.Open(":memory:")
	defer st.Close()
	if err := st.SetSettings(store.Settings{Currency: "$", CostColor: 0.5, CostMono: 0.1}); err != nil {
		t.Fatal(err)
	}
	a, _ := st.AddPrinter(store.Printer{Name: "A", Mode: "manual"})
	b, _ := st.AddPrinter(store.Printer{Name: "B", Mode: "manual"})
	if err := st.SetPrinterCosts(b, f(1), nil); err != nil { // B: color propio, B/N global
		t.Fatal(err)
	}
	rows := []Row{
		{Date: "2026-12-01", PrinterID: a, Printer: "A", Total: i(10), Color: i(2), Mono: i(8)},
		{Date: "2026-12-02", PrinterID: b, Printer: "B", Total: i(10), Color: i(2), Mono: i(6)}, // 2 sin desglose -> B/N
		{Date: "2027-01-01", PrinterID: a, Printer: "A", Total: i(4), Mono: i(4)},
	}
	rows, err := WithCosts(st, rows)
	if err != nil {
		t.Fatal(err)
	}
	want := []float64{2*0.5 + 8*0.1, 2*1 + 8*0.1, 4 * 0.1}
	for k, w := range want {
		if d := rows[k].Cost - w; d > 1e-9 || d < -1e-9 {
			t.Errorf("fila %d: %v, esperaba %v", k, rows[k].Cost, w)
		}
	}
	s := Aggregate(rows, "month")
	if s.Totals.Cost != 5 || len(s.Series) != 2 || s.Series[0].Cost != 4.6 || s.Series[1].Cost != 0.4 {
		t.Fatalf("%+v", s)
	}
	pm := ByPrinterMonth(rows)
	if len(pm) != 3 || pm[0].Printer != "A" || pm[0].Month != "2026-12" || pm[0].Cost != 1.8 || pm[1].Month != "2027-01" || pm[2].Printer != "B" || pm[2].Cost != 2.8 {
		t.Fatalf("%+v", pm)
	}
}

func TestSettingsValidation(t *testing.T) {
	st, _ := store.Open(":memory:")
	defer st.Close()
	if s, _ := st.Settings(); s.Currency != "$" || s.CostColor != 0 {
		t.Fatalf("por defecto: %+v", s)
	}
	for _, bad := range []store.Settings{{Currency: "", CostColor: 1}, {Currency: "$", CostMono: -1}, {Currency: "$", CostColor: 2e6}, {Currency: "123456789"}} {
		if st.SetSettings(bad) == nil {
			t.Errorf("%+v debía rechazarse", bad)
		}
	}
	if err := st.SetPrinterCosts(99, f(1), nil); err == nil {
		t.Error("impresora inexistente debía fallar")
	}
}
