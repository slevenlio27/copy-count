package summary

import "time"

// PrinterTrend es la serie mensual de una impresora (un punto por cada mes del rango, con ceros si no hubo copias).
type PrinterTrend struct {
	PrinterID int64   `json:"printerId"`
	Printer   string  `json:"printer"`
	Series    []Point `json:"series"`
	Totals    Point   `json:"totals"`
}

// Trends es la tendencia mensual: total (color vs B/N) y una serie por impresora.
type Trends struct {
	Months   int            `json:"months"`
	From     string         `json:"from"` // primer día del primer mes, AAAA-MM-DD
	Periods  []string       `json:"periods"`
	Series   []Point        `json:"series"`
	Printers []PrinterTrend `json:"printers"`
}

// MaxTrendMonths es el máximo de meses que admite la tendencia.
const MaxTrendMonths = 24

// TrendRange devuelve el primer día del mes inicial y el día final (hoy) para los últimos n meses.
func TrendRange(now time.Time, n int) (from, to time.Time) {
	first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	return first.AddDate(0, -(n - 1), 0), now
}

// BuildTrends agrupa las filas diarias por mes, rellenando los meses sin datos con ceros.
func BuildTrends(rows []Row, now time.Time, n int) Trends {
	if n < 1 {
		n = 1
	}
	if n > MaxTrendMonths {
		n = MaxTrendMonths
	}
	from, _ := TrendRange(now, n)
	tr := Trends{Months: n, From: from.Format("2006-01-02"), Periods: make([]string, n), Series: make([]Point, n), Printers: []PrinterTrend{}}
	idx := map[string]int{}
	for i := 0; i < n; i++ {
		k := from.AddDate(0, i, 0).Format("2006-01")
		tr.Periods[i] = k
		idx[k] = i
		tr.Series[i] = Point{Period: k}
	}
	byPrinter := map[int64]*PrinterTrend{}
	add := func(p *Point, t, c, m, u int64, cost float64) {
		p.Total, p.Color, p.Mono, p.Unsplit, p.Cost = p.Total+t, p.Color+c, p.Mono+m, p.Unsplit+u, p.Cost+cost
	}
	for _, r := range rows {
		if len(r.Date) < 7 {
			continue
		}
		i, ok := idx[r.Date[:7]]
		if !ok {
			continue
		}
		t, c, m, u := split(r)
		add(&tr.Series[i], t, c, m, u, r.Cost)
		pt := byPrinter[r.PrinterID]
		if pt == nil {
			pt = &PrinterTrend{PrinterID: r.PrinterID, Printer: r.Printer, Series: make([]Point, n)}
			for j, k := range tr.Periods {
				pt.Series[j] = Point{Period: k}
			}
			byPrinter[r.PrinterID] = pt
			tr.Printers = append(tr.Printers, PrinterTrend{}) // reserva el orden de aparición
			tr.Printers[len(tr.Printers)-1].PrinterID = r.PrinterID
		}
		add(&pt.Series[i], t, c, m, u, r.Cost)
		add(&pt.Totals, t, c, m, u, r.Cost)
	}
	for i := range tr.Series {
		tr.Series[i].Cost = Money(tr.Series[i].Cost)
	}
	for i, ref := range tr.Printers {
		pt := byPrinter[ref.PrinterID]
		for j := range pt.Series {
			pt.Series[j].Cost = Money(pt.Series[j].Cost)
		}
		pt.Totals.Cost = Money(pt.Totals.Cost)
		tr.Printers[i] = *pt
	}
	return tr
}
