package export

import (
	"bytes"

	"github.com/xuri/excelize/v2"
)

// JobRow es una fila del reporte de impresión por usuario, departamento o impresora.
type JobRow struct {
	Key   string
	Jobs  int64
	Pages int64
	Cost  float64 // estimado al precio de blanco y negro
}

// JobsExcel genera el .xlsx del reporte. keyTitle es el encabezado de la primera columna.
func JobsExcel(keyTitle string, rows []JobRow, currency string) ([]byte, error) {
	f := excelize.NewFile()
	defer f.Close()
	sh := "Reporte"
	f.SetSheetName("Sheet1", sh)
	head := []any{keyTitle, "Trabajos", "Páginas", "Costo estimado (B/N)"}
	f.SetSheetRow(sh, "A1", &head)
	var tj, tp int64
	var tc float64
	for i, r := range rows {
		line := []any{r.Key, r.Jobs, r.Pages, r.Cost}
		f.SetSheetRow(sh, "A"+itoa(i+2), &line)
		tj, tp, tc = tj+r.Jobs, tp+r.Pages, tc+r.Cost
	}
	n := len(rows) + 2
	tot := []any{"TOTAL", tj, tp, tc}
	f.SetSheetRow(sh, "A"+itoa(n), &tot)
	mf := moneyFormat(currency)
	if st, err := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}}); err == nil {
		f.SetCellStyle(sh, "A1", "D1", st)
		f.SetCellStyle(sh, "A"+itoa(n), "C"+itoa(n), st)
	}
	if st, err := f.NewStyle(&excelize.Style{CustomNumFmt: &mf}); err == nil {
		f.SetCellStyle(sh, "D2", "D"+itoa(n-1), st)
	}
	if st, err := f.NewStyle(&excelize.Style{CustomNumFmt: &mf, Font: &excelize.Font{Bold: true}}); err == nil {
		f.SetCellStyle(sh, "D"+itoa(n), "D"+itoa(n), st)
	}
	f.SetColWidth(sh, "A", "A", 30)
	f.SetColWidth(sh, "B", "D", 18)
	f.SetPanes(sh, &excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"})
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
