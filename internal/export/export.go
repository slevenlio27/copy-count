// Package export genera el archivo Excel con el resumen diario.
package export

import (
	"bytes"
	"strings"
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

// moneyFormat arma el formato de celda con el símbolo de moneda (sin comillas ni barras).
func moneyFormat(currency string) string {
	c := strings.NewReplacer(`"`, "", `\`, "").Replace(currency)
	if c == "" {
		c = "$"
	}
	return `"` + c + `"#,##0.00`
}

// Excel devuelve un .xlsx con el resumen diario por impresora (con su costo), los
// totales del periodo y una segunda hoja con el costo por impresora y mes.
func Excel(rows []summary.Row, currency string) ([]byte, error) {
	f := excelize.NewFile()
	defer f.Close()
	sh := "Resumen diario"
	f.SetSheetName("Sheet1", sh)
	head := []any{"Fecha", "Impresora", "Total", "Color", "Blanco y negro", "Costo"}
	f.SetSheetRow(sh, "A1", &head)
	var tt, tc, tm int64
	var tcost float64
	for i, r := range rows {
		line := []any{r.Date, r.Printer, num(r.Total), num(r.Color), num(r.Mono), summary.Money(r.Cost)}
		tcost += r.Cost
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
	tot := []any{"TOTAL", "", tt, tc, tm, summary.Money(tcost)}
	f.SetSheetRow(sh, "A"+itoa(n), &tot)
	if st, err := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}}); err == nil {
		f.SetCellStyle(sh, "A1", "F1", st)
		f.SetCellStyle(sh, "A"+itoa(n), "F"+itoa(n), st)
	}
	mf := moneyFormat(currency)
	if ms, err := f.NewStyle(&excelize.Style{CustomNumFmt: &mf}); err == nil {
		f.SetCellStyle(sh, "F2", "F"+itoa(n-1), ms)
	}
	if ms, err := f.NewStyle(&excelize.Style{CustomNumFmt: &mf, Font: &excelize.Font{Bold: true}}); err == nil {
		f.SetCellStyle(sh, "F"+itoa(n), "F"+itoa(n), ms)
	}
	f.SetColWidth(sh, "A", "A", 14)
	f.SetColWidth(sh, "B", "B", 28)
	f.SetColWidth(sh, "C", "F", 16)
	f.SetPanes(sh, &excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"})
	monthSheet(f, rows, mf)
	f.SetDocProps(&excelize.DocProperties{Title: "Copy Count - resumen diario", Created: time.Now().Format(time.RFC3339)})
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// monthSheet agrega la hoja "Costo por mes": una fila por impresora y mes.
func monthSheet(f *excelize.File, rows []summary.Row, mf string) {
	sh := "Costo por mes"
	f.NewSheet(sh)
	head := []any{"Impresora", "Mes", "Color", "Blanco y negro", "Sin desglose", "Costo"}
	f.SetSheetRow(sh, "A1", &head)
	var tcost float64
	ms := summary.ByPrinterMonth(rows)
	for i, m := range ms {
		line := []any{m.Printer, m.Month, m.Color, m.Mono, m.Unsplit, m.Cost}
		f.SetSheetRow(sh, "A"+itoa(i+2), &line)
		tcost += m.Cost
	}
	n := len(ms) + 2
	tot := []any{"TOTAL", "", "", "", "", summary.Money(tcost)}
	f.SetSheetRow(sh, "A"+itoa(n), &tot)
	if st, err := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}}); err == nil {
		f.SetCellStyle(sh, "A1", "F1", st)
		f.SetCellStyle(sh, "A"+itoa(n), "E"+itoa(n), st)
	}
	if st, err := f.NewStyle(&excelize.Style{CustomNumFmt: &mf}); err == nil {
		f.SetCellStyle(sh, "F2", "F"+itoa(n-1), st)
	}
	if st, err := f.NewStyle(&excelize.Style{CustomNumFmt: &mf, Font: &excelize.Font{Bold: true}}); err == nil {
		f.SetCellStyle(sh, "F"+itoa(n), "F"+itoa(n), st)
	}
	f.SetColWidth(sh, "A", "A", 28)
	f.SetColWidth(sh, "B", "F", 16)
	f.SetPanes(sh, &excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"})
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
