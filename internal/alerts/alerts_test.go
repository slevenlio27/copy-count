package alerts

import (
	"strings"
	"testing"
	"time"

	"github.com/slevenlio27/copy-count/internal/store"
)

func rd(t *testing.T, st *store.Store, id int64, ts time.Time, total, color int64) {
	t.Helper()
	if err := st.AddReading(store.Reading{PrinterID: id, TS: ts.Unix(), Total: &total, Color: &color, Source: "manual"}); err != nil {
		t.Fatal(err)
	}
}

func TestLimitAlerts(t *testing.T) {
	st, _ := store.Open(":memory:")
	defer st.Close()
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.Local)
	a, _ := st.AddPrinter(store.Printer{Name: "A", Mode: "manual"})
	b, _ := st.AddPrinter(store.Printer{Name: "B", Mode: "manual"})
	// A: hoy 90 copias (30 a color); B: hoy 10.
	rd(t, st, a, now.AddDate(0, 0, -1), 1000, 100)
	rd(t, st, a, now.Add(-time.Hour), 1090, 130)
	rd(t, st, b, now.AddDate(0, 0, -1), 500, 0)
	rd(t, st, b, now.Add(-time.Hour), 510, 0)

	if _, err := st.AddAlertRule(store.AlertRule{Metric: "total", Period: "day", Limit: 100}); err != nil { // cada impresora
		t.Fatal(err)
	}
	as, err := Evaluate(st, now)
	if err != nil || len(as) != 1 || as[0].Severity != "warning" || as[0].Printer != "A" || as[0].Value != 90 {
		t.Fatalf("90 de 100 debía ser aviso: %+v %v", as, err)
	}
	st.AddAlertRule(store.AlertRule{PrinterID: a, Metric: "color", Period: "month", Limit: 30})
	st.AddAlertRule(store.AlertRule{PrinterID: b, Metric: "total", Period: "day", Limit: 5})
	as, _ = Evaluate(st, now)
	if len(as) != 3 || as[0].Severity != "critical" || as[1].Severity != "critical" || as[2].Severity != "warning" {
		t.Fatalf("críticos primero: %+v", as)
	}
	for _, x := range as[:2] {
		if x.Value < x.Limit {
			t.Fatalf("crítico sin superar el límite: %+v", x)
		}
	}
}

func TestOfflineAlert(t *testing.T) {
	st, _ := store.Open(":memory:")
	defer st.Close()
	now := time.Now()
	id, _ := st.AddPrinter(store.Printer{Name: "Red", Mode: "snmp", Host: "10.0.0.9"})
	st.SetPollResult(id, "sin respuesta")
	if as, _ := Evaluate(st, now); len(as) != 1 || as[0].Kind != "offline" || as[0].Severity != "critical" {
		t.Fatalf("nunca leída: %+v", as)
	}
	rd(t, st, id, now.Add(-time.Hour), 10, 1) // leída hace 1 h: aún no avisa
	if as, _ := Evaluate(st, now); len(as) != 0 {
		t.Fatalf("lectura reciente: %+v", as)
	}
	if as, _ := Evaluate(st, now.Add(5*time.Hour)); len(as) != 1 {
		t.Fatalf("lectura vieja: %+v", as)
	}
	st.SetPollResult(id, "Aviso: color no cuadra")
	if as, _ := Evaluate(st, now.Add(5*time.Hour)); len(as) != 0 {
		t.Fatalf("un aviso de perfil no es una impresora caída: %+v", as)
	}
}

func TestRuleValidationAndCleanup(t *testing.T) {
	st, _ := store.Open(":memory:")
	defer st.Close()
	id, _ := st.AddPrinter(store.Printer{Name: "A", Mode: "manual"})
	for _, bad := range []store.AlertRule{{Metric: "x", Period: "day", Limit: 1}, {Metric: "total", Period: "week", Limit: 1}, {Metric: "total", Period: "day"}, {PrinterID: 99, Metric: "total", Period: "day", Limit: 1}} {
		if _, err := st.AddAlertRule(bad); err == nil {
			t.Errorf("%+v debía rechazarse", bad)
		}
	}
	st.AddAlertRule(store.AlertRule{PrinterID: id, Metric: "total", Period: "day", Limit: 10})
	st.DeletePrinter(id)
	if rs, _ := st.AlertRules(); len(rs) != 0 {
		t.Fatalf("las reglas de una impresora borrada deben borrarse: %+v", rs)
	}
}

