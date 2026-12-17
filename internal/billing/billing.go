// Package billing arma recibos por cliente a partir de las copias de sus
// impresoras y los precios vigentes, y los dibuja en PDF (Go puro, sin CGO).
package billing

import (
	"errors"
	"fmt"
	"time"

	"github.com/slevenlio27/copy-count/internal/store"
	"github.com/slevenlio27/copy-count/internal/summary"
)

// Line es lo cobrado por una impresora.
type Line struct {
	Printer    string
	Color      int64
	Mono       int64 // incluye las páginas sin desglose, que se cobran como B/N
	PriceColor float64
	PriceMono  float64
	Amount     float64
}

// Receipt es un recibo listo para dibujar.
type Receipt struct {
	Number   string
	Issued   time.Time
	From, To time.Time // ambos incluidos
	Business store.Business
	Client   store.Client
	Currency string
	Lines    []Line
	Subtotal float64
	TaxRate  float64
	Tax      float64
	Total    float64
}

// Number da el número de recibo: PREFIJO-ID(4)-AAAAMM del inicio del periodo.
// Es determinista: el mismo cliente y periodo siempre dan el mismo número.
func Number(prefix string, clientID int64, from time.Time) string {
	return fmt.Sprintf("%s-%04d-%s", prefix, clientID, from.Format("200601"))
}

// Build calcula el recibo de un cliente para el periodo from..to (días inclusive).
func Build(st *store.Store, clientID int64, from, to, now time.Time) (Receipt, error) {
	var r Receipt
	if to.Before(from) {
		return r, errors.New("la fecha final es anterior a la inicial")
	}
	c, err := st.Client(clientID)
	if err != nil {
		return r, err
	}
	if len(c.Printers) == 0 {
		return r, errors.New("el cliente no tiene impresoras asignadas")
	}
	biz, err := st.Business()
	if err != nil {
		return r, err
	}
	set, err := st.Settings()
	if err != nil {
		return r, err
	}
	all, err := st.Printers()
	if err != nil {
		return r, err
	}
	prices := summary.Prices(set, all)
	rows, err := summary.Range(st, from, to)
	if err != nil {
		return r, err
	}
	mine := map[int64]bool{}
	for _, id := range c.Printers {
		mine[id] = true
	}
	byP := map[int64]*Line{}
	for _, p := range all {
		if mine[p.ID] {
			pr := prices[p.ID]
			byP[p.ID] = &Line{Printer: p.Name, PriceColor: pr.Color, PriceMono: pr.Mono}
		}
	}
	for _, row := range rows {
		l := byP[row.PrinterID]
		if l == nil {
			continue
		}
		var co, mo, tot int64
		if row.Color != nil {
			co = *row.Color
		}
		if row.Mono != nil {
			mo = *row.Mono
		}
		if row.Total != nil {
			tot = *row.Total
		}
		if tot < co+mo {
			tot = co + mo
		}
		l.Color += co
		l.Mono += mo + (tot - co - mo)
	}
	for _, p := range all { // mismo orden que la lista de impresoras
		if l := byP[p.ID]; l != nil {
			l.Amount = summary.Money(float64(l.Color)*l.PriceColor + float64(l.Mono)*l.PriceMono)
			r.Subtotal += l.Amount
			r.Lines = append(r.Lines, *l)
		}
	}
	r.Subtotal = summary.Money(r.Subtotal)
	r.TaxRate = biz.TaxRate
	r.Tax = summary.Money(r.Subtotal * biz.TaxRate / 100)
	r.Total = summary.Money(r.Subtotal + r.Tax)
	r.Number = Number(biz.Prefix, c.ID, from)
	r.Issued, r.From, r.To = now, from, to
	r.Business, r.Client, r.Currency = biz, c, set.Currency
	return r, nil
}
