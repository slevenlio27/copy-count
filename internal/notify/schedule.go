package notify

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/slevenlio27/copy-count/internal/store"
)

const xlsxType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"

func day(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

// due: ya pasó la hora de hoy y la tarea no corrió hoy (así se recupera si el programa estaba apagado a esa hora).
func due(now time.Time, hhmm, last string) bool {
	t, err := time.ParseInLocation("15:04", hhmm, now.Location())
	if err != nil {
		return false
	}
	at := time.Date(now.Year(), now.Month(), now.Day(), t.Hour(), t.Minute(), 0, 0, now.Location())
	return !now.Before(at) && last != now.Format("2006-01-02")
}

// SendDaily envía por correo el resumen del día d (con el Excel del mes en curso si Attach).
func SendDaily(st *store.Store, c Config, send Sender, d time.Time) error {
	body, err := DailyText(st, d)
	if err != nil {
		return err
	}
	var att []Attachment
	if c.Attach {
		from := time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, d.Location())
		data, err := ExcelRange(st, from, d)
		if err != nil {
			return err
		}
		att = append(att, Attachment{Name: fmt.Sprintf("copy-count_%s_%s.xlsx", from.Format("2006-01-02"), d.Format("2006-01-02")), Data: data, Type: xlsxType})
	}
	return send(c, "Copy Count - resumen del "+d.Format("02/01/2006"), body, att)
}

// exportPeriod devuelve el rango que corresponde exportar hoy según la frecuencia
// (ok=false: hoy no toca).
func exportPeriod(freq string, now time.Time) (from, to time.Time, ok bool) {
	d := day(now)
	switch freq {
	case "daily":
		return d, d, true
	case "weekly": // domingo: de lunes a domingo
		if d.Weekday() != time.Sunday {
			return
		}
		return d.AddDate(0, 0, -6), d, true
	case "monthly": // último día del mes
		if d.AddDate(0, 0, 1).Month() == d.Month() {
			return
		}
		return time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, d.Location()), d, true
	}
	return
}

// SaveExport guarda el Excel del rango en dir y devuelve la ruta.
func SaveExport(st *store.Store, dir string, from, to time.Time) (string, error) {
	data, err := ExcelRange(st, from, to)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, fmt.Sprintf("copy-count_%s_%s.xlsx", from.Format("2006-01-02"), to.Format("2006-01-02")))
	return path, os.WriteFile(path, data, 0o644)
}

// Scheduler ejecuta las tareas programadas.
type Scheduler struct {
	St   *store.Store
	Send Sender
	Now  func() time.Time
}

func (s *Scheduler) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// Tick ejecuta lo que toque ahora. Devuelve los errores de las tareas (la hora
// de la tarea se marca como hecha aunque falle, para no reintentar cada minuto).
func (s *Scheduler) Tick() []error {
	now := s.now()
	c, err := Load(s.St)
	if err != nil {
		return []error{err}
	}
	var errs []error
	ran := false
	today := now.Format("2006-01-02")
	if c.EmailEnabled && due(now, c.Time, c.LastEmail) {
		c.LastEmail, ran = today, true
		if err := Save(s.St, c); err == nil {
			if err := SendDaily(s.St, c, s.Send, day(now)); err != nil {
				errs = append(errs, fmt.Errorf("correo diario: %w", err))
			}
		}
	}
	if c.ExportFreq != "" && due(now, c.Time, c.LastExport) {
		c.LastExport, ran = today, true
		if err := Save(s.St, c); err == nil {
			if from, to, ok := exportPeriod(c.ExportFreq, now); ok {
				if _, err := SaveExport(s.St, c.ExportDir, from, to); err != nil {
					errs = append(errs, fmt.Errorf("exporte programado: %w", err))
				}
			}
		}
	}
	if ran {
		if len(errs) > 0 {
			c.LastResult = now.Format("02/01/2006 15:04") + " - error: " + errs[0].Error()
		} else {
			c.LastResult = now.Format("02/01/2006 15:04") + " - correcto"
		}
		Save(s.St, c)
	}
	return errs
}

// Run revisa las tareas cada minuto hasta que ctx termine.
func (s *Scheduler) Run(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		for _, err := range s.Tick() {
			log.Printf("notify: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
