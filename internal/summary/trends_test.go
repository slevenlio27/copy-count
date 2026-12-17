package summary

import (
	"testing"
	"time"
)

func TestBuildTrends(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	rows := []Row{
		{Date: "2026-10-05", PrinterID: 1, Printer: "A", Total: i(10), Color: i(4), Mono: i(6)},
		{Date: "2026-10-06", PrinterID: 2, Printer: "B", Total: i(5)},
		{Date: "2026-12-01", PrinterID: 1, Printer: "A", Total: i(3), Color: i(1), Mono: i(2)},
		{Date: "2025-01-01", PrinterID: 1, Printer: "A", Total: i(99)}, // fuera de rango
	}
	tr := BuildTrends(rows, now, 4)
	if tr.From != "2026-09-01" || len(tr.Periods) != 4 || tr.Periods[3] != "2026-12" {
		t.Fatalf("rango: %+v", tr)
	}
	if tr.Series[0].Total != 0 || tr.Series[1].Total != 15 || tr.Series[1].Color != 4 || tr.Series[1].Unsplit != 5 || tr.Series[2].Total != 0 || tr.Series[3].Total != 3 {
		t.Fatalf("serie: %+v", tr.Series)
	}
	if len(tr.Printers) != 2 || tr.Printers[0].Printer != "A" || tr.Printers[0].Totals.Total != 13 || len(tr.Printers[1].Series) != 4 || tr.Printers[1].Series[1].Total != 5 {
		t.Fatalf("impresoras: %+v", tr.Printers)
	}
	if got := BuildTrends(nil, now, 99); got.Months != MaxTrendMonths || len(got.Series) != MaxTrendMonths {
		t.Fatalf("máximo: %d", got.Months)
	}
	if got := BuildTrends(nil, now, 12); got.From != "2026-01-01" {
		t.Fatalf("12 meses: %s", got.From)
	}
}
