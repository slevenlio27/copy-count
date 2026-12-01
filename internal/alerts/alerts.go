// Package alerts calcula los avisos activos: límites de copias y impresoras
// que dejaron de responder. Se evalúan al consultarlos; no hay estado guardado.
package alerts

import (
	"fmt"
	"strings"
	"time"

	"github.com/slevenlio27/copy-count/internal/store"
	"github.com/slevenlio27/copy-count/internal/summary"
)

// OfflineAfter es cuánto sin una lectura correcta (con error de lectura) para avisar.
const OfflineAfter = 3 * time.Hour

// WarnRatio es el porcentaje del límite desde el que se avisa «cerca del límite».
const WarnRatio = 0.8

// Alert es un aviso activo.
type Alert struct {
	Kind      string `json:"kind"`     // "limit" o "offline"
	Severity  string `json:"severity"` // "warning" o "critical"
	PrinterID int64  `json:"printerId"`
	Printer   string `json:"printer"`
	Message   string `json:"message"`
	Value     int64  `json:"value,omitempty"`
	Limit     int64  `json:"limit,omitempty"`
}

func periodStart(now time.Time, period string) time.Time {
	if period == "month" {
		return time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	}
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
}

// Evaluate devuelve los avisos activos en el instante now, los críticos primero.
func Evaluate(st *store.Store, now time.Time) ([]Alert, error) {
	printers, err := st.Printers()
	if err != nil {
		return nil, err
	}
	rules, err := st.AlertRules()
	if err != nil {
		return nil, err
	}
	out := []Alert{}
	for _, p := range printers {
		if a, ok := offline(p, now); ok {
			out = append(out, a)
		}
	}
	cache := map[string][]summary.Row{}
	for _, r := range rules {
		start := periodStart(now, r.Period)
		key := r.Period
		rows, ok := cache[key]
		if !ok {
			if rows, err = summary.Range(st, start, now); err != nil {
				return nil, err
			}
			cache[key] = rows
		}
		used := map[int64]int64{}
		for _, row := range rows {
			if r.PrinterID != 0 && row.PrinterID != r.PrinterID {
				continue
			}
			v := row.Total
			if r.Metric == "color" {
				v = row.Color
			}
			if v != nil {
				used[row.PrinterID] += *v
			}
		}
		for _, p := range printers {
			if r.PrinterID != 0 && p.ID != r.PrinterID {
				continue
			}
			if a, ok := limitAlert(p, r, used[p.ID]); ok {
				out = append(out, a)
			}
		}
	}
	// críticos primero, conservando el orden dentro de cada grupo
	crit, warn := []Alert{}, []Alert{}
	for _, a := range out {
		if a.Severity == "critical" {
			crit = append(crit, a)
		} else {
			warn = append(warn, a)
		}
	}
	return append(crit, warn...), nil
}

func offline(p store.Printer, now time.Time) (Alert, bool) {
	if p.Mode != "snmp" || p.LastError == "" || strings.HasPrefix(p.LastError, "Aviso:") {
		return Alert{}, false
	}
	if p.LastReadAt != 0 && now.Sub(time.Unix(p.LastReadAt, 0)) < OfflineAfter {
		return Alert{}, false
	}
	msg := fmt.Sprintf("%s no responde", p.Name)
	if p.LastReadAt != 0 {
		msg += " desde " + time.Unix(p.LastReadAt, 0).In(now.Location()).Format("02/01/2006 15:04")
	} else {
		msg += " (nunca se pudo leer)"
	}
	return Alert{Kind: "offline", Severity: "critical", PrinterID: p.ID, Printer: p.Name, Message: msg}, true
}

func limitAlert(p store.Printer, r store.AlertRule, used int64) (Alert, bool) {
	if float64(used) < WarnRatio*float64(r.Limit) {
		return Alert{}, false
	}
	what := map[string]string{"total": "copias", "color": "copias a color"}[r.Metric]
	per := map[string]string{"day": "hoy", "month": "este mes"}[r.Period]
	a := Alert{Kind: "limit", PrinterID: p.ID, Printer: p.Name, Value: used, Limit: r.Limit}
	if used >= r.Limit {
		a.Severity = "critical"
		a.Message = fmt.Sprintf("%s superó el límite: %d de %d %s %s", p.Name, used, r.Limit, what, per)
	} else {
		a.Severity = "warning"
		a.Message = fmt.Sprintf("%s está cerca del límite: %d de %d %s %s", p.Name, used, r.Limit, what, per)
	}
	return a, true
}
