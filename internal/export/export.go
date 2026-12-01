// Package export genera el archivo Excel con el resumen diario.
package export

import (
	"bytes"
	"time"

	"github.com/slevenlio27/copy-count/internal/summary"
	"github.com/xuri/excelize/v2"
)

func num(v *int64) any {
	if v == nil {
		return ""
	}
	return *v
}

// Excel devuelve un .xlsx con el resumen diario por impresora y los totales del periodo.
func Excel(rows []summary.Row) ([]byte, error) {
	f := excelize.NewFile()
	defer f.Close()
	sh := "Resumen diario"
	f.SetSheetName("Sheet1", sh)
	head := []any{"Fecha", "Impresora", "Total", "Color", "Blanco y negro"}
	f.SetSheetRow(sh, "A1", &head)
	var tt, tc, tm int64
	for i, r := range rows {
		line := []any{r.Date, r.Printer, num(r.Total), num(r.Color), num(r.Mono)}
		f.SetSheetRow(sh, "A"+itoa(i+2), &line)
		if r.Total != nil {
			tt += *r.Total
		}
		if r.Color != nil {
			tc += *r.Color
		}
		if r.Mono != nil {
			tm += *r.Mono
		}
	}
	n := len(rows) + 2
	tot := []any{"TOTAL", "", tt, tc, tm}
	f.SetSheetRow(sh, "A"+itoa(n), &tot)
	if st, err := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}}); err == nil {
		f.SetCellStyle(sh, "A1", "E1", st)
		f.SetCellStyle(sh, "A"+itoa(n), "E"+itoa(n), st)
	}
	f.SetColWidth(sh, "A", "A", 14)
	f.SetColWidth(sh, "B", "B", 28)
	f.SetColWidth(sh, "C", "E", 16)
	f.SetPanes(sh, &excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"})
	f.SetDocProps(&excelize.DocProperties{Title: "Copy Count - resumen diario", Created: time.Now().Format(time.RFC3339)})
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}
