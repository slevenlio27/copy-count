package export

import (
	"bytes"
	"testing"

	"github.com/slevenlio27/copy-count/internal/summary"
	"github.com/xuri/excelize/v2"
)

func TestExcel(t *testing.T) {
	a, b := int64(30), int64(5)
	data, err := Excel([]summary.Row{{Date: "2026-03-10", Printer: "Oficina", Total: &a, Color: &b, Cost: 1.25}}, "$")
	if err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	rows, _ := f.GetRows("Resumen diario")
	if len(rows) != 3 || rows[1][1] != "Oficina" || rows[1][2] != "30" || rows[2][2] != "30" || rows[2][3] != "5" {
		t.Fatalf("contenido inesperado: %v", rows)
	}
	raw := excelize.Options{RawCellValue: true}
	if v, _ := f.GetCellValue("Resumen diario", "F2", raw); v != "1.25" {
		t.Fatalf("costo de la fila: %q", v)
	}
	if v, _ := f.GetCellValue("Resumen diario", "F3", raw); v != "1.25" {
		t.Fatalf("costo total: %q", v)
	}
	m, _ := f.GetRows("Costo por mes")
	if len(m) != 3 || m[1][0] != "Oficina" || m[1][1] != "2026-03" || m[1][2] != "5" || m[1][4] != "25" {
		t.Fatalf("hoja por mes: %v", m)
	}
	if v, _ := f.GetCellValue("Costo por mes", "F2", raw); v != "1.25" {
		t.Fatalf("costo del mes: %q", v)
	}
}
