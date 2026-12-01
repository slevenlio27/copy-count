package summary

import "testing"

func i(v int64) *int64 { return &v }

func TestAggregateGroups(t *testing.T) {
	rows := []Row{
		{Date: "2026-11-30", PrinterID: 1, Printer: "A", Total: i(10), Color: i(4), Mono: i(6)}, // lunes
		{Date: "2026-11-30", PrinterID: 2, Printer: "B", Total: i(5)},                           // solo total
		{Date: "2026-12-01", PrinterID: 1, Printer: "A", Total: i(3), Color: i(1), Mono: i(2)},
		{Date: "2026-12-06", PrinterID: 1, Printer: "A", Total: i(2), Color: i(0), Mono: i(2)}, // domingo, misma semana
		{Date: "2026-12-07", PrinterID: 1, Printer: "A"},                                       // sin datos
	}
	d := Aggregate(rows, "day")
	if len(d.Series) != 4 || d.Series[0].Total != 15 || d.Series[0].Unsplit != 5 || d.Series[0].Color != 4 {
		t.Fatalf("día: %+v", d.Series)
	}
	w := Aggregate(rows, "week")
	if len(w.Series) != 2 || w.Series[0].Period != "2026-11-30" || w.Series[0].Total != 20 || w.Series[1].Period != "2026-12-07" {
		t.Fatalf("semana: %+v", w.Series)
	}
	m := Aggregate(rows, "month")
	if len(m.Series) != 2 || m.Series[0].Period != "2026-11" || m.Series[0].Total != 15 || m.Series[1].Total != 5 {
		t.Fatalf("mes: %+v", m.Series)
	}
	if m.Totals.Total != 20 || m.Totals.Color != 5 || m.Totals.Mono != 10 || m.Totals.Unsplit != 5 {
		t.Fatalf("totales: %+v", m.Totals)
	}
	if len(m.ByPrinter) != 2 || m.ByPrinter[0].Printer != "A" || m.ByPrinter[0].Total != 15 || m.ByPrinter[1].Unsplit != 5 {
		t.Fatalf("por impresora: %+v", m.ByPrinter)
	}
	if Aggregate(nil, "zzz").Group != "day" {
		t.Fatal("agrupación inválida debía caer en día")
	}
}
