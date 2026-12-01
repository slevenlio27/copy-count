package export

import (
	"bytes"
	"testing"

	"github.com/slevenlio27/copy-count/internal/summary"
	"github.com/xuri/excelize/v2"
)

func TestExcel(t *testing.T) {
	a, b := int64(30), int64(5)
	data, err := Excel([]summary.Row{{Date: "2026-03-10", Printer: "Oficina", Total: &a, Color: &b}})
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
}
