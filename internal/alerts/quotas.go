package alerts

import (
	"fmt"
	"strings"
	"time"

	"github.com/slevenlio27/copy-count/internal/store"
)

// Usage es el consumo de un tope (usuario o departamento) en su periodo actual.
type Usage struct {
	store.Quota
	Used int64 `json:"used"`
}

// QuotaUsage calcula cuántas páginas lleva cada tope en el periodo en curso.
func QuotaUsage(st *store.Store, now time.Time) ([]Usage, error) {
	qs, err := st.Quotas()
	if err != nil {
		return nil, err
	}
	type key struct{ period, by string }
	cache := map[key][]store.JobUsage{}
	out := make([]Usage, 0, len(qs))
	for _, q := range qs {
		by := map[string]string{"user": "user", "department": "department"}[q.Scope]
		k := key{q.Period, by}
		rows, ok := cache[k]
		if !ok {
			from := periodStart(now, q.Period)
			if rows, err = st.JobReport(from.Unix(), now.Unix()+1, by); err != nil {
				return nil, err
			}
			cache[k] = rows
		}
		u := Usage{Quota: q}
		for _, r := range rows {
			if strings.EqualFold(r.Key, q.Name) {
				u.Used += r.Pages
			}
		}
		out = append(out, u)
	}
	return out, nil
}

func quotaAlert(u Usage) (Alert, bool) {
	if float64(u.Used) < WarnRatio*float64(u.Limit) {
		return Alert{}, false
	}
	who := map[string]string{"user": "El usuario ", "department": "El departamento "}[u.Scope] + u.Name
	per := map[string]string{"day": "hoy", "month": "este mes"}[u.Period]
	a := Alert{Kind: "quota", Value: u.Used, Limit: u.Limit}
	if u.Used >= u.Limit {
		a.Severity = "critical"
		a.Message = fmt.Sprintf("%s llegó al tope: %d de %d páginas %s", who, u.Used, u.Limit, per)
	} else {
		a.Severity = "warning"
		a.Message = fmt.Sprintf("%s está cerca del tope: %d de %d páginas %s", who, u.Used, u.Limit, per)
	}
	return a, true
}