func TestSupplyAlerts(t *testing.T) {
	st, _ := store.Open(":memory:")
	defer st.Close()
	id, _ := st.AddPrinter(store.Printer{Name: "Láser", Mode: "manual"})
	pc := func(v int) *int { return &v }
	st.ReplaceSupplies(id, []store.Supply{
		{Name: "Black Toner", Percent: pc(80), State: "level"},
		{Name: "Cyan Toner", Percent: pc(12), State: "level"},
		{Name: "Magenta Toner", Percent: pc(3), State: "level"},
		{Name: "Yellow Toner", State: "unknown"},
		{Name: "Waste Box", Waste: true, Percent: pc(92), State: "level"},
		{Name: "Waste Box 2", Waste: true, Percent: pc(40), State: "level"},
	})
	as, err := Evaluate(st, time.Now())
	if err != nil || len(as) != 3 {
		t.Fatalf("%+v %v", as, err)
	}
	if as[0].Severity != "critical" || !strings.Contains(as[0].Message, "Magenta") || as[1].Severity != "warning" || as[2].Severity != "warning" {
		t.Fatalf("%+v", as)
	}
	st.DeletePrinter(id)
	if sup, _ := st.Supplies(); len(sup) != 0 {
		t.Fatalf("al quitar la impresora se borran sus consumibles: %+v", sup)
	}
}

func TestQuotas(t *testing.T) {
	st, _ := store.Open(":memory:")
	defer st.Close()
	now := time.Date(2026, 3, 15, 12, 0, 0, 0, time.UTC)
	st.AddPrintJobs([]store.PrintJob{
		{TS: now.Add(-time.Hour).Unix(), User: "Ana", Printer: "P", Pages: 85, Source: "t", Ref: "1"},
		{TS: now.Add(-48 * time.Hour).Unix(), User: "ana", Printer: "P", Pages: 30, Source: "t", Ref: "2"},
		{TS: now.AddDate(0, -1, 0).Unix(), User: "Ana", Printer: "P", Pages: 999, Source: "t", Ref: "3"},
		{TS: now.Add(-time.Hour).Unix(), User: "Luis", Printer: "P", Pages: 10, Source: "t", Ref: "4"},
	})
	st.SetUserDept("Ana", "Ventas")
	st.SetUserDept("Luis", "Ventas")
	for _, q := range []store.Quota{
		{Scope: "user", Name: "Ana", Period: "day", Limit: 100},            // 85 hoy -> aviso
		{Scope: "user", Name: "ana", Period: "month", Limit: 100},          // 85+30 -> crítico
		{Scope: "department", Name: "Ventas", Period: "month", Limit: 500}, // 95 -> nada
	} {
		if _, err := st.AddQuota(q); err != nil {
			t.Fatal(err)
		}
	}
	as, err := Evaluate(st, now)
	if err != nil || len(as) != 2 {
		t.Fatalf("%+v %v", as, err)
	}
	if as[0].Severity != "critical" || as[0].Kind != "quota" || as[0].Value != 115 || as[1].Severity != "warning" || as[1].Value != 85 {
		t.Fatalf("%+v", as)
	}
	us, _ := QuotaUsage(st, now)
	if len(us) != 3 || us[2].Used != 95 {
		t.Fatalf("%+v", us)
	}
}

func TestQuotaValidation(t *testing.T) {
	st, _ := store.Open(":memory:")
	defer st.Close()
	for _, bad := range []store.Quota{
		{Scope: "x", Name: "a", Period: "day", Limit: 1}, {Scope: "user", Period: "day", Limit: 1},
		{Scope: "user", Name: "a", Period: "week", Limit: 1}, {Scope: "user", Name: "a", Period: "day"},
	} {
		if _, err := st.AddQuota(bad); err == nil {
			t.Errorf("%+v debía rechazarse", bad)
		}
	}
	id, err := st.AddQuota(store.Quota{Scope: "user", Name: " a ", Period: "day", Limit: 5})
	if err != nil {
		t.Fatal(err)
	}
	if qs, _ := st.Quotas(); len(qs) != 1 || qs[0].Name != "a" {
		t.Fatalf("%+v", qs)
	}
	st.DeleteQuota(id)
	if qs, _ := st.Quotas(); len(qs) != 0 {
		t.Fatalf("%+v", qs)
	}
}

func TestMonoRule(t *testing.T) {
	st, _ := store.Open(":memory:")
	defer st.Close()
	if _, err := st.AddAlertRule(store.AlertRule{Metric: "mono", Period: "day", Limit: 5}); err != nil {
		t.Fatal(err)
	}
}
