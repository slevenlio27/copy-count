package billing

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"

	"github.com/go-pdf/fpdf"
)

type labels struct {
	Title, Number, Issued, Period, BillTo, TaxID, Printer, Color, Mono, PriceColor, PriceMono, Amount,
	Subtotal, Tax, Total, NoLines, Phone, Page string
}

var texts = map[string]labels{
	"es": {"RECIBO", "N.º", "Emitido", "Periodo", "Cliente", "ID fiscal", "Impresora", "Color", "B/N", "Precio color", "Precio B/N", "Importe", "Subtotal", "Impuesto", "TOTAL", "Sin copias en el periodo.", "Tel.", "Página"},
	"en": {"RECEIPT", "No.", "Issued", "Period", "Bill to", "Tax ID", "Printer", "Color", "B/W", "Color price", "B/W price", "Amount", "Subtotal", "Tax", "TOTAL", "No copies in the period.", "Tel.", "Page"},
	"pt": {"RECIBO", "N.º", "Emitido", "Período", "Cliente", "ID fiscal", "Impressora", "Cor", "P/B", "Preço cor", "Preço P/B", "Valor", "Subtotal", "Imposto", "TOTAL", "Sem cópias no período.", "Tel.", "Página"},
	"fr": {"REÇU", "N°", "Émis le", "Période", "Client", "N° fiscal", "Imprimante", "Couleur", "N&B", "Prix couleur", "Prix N&B", "Montant", "Sous-total", "Taxe", "TOTAL", "Aucune copie sur la période.", "Tél.", "Page"},
}

// Langs son los idiomas en que se puede dibujar un recibo.
func Langs() []string { return []string{"es", "en", "pt", "fr"} }

func ValidLang(l string) bool { _, ok := texts[l]; return ok }

func dateFmt(lang string) string {
	if lang == "en" {
		return "01/02/2006"
	}
	return "02/01/2006"
}

func num(v int64) string {
	s := strconv.FormatInt(v, 10)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "." + s[i:]
	}
	return s
}

func (r Receipt) money(v float64, lang string) string {
	s := fmt.Sprintf("%.2f", v)
	if lang != "en" {
		s = strings.Replace(s, ".", ",", 1)
	}
	return r.Currency + " " + s
}

