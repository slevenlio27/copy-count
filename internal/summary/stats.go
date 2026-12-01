package summary

import (
	"sort"
	"time"
)

// Point son las páginas de un periodo (día, semana o mes), sumadas entre impresoras.
// Unsplit son las páginas del total que la impresora no reparte entre color y B/N.
type Point struct {
	Period  string  `json:"period"` // día AAAA-MM-DD, lunes de la semana AAAA-MM-DD, o mes AAAA-MM
	Total   int64   `json:"total"`
	Color   int64   `json:"color"`
	Mono    int64   `json:"mono"`
	Unsplit int64   `json:"unsplit"`
	Cost    float64 `json:"cost"`
}

// PrinterTotal son las páginas de una impresora en todo el rango.
type PrinterTotal struct {
	PrinterID int64   `json:"printerId"`
	Printer   string  `json:"printer"`
	Total     int64   `json:"total"`
	Color     int64   `json:"color"`
	Mono      int64   `json:"mono"`
	Unsplit   int64   `json:"unsplit"`
	Cost      float64 `json:"cost"`
}

// Stats es el resultado agregado de un rango de fechas.
type Stats struct {
	Group     string         `json:"group"` // "day", "week" o "month"
	Series    []Point        `json:"series"`
	ByPrinter []PrinterTotal `json:"byPrinter"`
	Totals    Point          `json:"totals"`
}

// ValidGroup indica si g es una agrupación admitida.
func ValidGroup(g string) bool { return g == "day" || g == "week" || g == "month" }

func periodKey(date, group string) string {
	switch group {
	case "month":
		return date[:7]
	case "week":
		t, err := time.Parse("2006-01-02", date)
		if err != nil {
			return date
		}
		back := (int(t.Weekday()) + 6) % 7 // lunes = 0
		return t.AddDate(0, 0, -back).Format("2006-01-02")
	}
	return date
}

func val(v *int64) int64 {
	if v == nil {
		return 0
	}
	return *v
}

func split(r Row) (total, color, mono, unsplit int64) {
	total, color, mono = val(r.Total), val(r.Color), val(r.Mono)
	if total < color+mono {
		total = color + mono
	}
	return total, color, mono, total - color - mono
}

// Aggregate agrupa las filas diarias por periodo y por impresora.
func Aggregate(rows []Row, group string) Stats {
	if !ValidGroup(group) {
		group = "day"
	}
	st := Stats{Group: group, Series: []Point{}, ByPrinter: []PrinterTotal{}}
	byPeriod := map[string]*Point{}
	byPrinter := map[int64]*PrinterTotal{}
	var order []int64
	for _, r := range rows {
		t, c, m, u := split(r)
		k := periodKey(r.Date, group)
		p := byPeriod[k]
		if p == nil {
			p = &Point{Period: k}
			byPeriod[k] = p
		}
		p.Total, p.Color, p.Mono, p.Unsplit, p.Cost = p.Total+t, p.Color+c, p.Mono+m, p.Unsplit+u, p.Cost+r.Cost
		pt := byPrinter[r.PrinterID]
		if pt == nil {
			pt = &PrinterTotal{PrinterID: r.PrinterID, Printer: r.Printer}
			byPrinter[r.PrinterID] = pt
			order = append(order, r.PrinterID)
		}
		pt.Total, pt.Color, pt.Mono, pt.Unsplit, pt.Cost = pt.Total+t, pt.Color+c, pt.Mono+m, pt.Unsplit+u, pt.Cost+r.Cost
		st.Totals.Total, st.Totals.Color, st.Totals.Mono, st.Totals.Unsplit, st.Totals.Cost = st.Totals.Total+t, st.Totals.Color+c, st.Totals.Mono+m, st.Totals.Unsplit+u, st.Totals.Cost+r.Cost
	}
	for _, p := range byPeriod {
		p.Cost = Money(p.Cost)
		st.Series = append(st.Series, *p)
	}
	sort.Slice(st.Series, func(i, j int) bool { return st.Series[i].Period < st.Series[j].Period })
	for _, id := range order {
		byPrinter[id].Cost = Money(byPrinter[id].Cost)
		st.ByPrinter = append(st.ByPrinter, *byPrinter[id])
	}
	st.Totals.Cost = Money(st.Totals.Cost)
	return st
}
