package notify

import (
	"fmt"
	"strings"
	"time"

	"github.com/slevenlio27/copy-count/internal/alerts"
	"github.com/slevenlio27/copy-count/internal/export"
	"github.com/slevenlio27/copy-count/internal/store"
	"github.com/slevenlio27/copy-count/internal/summary"
)

func n(v *int64) string {
	if v == nil {
		return "-"
	}
	return fmt.Sprint(*v)
}

// DailyText arma el texto del resumen del día d con costos (si hay precios) y avisos activos.
func DailyText(st *store.Store, d time.Time) (string, error) {
	rows, err := summary.Range(st, d, d)
	if err != nil {
		return "", err
	}
	if rows, err = summary.WithCosts(st, rows); err != nil {
		return "", err
	}
	set, err := st.Settings()
	if err != nil {
		return "", err
	}
	priced := set.CostColor > 0 || set.CostMono > 0
	var b strings.Builder
	fmt.Fprintf(&b, "Copy Count - resumen del %s\n\n", d.Format("02/01/2006"))
	if len(rows) == 0 {
		b.WriteString("No hay impresoras registradas.\n")
	}
	var tt, tc, tm int64
	var tcost float64
	for _, r := range rows {
		fmt.Fprintf(&b, "%s\n  Total: %s   Color: %s   Blanco y negro: %s", r.Printer, n(r.Total), n(r.Color), n(r.Mono))
		if priced {
			fmt.Fprintf(&b, "   Costo: %s %.2f", set.Currency, summary.Money(r.Cost))
		}
		b.WriteString("\n")
		if r.Total != nil {
			tt += *r.Total
		}
		if r.Color != nil {
			tc += *r.Color
		}
		if r.Mono != nil {
			tm += *r.Mono
		}
		tcost += r.Cost
	}
	if len(rows) > 0 {
		fmt.Fprintf(&b, "\nTOTAL\n  Total: %d   Color: %d   Blanco y negro: %d", tt, tc, tm)
		if priced {
			fmt.Fprintf(&b, "   Costo: %s %.2f", set.Currency, summary.Money(tcost))
		}
		b.WriteString("\n")
	}
	as, err := alerts.Evaluate(st, d)
	if err != nil {
		return "", err
	}
	if len(as) > 0 {
		b.WriteString("\nAvisos activos:\n")
		for _, a := range as {
			fmt.Fprintf(&b, "- %s\n", a.Message)
		}
	}
	return b.String(), nil
}

// ExcelRange genera el Excel del rango con costos.
func ExcelRange(st *store.Store, from, to time.Time) ([]byte, error) {
	rows, err := summary.Range(st, from, to)
	if err != nil {
		return nil, err
	}
	if rows, err = summary.WithCosts(st, rows); err != nil {
		return nil, err
	}
	set, err := st.Settings()
	if err != nil {
		return nil, err
	}
	return export.Excel(rows, set.Currency)
}
