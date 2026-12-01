// Package summary calcula las copias impresas por día a partir de lecturas de contadores acumulados.
package summary

import (
	"time"

	"github.com/slevenlio27/copy-count/internal/store"
)

// Row son las páginas impresas por una impresora en un día.
// Color y Mono son nil si la impresora nunca informó ese contador.
type Row struct {
	Date      string  `json:"date"` // AAAA-MM-DD
	PrinterID int64   `json:"printerId"`
	Printer   string  `json:"printer"`
	Total     *int64  `json:"total"`
	Color     *int64  `json:"color"`
	Mono      *int64  `json:"mono"`
	Readings  int     `json:"readings"`
	Cost      float64 `json:"cost"` // se llena con WithCosts
}

// Delta suma los incrementos de un contador acumulado. base es el último valor
// conocido antes del periodo (puede ser nil). Si el contador baja (reinicio o
// cambio de placa) el nuevo valor se toma como incremento desde cero.
func Delta(base *int64, vals []*int64) *int64 {
	prev := base
	var sum int64
	seen := base != nil
	for _, v := range vals {
		if v == nil {
			continue
		}
		seen = true
		if prev != nil {
			if *v >= *prev {
				sum += *v - *prev
			} else {
				sum += *v
			}
		}
		x := *v
		prev = &x
	}
	if !seen {
		return nil
	}
	return &sum
}

func pick(rs []store.Reading, f func(store.Reading) *int64) []*int64 {
	out := make([]*int64, len(rs))
	for i, r := range rs {
		out[i] = f(r)
	}
	return out
}

func baseOf(r *store.Reading, f func(store.Reading) *int64) *int64 {
	if r == nil {
		return nil
	}
	return f(*r)
}

func total(r store.Reading) *int64 { return r.Total }
func color(r store.Reading) *int64 { return r.Color }
func mono(r store.Reading) *int64  { return r.Mono }

// Day calcula el resumen de todas las impresoras para el día que contiene d (en d.Location()).
func Day(st *store.Store, d time.Time) ([]Row, error) {
	start := time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, d.Location())
	end := start.AddDate(0, 0, 1)
	printers, err := st.Printers()
	if err != nil {
		return nil, err
	}
	var rows []Row
	for _, p := range printers {
		rs, err := st.Readings(p.ID, start.Unix(), end.Unix())
		if err != nil {
			return nil, err
		}
		base, err := st.LastReadingBefore(p.ID, start.Unix())
		if err != nil {
			return nil, err
		}
		row := Row{Date: start.Format("2006-01-02"), PrinterID: p.ID, Printer: p.Name, Readings: len(rs)}
		row.Total = Delta(baseOf(base, total), pick(rs, total))
		row.Color = Delta(baseOf(base, color), pick(rs, color))
		row.Mono = Delta(baseOf(base, mono), pick(rs, mono))
		// Si la impresora solo informa color y B/N, el total es su suma.
		if row.Total == nil && (row.Color != nil || row.Mono != nil) {
			var t int64
			if row.Color != nil {
				t += *row.Color
			}
			if row.Mono != nil {
				t += *row.Mono
			}
			row.Total = &t
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// Range calcula el resumen de cada día entre from y to (ambos incluidos).
func Range(st *store.Store, from, to time.Time) ([]Row, error) {
	var out []Row
	d := time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, from.Location())
	last := time.Date(to.Year(), to.Month(), to.Day(), 0, 0, 0, 0, to.Location())
	for n := 0; !d.After(last) && n < 3700; n++ {
		rows, err := Day(st, d)
		if err != nil {
			return nil, err
		}
		out = append(out, rows...)
		d = d.AddDate(0, 0, 1)
	}
	return out, nil
}
