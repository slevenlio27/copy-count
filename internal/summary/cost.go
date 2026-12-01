package summary

import (
	"math"
	"sort"

	"github.com/slevenlio27/copy-count/internal/store"
)

// Money redondea a centavos.
func Money(v float64) float64 { return math.Round(v*100) / 100 }

// Price es el precio por copia que se aplica a una impresora.
type Price struct{ Color, Mono float64 }

// Prices calcula el precio de cada impresora: el suyo si lo tiene, si no el global.
func Prices(set store.Settings, printers []store.Printer) map[int64]Price {
	out := make(map[int64]Price, len(printers))
	for _, p := range printers {
		pr := Price{Color: set.CostColor, Mono: set.CostMono}
		if p.CostColor != nil {
			pr.Color = *p.CostColor
		}
		if p.CostMono != nil {
			pr.Mono = *p.CostMono
		}
		out[p.ID] = pr
	}
	return out
}

// Cost es el costo de una fila. Las páginas sin desglose (la impresora solo
// informa el total) se cobran al precio de blanco y negro.
func Cost(r Row, pr Price) float64 {
	_, c, m, u := split(r)
	return float64(c)*pr.Color + float64(m+u)*pr.Mono
}

// WithCosts rellena Row.Cost con los precios vigentes.
func WithCosts(st *store.Store, rows []Row) ([]Row, error) {
	set, err := st.Settings()
	if err != nil {
		return nil, err
	}
	ps, err := st.Printers()
	if err != nil {
		return nil, err
	}
	prices := Prices(set, ps)
	for i := range rows {
		rows[i].Cost = Cost(rows[i], prices[rows[i].PrinterID])
	}
	return rows, nil
}

// MonthRow es el consumo y el costo de una impresora en un mes.
type MonthRow struct {
	Month   string
	Printer string
	Color   int64
	Mono    int64
	Unsplit int64
	Cost    float64
}

// ByPrinterMonth agrupa las filas diarias por impresora y mes (orden: impresora, mes).
func ByPrinterMonth(rows []Row) []MonthRow {
	type key struct {
		id    int64
		month string
	}
	m := map[key]*MonthRow{}
	var ks []key
	for _, r := range rows {
		k := key{r.PrinterID, r.Date[:7]}
		x := m[k]
		if x == nil {
			x = &MonthRow{Month: k.month, Printer: r.Printer}
			m[k] = x
			ks = append(ks, k)
		}
		_, c, mo, u := split(r)
		x.Color, x.Mono, x.Unsplit, x.Cost = x.Color+c, x.Mono+mo, x.Unsplit+u, x.Cost+r.Cost
	}
	sort.SliceStable(ks, func(i, j int) bool {
		a, b := m[ks[i]], m[ks[j]]
		if a.Printer != b.Printer {
			return a.Printer < b.Printer
		}
		return a.Month < b.Month
	})
	out := make([]MonthRow, len(ks))
	for i, k := range ks {
		m[k].Cost = Money(m[k].Cost)
		out[i] = *m[k]
	}
	return out
}