// PDF dibuja el recibo (A4). lang: es, en, pt o fr. Se usa la fuente estándar
// Helvetica (Latin-1/CP1252): los símbolos de moneda fuera de ese juego salen como "?".
func (r Receipt) PDF(lang string) ([]byte, error) {
	t, ok := texts[lang]
	if !ok {
		t = texts["es"]
		lang = "es"
	}
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(15, 15, 15)
	pdf.SetAutoPageBreak(false, 15)
	pdf.SetTitle(t.Title+" "+r.Number, true)
	pdf.SetCreator("Copy Count", true)
	u := pdf.UnicodeTranslatorFromDescriptor("")
	pdf.AddPage()
	const W = 180.0
	cut := func(s string, w float64) string {
		rs := []rune(s)
		for len(rs) > 1 && pdf.GetStringWidth(u(string(rs))) > w-2 {
			rs = rs[:len(rs)-1]
			s = string(rs) + "…"
		}
		return s
	}
	cell := func(w, h float64, s, align string, border string, fill bool) {
		pdf.CellFormat(w, h, u(cut(s, w)), border, 0, align, fill, 0, "")
	}
	text := func(h float64, s string) { pdf.CellFormat(W/2, h, u(cut(s, W/2)), "", 1, "L", false, 0, "") }

	// Encabezado: negocio a la izquierda, recibo a la derecha.
	top := pdf.GetY()
	b := r.Business
	pdf.SetFont("Helvetica", "B", 15)
	name := b.Name
	if name == "" {
		name = "Copy Count"
	}
	text(7, name)
	pdf.SetFont("Helvetica", "", 9)
	pdf.SetTextColor(80, 80, 80)
	if b.TaxID != "" {
		text(4.5, t.TaxID+": "+b.TaxID)
	}
	for _, l := range strings.Split(b.Address, "\n") {
		if strings.TrimSpace(l) != "" {
			text(4.5, l)
		}
	}
	if b.Phone != "" {
		text(4.5, t.Phone+" "+b.Phone)
	}
	if b.Email != "" {
		text(4.5, b.Email)
	}
	leftEnd := pdf.GetY()
	pdf.SetXY(15+W/2, top)
	pdf.SetTextColor(0, 0, 0)
	pdf.SetFont("Helvetica", "B", 20)
	pdf.CellFormat(W/2, 9, u(t.Title), "", 1, "R", false, 0, "")
	pdf.SetFont("Helvetica", "", 10)
	for _, kv := range [][2]string{{t.Number, r.Number}, {t.Issued, r.Issued.Format(dateFmt(lang))},
		{t.Period, r.From.Format(dateFmt(lang)) + " – " + r.To.Format(dateFmt(lang))}} {
		pdf.SetX(15 + W/2)
		pdf.CellFormat(W/2, 5, u(kv[0]+": "+kv[1]), "", 1, "R", false, 0, "")
	}
	y := leftEnd
	if pdf.GetY() > y {
		y = pdf.GetY()
	}
	pdf.SetY(y + 6)

	// Cliente.
	pdf.SetFillColor(240, 240, 240)
	pdf.SetFont("Helvetica", "B", 9)
	cell(W, 6, t.BillTo, "L", "", true)
	pdf.Ln(6)
	pdf.SetFont("Helvetica", "", 10)
	c := r.Client
	pdf.CellFormat(W, 5.5, u(cut(c.Name, W)), "", 1, "L", false, 0, "")
	pdf.SetFont("Helvetica", "", 9)
	if c.TaxID != "" {
		pdf.CellFormat(W, 4.5, u(t.TaxID+": "+c.TaxID), "", 1, "L", false, 0, "")
	}
	for _, l := range strings.Split(c.Address, "\n") {
		if strings.TrimSpace(l) != "" {
			pdf.CellFormat(W, 4.5, u(cut(l, W)), "", 1, "L", false, 0, "")
		}
	}
	pdf.Ln(6)

	// Tabla.
	cols := []float64{58, 20, 20, 28, 28, 26}
	head := func() {
		pdf.SetFont("Helvetica", "B", 9)
		pdf.SetFillColor(30, 30, 30)
		pdf.SetTextColor(255, 255, 255)
		for i, h := range []string{t.Printer, t.Color, t.Mono, t.PriceColor, t.PriceMono, t.Amount} {
			al := "R"
			if i == 0 {
				al = "L"
			}
			cell(cols[i], 7, h, al, "", true)
		}
		pdf.Ln(7)
		pdf.SetTextColor(0, 0, 0)
		pdf.SetFont("Helvetica", "", 9)
	}
	head()
	if len(r.Lines) == 0 {
		pdf.CellFormat(W, 8, u(t.NoLines), "B", 1, "L", false, 0, "")
	}
	for _, l := range r.Lines {
		if pdf.GetY() > 250 {
			pdf.AddPage()
			head()
		}
		cell(cols[0], 7, l.Printer, "L", "B", false)
		cell(cols[1], 7, num(l.Color), "R", "B", false)
		cell(cols[2], 7, num(l.Mono), "R", "B", false)
		cell(cols[3], 7, r.money(l.PriceColor, lang), "R", "B", false)
		cell(cols[4], 7, r.money(l.PriceMono, lang), "R", "B", false)
		cell(cols[5], 7, r.money(l.Amount, lang), "R", "B", false)
		pdf.Ln(7)
	}

	// Totales.
	if pdf.GetY() > 235 {
		pdf.AddPage()
	}
	pdf.Ln(4)
	tot := func(k, v string, bold bool) {
		st := ""
		if bold {
			st = "B"
		}
		pdf.SetFont("Helvetica", st, 10)
		pdf.SetX(15 + W - 80)
		pdf.CellFormat(40, 6, u(k), "", 0, "L", false, 0, "")
		pdf.CellFormat(40, 6, u(v), "", 1, "R", false, 0, "")
	}
	tot(t.Subtotal, r.money(r.Subtotal, lang), false)
	if r.TaxRate > 0 {
		rate := strconv.FormatFloat(r.TaxRate, 'f', -1, 64)
		if lang != "en" {
			rate = strings.Replace(rate, ".", ",", 1)
		}
		tot(t.Tax+" ("+rate+" %)", r.money(r.Tax, lang), false)
	}
	pdf.SetDrawColor(30, 30, 30)
	pdf.Line(15+W-80, pdf.GetY()+1, 15+W, pdf.GetY()+1)
	pdf.Ln(2)
	tot(t.Total, r.money(r.Total, lang), true)

	if f := strings.TrimSpace(r.Business.Footer); f != "" {
		pdf.Ln(10)
		pdf.SetFont("Helvetica", "I", 9)
		pdf.SetTextColor(80, 80, 80)
		pdf.MultiCell(W, 4.5, u(f), "", "L", false)
	}
	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
