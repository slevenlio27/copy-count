// Package printlog lee registros de impresión (CUPS page_log y CSV, p. ej. del
// log de eventos de Windows) para saber cuántas páginas imprimió cada usuario.
// Ninguno de estos registros dice si la página fue a color.
package printlog

import (
	"bufio"
	"encoding/csv"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Job es un trabajo de impresión.
type Job struct {
	TS      int64 // unix segundos
	User    string
	Printer string
	Pages   int64
	Doc     string
	Ref     string // identificador del trabajo en su origen (para no duplicar al reimportar)
	Source  string // "cups" o "csv"
}

// Result es lo leído de un archivo.
type Result struct {
	Jobs    []Job
	Skipped int // líneas que no se pudieron interpretar
}

// MaxLine evita leer líneas absurdamente largas.
const MaxLine = 64 * 1024

var cupsRe = regexp.MustCompile(`^(\S+) (\S+) (\d+) \[([^\]]+)\] (\S+) (\S+) (\S+) (\S+) ?(.*)$`)

// ParseCUPS lee el page_log de CUPS (formato por defecto):
//
//	impresora usuario id-trabajo [fecha] página copias facturación equipo nombre medio caras
//
// CUPS escribe una línea por página y, si hay "total", una línea final con el
// total del trabajo (página = "total", copias = páginas). Si existe la línea
// "total" se usa solo esa; si no, se suman las copias de cada página.
func ParseCUPS(r io.Reader) (Result, error) {
	type acc struct {
		job      Job
		total    int64
		hasTotal bool
		pages    int64
	}
	var order []string
	jobs := map[string]*acc{}
	var res Result
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 4096), MaxLine)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		m := cupsRe.FindStringSubmatch(line)
		if m == nil {
			res.Skipped++
			continue
		}
		ts, err := time.Parse("02/Jan/2006:15:04:05 -0700", m[4])
		copies, err2 := strconv.ParseInt(m[6], 10, 64)
		if err != nil || err2 != nil || copies < 0 {
			res.Skipped++
			continue
		}
		key := m[1] + "|" + m[2] + "|" + m[3] + "|" + ts.Format("2006-01-02")
		a := jobs[key]
		if a == nil {
			a = &acc{job: Job{TS: ts.Unix(), User: m[2], Printer: m[1], Ref: m[3], Source: "cups", Doc: docName(m[9])}}
			jobs[key] = a
			order = append(order, key)
		}
		if m[5] == "total" {
			a.hasTotal, a.total = true, a.total+copies
		} else if _, err := strconv.Atoi(m[5]); err == nil {
			a.pages += copies
		} else {
			res.Skipped++
		}
	}
	if err := sc.Err(); err != nil {
		return res, err
	}
	for _, k := range order {
		a := jobs[k]
		a.job.Pages = a.pages
		if a.hasTotal {
			a.job.Pages = a.total
		}
		if a.job.Pages > 0 {
			res.Jobs = append(res.Jobs, a.job)
		}
	}
	return res, nil
}

// docName saca el nombre del documento: es el campo que sigue al equipo de origen.
func docName(rest string) string {
	f := strings.Fields(rest)
	if len(f) == 0 {
		return ""
	}
	return f[0]
}

var colAliases = map[string][]string{
	"time":    {"time", "timecreated", "fecha", "date", "hora"},
	"user":    {"user", "usuario", "username"},
	"printer": {"printer", "impresora"},
	"pages":   {"pages", "paginas", "páginas", "pagesprinted"},
	"doc":     {"document", "documento", "doc"},
	"ref":     {"jobid", "job", "id"},
}

var timeLayouts = []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02 15:04:05", "02/01/2006 15:04:05", "02/01/2006 15:04", "2006-01-02"}

func parseTime(s string, loc *time.Location) (time.Time, bool) {
	s = strings.TrimSpace(s)
	for _, l := range timeLayouts {
		if t, err := time.ParseInLocation(l, s, loc); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// ParseCSV lee un CSV con cabecera. Columnas (nombres en español o inglés):
// Time/Fecha, User/Usuario, Printer/Impresora, Pages/Páginas y, opcionales,
// Document/Documento y JobId. Acepta coma o punto y coma, con o sin BOM.
func ParseCSV(r io.Reader, loc *time.Location) (Result, error) {
	br := bufio.NewReader(r)
	if b, err := br.Peek(3); err == nil && b[0] == 0xEF && b[1] == 0xBB && b[2] == 0xBF {
		br.Discard(3)
	}
	first, _ := br.Peek(512)
	cr := csv.NewReader(br)
	cr.FieldsPerRecord = -1
	cr.LazyQuotes = true
	if strings.Count(string(first), ";") > strings.Count(string(first), ",") {
		cr.Comma = ';'
	}
	head, err := cr.Read()
	if err != nil {
		return Result{}, fmt.Errorf("el archivo está vacío o no es un CSV")
	}
	idx := map[string]int{}
	for i, h := range head {
		h = strings.ToLower(strings.TrimSpace(h))
		for k, al := range colAliases {
			for _, a := range al {
				if h == a {
					if _, dup := idx[k]; !dup {
						idx[k] = i
					}
				}
			}
		}
	}
	for _, k := range []string{"time", "user", "printer", "pages"} {
		if _, ok := idx[k]; !ok {
			return Result{}, fmt.Errorf("falta la columna %q (se esperan: Time, User, Printer, Pages)", k)
		}
	}
	get := func(rec []string, k string) string {
		if i, ok := idx[k]; ok && i < len(rec) {
			return strings.TrimSpace(rec[i])
		}
		return ""
	}
	var res Result
	for {
		rec, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			res.Skipped++
			continue
		}
		t, okT := parseTime(get(rec, "time"), loc)
		pages, errP := strconv.ParseInt(get(rec, "pages"), 10, 64)
		user, printer := get(rec, "user"), get(rec, "printer")
		if !okT || errP != nil || pages <= 0 || user == "" || printer == "" {
			res.Skipped++
			continue
		}
		ref := get(rec, "ref")
		doc := get(rec, "doc")
		if ref == "" {
			ref = doc
		}
		res.Jobs = append(res.Jobs, Job{TS: t.Unix(), User: user, Printer: printer, Pages: pages, Doc: doc, Ref: ref, Source: "csv"})
	}
	return res, nil
}
