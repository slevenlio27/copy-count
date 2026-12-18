package web

import (
	"bytes"
	"encoding/json"
	"errors"
	"github.com/slevenlio27/copy-count/internal/discover"
	"github.com/slevenlio27/copy-count/internal/notify"
	"github.com/slevenlio27/copy-count/internal/push"
	"github.com/slevenlio27/copy-count/internal/summary"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/slevenlio27/copy-count/internal/snmpclient"
	"github.com/slevenlio27/copy-count/internal/snmpmock"
	"github.com/slevenlio27/copy-count/internal/store"
)

func do(t *testing.T, h http.Handler, method, url string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var rd *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, url, rd)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func TestFlowSNMPAndManual(t *testing.T) {
	st, _ := store.Open(":memory:")
	defer st.Close()
	h := (&Server{St: st}).Handler()

	agent := snmpmock.New("public")
	agent.SetCounter(snmpclient.OIDMarkerLifeCount, 1000)
	agent.SetCounter(".1.3.6.1.4.1.99.1", 100)
	agent.SetCounter(".1.3.6.1.4.1.99.2", 900)
	addr, err := agent.Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer agent.Close()

	w := do(t, h, "POST", "/api/printers", map[string]any{"name": "Red", "host": addr, "profile": "custom",
		"oidTotal": snmpclient.OIDMarkerLifeCount, "oidColor": "1.3.6.1.4.1.99.1", "oidMono": "1.3.6.1.4.1.99.2"})
	if w.Code != 200 {
		t.Fatalf("alta: %d %s", w.Code, w.Body)
	}
	var p store.Printer
	json.Unmarshal(w.Body.Bytes(), &p)
	if p.LastTotal == nil || *p.LastTotal != 1000 || p.LastError != "" {
		t.Fatalf("la primera lectura debía guardarse: %+v", p)
	}

	agent.AddCounter(snmpclient.OIDMarkerLifeCount, 25)
	agent.AddCounter(".1.3.6.1.4.1.99.1", 5)
	agent.AddCounter(".1.3.6.1.4.1.99.2", 20)
	if w := do(t, h, "POST", "/api/printers/1/poll", map[string]any{}); w.Code != 200 {
		t.Fatalf("poll: %d %s", w.Code, w.Body)
	}

	w = do(t, h, "GET", "/api/summary", nil)
	var rows []map[string]any
	json.Unmarshal(w.Body.Bytes(), &rows)
	if len(rows) != 1 || rows[0]["total"].(float64) != 25 || rows[0]["color"].(float64) != 5 || rows[0]["mono"].(float64) != 20 {
		t.Fatalf("resumen: %s", w.Body)
	}

	// manual
	do(t, h, "POST", "/api/printers", map[string]any{"name": "Taller", "mode": "manual"})
	do(t, h, "POST", "/api/printers/2/readings", map[string]any{"total": 500})
	if w := do(t, h, "POST", "/api/printers/2/readings", map[string]any{"total": -1}); w.Code != 400 {
		t.Fatalf("debía rechazar negativos: %d", w.Code)
	}
	if w := do(t, h, "POST", "/api/printers/2/poll", map[string]any{}); w.Code != 400 {
		t.Fatalf("poll manual debía fallar: %d", w.Code)
	}

	// Excel
	w = do(t, h, "GET", "/api/export.xlsx", nil)
	if w.Code != 200 || !strings.Contains(w.Header().Get("Content-Disposition"), ".xlsx") || w.Body.Len() < 1000 {
		t.Fatalf("export: %d", w.Code)
	}

	// CSRF: POST sin JSON
	req := httptest.NewRequest("POST", "/api/printers", strings.NewReader("name=x"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 415 {
		t.Fatalf("esperaba 415, got %d", rec.Code)
	}

	// index
	if w := do(t, h, "GET", "/", nil); w.Code != 200 || !strings.Contains(w.Body.String(), "Copy Count") {
		t.Fatal("index")
	}
}

func TestAutoDetectOnAdd(t *testing.T) {
	a := snmpmock.New("public")
	a.SetOID(snmpclient.OIDSysObjectID, "1.3.6.1.4.1.1248.1.1.3.1.3.8.2")
	a.SetString(snmpclient.OIDSysDescr, "EPSON L3250 Series")
	a.SetCounter(snmpclient.OIDMarkerLifeCount, 907)
	a.SetCounter(snmpclient.OIDEpsonColor, 370)
	a.SetCounter(snmpclient.OIDEpsonMono, 537)
	addr, err := a.Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	st, _ := store.Open(":memory:")
	defer st.Close()
	h := (&Server{St: st}).Handler()

	w := do(t, h, "POST", "/api/detect", map[string]any{"host": addr})
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"id":"epson"`) {
		t.Fatalf("detect: %d %s", w.Code, w.Body.String())
	}
	w = do(t, h, "POST", "/api/printers", map[string]any{"name": "Oficina", "host": addr}) // sin perfil
	var p store.Printer
	json.Unmarshal(w.Body.Bytes(), &p)
	if p.Profile != "epson" || p.LastColor == nil || *p.LastColor != 370 {
		t.Fatalf("esperaba perfil epson autodetectado con color: %+v", p)
	}
	w = do(t, h, "GET", "/api/profiles", nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"id":"hp"`) {
		t.Fatalf("profiles: %s", w.Body.String())
	}
}

type fakeDisc struct {
	err error
	st  discover.Status
}

func (f *fakeDisc) Start(c, cidr string) error { return f.err }
func (f *fakeDisc) Status() discover.Status    { return f.st }

func TestDiscoverEndpoints(t *testing.T) {
	st, _ := store.Open(":memory:")
	defer st.Close()
	st.AddPrinter(store.Printer{Name: "Ya", Host: "192.168.1.24:161"})
	fd := &fakeDisc{st: discover.Status{State: "done", Devices: []discover.Device{
		{Host: "192.168.1.24", Name: "L3250", Profile: "epson", SNMP: true},
		{Host: "192.168.1.30", Name: "Otra", Profile: "hp", SNMP: true},
	}}}
	h := (&Server{St: st, Disc: fd}).Handler()

	w := do(t, h, "POST", "/api/discover", map[string]string{"cidr": "192.168.1.0/24"})
	if w.Code != 202 {
		t.Fatalf("inicio: %d %s", w.Code, w.Body)
	}
	var got discover.Status
	json.Unmarshal(w.Body.Bytes(), &got)
	if len(got.Devices) != 2 || !got.Devices[0].Added || got.Devices[1].Added {
		t.Fatalf("marca de ya agregada: %+v", got.Devices)
	}
	for err, code := range map[error]int{discover.ErrBusy: 409, discover.ErrCooldown: 429, errors.New("rango"): 400} {
		fd.err = err
		if w := do(t, h, "POST", "/api/discover", map[string]string{}); w.Code != code {
			t.Errorf("%v: esperaba %d, fue %d", err, code, w.Code)
		}
	}
	if w := do(t, h, "GET", "/api/discover", nil); w.Code != 200 {
		t.Fatal(w.Code)
	}
}

func TestStatsEndpoint(t *testing.T) {
	st, _ := store.Open(":memory:")
	defer st.Close()
	id, _ := st.AddPrinter(store.Printer{Name: "M", Mode: "manual"})
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.Local)
	for _, rd := range []struct {
		ts            time.Time
		total, c, mon int64
	}{{now.AddDate(0, 0, -1), 100, 40, 60}, {now, 130, 50, 80}} {
		st.AddReading(store.Reading{PrinterID: id, TS: rd.ts.Unix(), Total: &rd.total, Color: &rd.c, Mono: &rd.mon, Source: "manual"})
	}
	h := (&Server{St: st, Now: func() time.Time { return now }}).Handler()
	w := do(t, h, "GET", "/api/stats?from=2026-12-01&to=2026-12-02&group=month", nil)
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	var got summary.Stats
	json.Unmarshal(w.Body.Bytes(), &got)
	if got.Group != "month" || len(got.Series) != 1 || got.Totals.Total != 30 || got.Totals.Color != 10 || got.Totals.Mono != 20 {
		t.Fatalf("%+v", got)
	}
	if w := do(t, h, "GET", "/api/stats?group=año", nil); w.Code != 400 {
		t.Fatalf("grupo inválido: %d", w.Code)
	}
}

func TestTrendsEndpoint(t *testing.T) {
	st, _ := store.Open(":memory:")
	defer st.Close()
	id, _ := st.AddPrinter(store.Printer{Name: "M", Mode: "manual"})
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.Local)
	for _, rd := range []struct {
		ts            time.Time
		total, c, mon int64
	}{{now.AddDate(0, -1, 0), 100, 40, 60}, {now, 130, 50, 80}} {
		st.AddReading(store.Reading{PrinterID: id, TS: rd.ts.Unix(), Total: &rd.total, Color: &rd.c, Mono: &rd.mon, Source: "manual"})
	}
	h := (&Server{St: st, Now: func() time.Time { return now }}).Handler()
	w := do(t, h, "GET", "/api/trends?months=3", nil)
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	var got summary.Trends
	json.Unmarshal(w.Body.Bytes(), &got)
	if got.Months != 3 || len(got.Series) != 3 || got.Periods[0] != "2026-10" || got.Periods[2] != "2026-12" {
		t.Fatalf("%+v", got)
	}
	if got.Series[2].Total != 30 || got.Series[2].Color != 10 || got.Series[2].Mono != 20 || len(got.Printers) != 1 || got.Printers[0].Totals.Total != 30 {
		t.Fatalf("%+v", got)
	}
	if w := do(t, h, "GET", "/api/trends", nil); w.Code != 200 {
		t.Fatalf("por defecto: %d", w.Code)
	}
	for _, q := range []string{"0", "25", "abc"} {
		if w := do(t, h, "GET", "/api/trends?months="+q, nil); w.Code != 400 {
			t.Fatalf("months=%s: %d", q, w.Code)
		}
	}
}

func TestCostsEndpointsAndStats(t *testing.T) {
	st, _ := store.Open(":memory:")
	defer st.Close()
	id, _ := st.AddPrinter(store.Printer{Name: "M", Mode: "manual"})
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.Local)
	for _, rd := range []struct {
		ts            time.Time
		total, c, mon int64
	}{{now.AddDate(0, 0, -1), 100, 40, 60}, {now, 130, 50, 80}} {
		st.AddReading(store.Reading{PrinterID: id, TS: rd.ts.Unix(), Total: &rd.total, Color: &rd.c, Mono: &rd.mon, Source: "manual"})
	}
	h := (&Server{St: st, Now: func() time.Time { return now }}).Handler()

	if w := do(t, h, "PUT", "/api/settings", map[string]any{"currency": "€", "costColor": 0.5, "costMono": 0.1}); w.Code != 200 {
		t.Fatalf("ajustes: %d %s", w.Code, w.Body)
	}
	if w := do(t, h, "PUT", "/api/settings", map[string]any{"currency": "$", "costColor": -1}); w.Code != 400 {
		t.Fatalf("precio negativo: %d", w.Code)
	}
	var set store.Settings
	json.Unmarshal(do(t, h, "GET", "/api/settings", nil).Body.Bytes(), &set)
	if set.Currency != "€" || set.CostColor != 0.5 || set.CostMono != 0.1 {
		t.Fatalf("%+v", set)
	}
	url := "/api/stats?from=2026-12-01&to=2026-12-02&group=month"
	var got summary.Stats
	json.Unmarshal(do(t, h, "GET", url, nil).Body.Bytes(), &got)
	if got.Totals.Cost != 7 { // color 10*0.5 + B/N 20*0.1
		t.Fatalf("costo global: %v", got.Totals.Cost)
	}
	// Precio propio solo para color.
	if w := do(t, h, "PUT", "/api/printers/1/costs", map[string]any{"costColor": 1.0, "costMono": nil}); w.Code != 200 {
		t.Fatalf("precio propio: %d %s", w.Code, w.Body)
	}
	json.Unmarshal(do(t, h, "GET", url, nil).Body.Bytes(), &got)
	if got.Totals.Cost != 12 || got.ByPrinter[0].Cost != 12 { // 10*1 + 20*0.1
		t.Fatalf("costo por impresora: %+v", got)
	}
	var sum []summary.Row
	json.Unmarshal(do(t, h, "GET", "/api/summary?from=2026-12-02", nil).Body.Bytes(), &sum)
	if len(sum) != 1 || sum[0].Cost != 12 {
		t.Fatalf("resumen del día: %+v", sum)
	}
	if w := do(t, h, "PUT", "/api/printers/99/costs", map[string]any{}); w.Code != 404 {
		t.Fatalf("404: %d", w.Code)
	}
	// Sin JSON no se aceptan escrituras (protección contra formularios de otras páginas).
	req := httptest.NewRequest("PUT", "/api/settings", strings.NewReader("currency=x"))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 415 {
		t.Fatalf("PUT sin JSON: %d", rec.Code)
	}
}

func TestAlertEndpoints(t *testing.T) {
	st, _ := store.Open(":memory:")
	defer st.Close()
	id, _ := st.AddPrinter(store.Printer{Name: "A", Mode: "manual"})
	h := (&Server{St: st}).Handler()
	if w := do(t, h, "POST", "/api/alert-rules", map[string]any{"printerId": id, "metric": "total", "period": "day", "limit": 50}); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if w := do(t, h, "POST", "/api/alert-rules", map[string]any{"metric": "total", "period": "day", "limit": 0}); w.Code != 400 {
		t.Fatalf("límite 0: %d", w.Code)
	}
	var rs []store.AlertRule
	json.Unmarshal(do(t, h, "GET", "/api/alert-rules", nil).Body.Bytes(), &rs)
	if len(rs) != 1 {
		t.Fatalf("%+v", rs)
	}
	if w := do(t, h, "GET", "/api/alerts", nil); w.Code != 200 || strings.TrimSpace(w.Body.String()) != "[]" {
		t.Fatalf("sin alertas debe ser []: %d %s", w.Code, w.Body)
	}
	if w := do(t, h, "DELETE", "/api/alert-rules/1", nil); w.Code != 200 {
		t.Fatal(w.Code)
	}
}

func TestNotifyEndpoints(t *testing.T) {
	st, _ := store.Open(":memory:")
	defer st.Close()
	var sentTo string
	h := (&Server{St: st, Send: func(c notify.Config, subj, body string, att []notify.Attachment) error {
		sentTo = c.To
		return nil
	}}).Handler()
	cfg := map[string]any{"emailEnabled": true, "smtpHost": "smtp.example.com", "smtpPort": 587, "security": "starttls",
		"username": "u", "password": "secreto", "from": "cc@example.com", "to": "a@example.com", "time": "20:00"}
	if w := do(t, h, "POST", "/api/notifications/send-now", nil); w.Code != 405 && w.Code != 404 {
		t.Logf("send-now antes de guardar: %d", w.Code)
	}
	if w := do(t, h, "PUT", "/api/notifications", cfg); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	w := do(t, h, "GET", "/api/notifications", nil)
	if strings.Contains(w.Body.String(), "secreto") || !strings.Contains(w.Body.String(), `"passwordSet":true`) {
		t.Fatalf("la contraseña no debe salir por la API: %s", w.Body)
	}
	// Sin contraseña en el PUT se conserva la guardada.
	cfg["password"] = ""
	cfg["to"] = "b@example.com"
	do(t, h, "PUT", "/api/notifications", cfg)
	if c, _ := notify.Load(st); c.Password != "secreto" || c.To != "b@example.com" {
		t.Fatalf("%+v", c)
	}
	// El cliente no puede falsear el estado interno.
	cfg["lastEmail"] = "2099-01-01"
	do(t, h, "PUT", "/api/notifications", cfg)
	if c, _ := notify.Load(st); c.LastEmail != "" {
		t.Fatalf("lastEmail manipulado: %q", c.LastEmail)
	}
	cfg["to"] = "mal"
	if w := do(t, h, "PUT", "/api/notifications", cfg); w.Code != 400 {
		t.Fatalf("destinatario inválido: %d", w.Code)
	}
	if w := do(t, h, "POST", "/api/notifications/send-now", map[string]any{}); w.Code != 200 || sentTo != "b@example.com" {
		t.Fatalf("send-now: %d %s %q", w.Code, w.Body, sentTo)
	}
	do(t, h, "PUT", "/api/notifications", map[string]any{"clearPassword": true, "emailEnabled": true, "smtpHost": "smtp.example.com", "smtpPort": 587, "security": "starttls", "from": "cc@example.com", "to": "b@example.com", "time": "20:00"})
	if c, _ := notify.Load(st); c.Password != "" {
		t.Fatal("clearPassword no borró la contraseña")
	}
}

func TestSuppliesEndpoint(t *testing.T) {
	st, _ := store.Open(":memory:")
	defer st.Close()
	id, _ := st.AddPrinter(store.Printer{Name: "A", Mode: "manual"})
	p := 40
	st.ReplaceSupplies(id, []store.Supply{{Name: "Black", Color: "black", Percent: &p, State: "level"}, {Name: "Cyan", State: "unknown"}})
	h := (&Server{St: st}).Handler()
	var got []store.Supply
	json.Unmarshal(do(t, h, "GET", "/api/supplies", nil).Body.Bytes(), &got)
	if len(got) != 2 || got[0].Percent == nil || *got[0].Percent != 40 || got[1].Percent != nil {
		t.Fatalf("%+v", got)
	}
}

func TestJobImportAndReports(t *testing.T) {
	st, _ := store.Open(":memory:")
	defer st.Close()
	st.SetSettings(store.Settings{Currency: "$", CostMono: 0.1})
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	h := (&Server{St: st, Now: func() time.Time { return now }}).Handler()
	log := "HP ana 1 [05/Dec/2026:10:00:00 +0000] total 10 - h doc - -\nHP luis 2 [05/Dec/2026:11:00:00 +0000] total 5 - h doc - -\nbasura\n"
	w := do(t, h, "POST", "/api/jobs/import", map[string]string{"format": "cups", "data": log})
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"imported":2`) || !strings.Contains(w.Body.String(), `"skipped":1`) {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	w = do(t, h, "POST", "/api/jobs/import", map[string]string{"format": "cups", "data": log})
	if !strings.Contains(w.Body.String(), `"imported":0`) || !strings.Contains(w.Body.String(), `"duplicates":2`) {
		t.Fatalf("reimportación: %s", w.Body)
	}
	if w := do(t, h, "POST", "/api/jobs/import", map[string]string{"format": "pdf", "data": ""}); w.Code != 400 {
		t.Fatal(w.Code)
	}
	if w := do(t, h, "PUT", "/api/jobs/users", map[string]string{"user": "ana", "dept": "Ventas"}); w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	do(t, h, "PUT", "/api/jobs/users", map[string]string{"user": "luis", "dept": "Ventas"})
	var rep []struct {
		Key   string
		Pages int64
		Cost  float64
	}
	json.Unmarshal(do(t, h, "GET", "/api/jobs/report?from=2026-12-01&to=2026-12-06&by=department", nil).Body.Bytes(), &rep)
	if len(rep) != 1 || rep[0].Key != "Ventas" || rep[0].Pages != 15 || rep[0].Cost != 1.5 {
		t.Fatalf("%+v", rep)
	}
	json.Unmarshal(do(t, h, "GET", "/api/jobs/report?from=2026-12-06&to=2026-12-06&by=user", nil).Body.Bytes(), &rep)
	if len(rep) != 0 {
		t.Fatalf("otro día: %+v", rep)
	}
	if w := do(t, h, "GET", "/api/jobs/report?by=zzz", nil); w.Code != 400 {
		t.Fatal(w.Code)
	}
	if w := do(t, h, "GET", "/api/jobs/report.xlsx?from=2026-12-01&to=2026-12-06&by=user", nil); w.Code != 200 || w.Body.Len() < 1000 {
		t.Fatal(w.Code, w.Body.Len())
	}
}

func TestSuggestProfileAPI(t *testing.T) {
	st, _ := store.Open(":memory:")
	defer st.Close()
	h := (&Server{St: st}).Handler()
	walk, err := os.ReadFile("../profiles/testdata/epson.walk")
	if err != nil {
		t.Fatal(err)
	}
	w := do(t, h, "POST", "/api/profiles/suggest", map[string]any{"walk": string(walk)})
	if w.Code != 200 || !strings.Contains(w.Body.String(), "1.3.6.1.4.1.1248.1.2.2.27.1.1.3.1.1") || !strings.Contains(w.Body.String(), `\"verified\": true`) {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if w := do(t, h, "POST", "/api/profiles/suggest", map[string]any{"walk": "hola"}); w.Code != 400 {
		t.Fatal(w.Code)
	}
}

func TestBackupAndRestoreAPI(t *testing.T) {
	dir := t.TempDir()
	dbp := filepath.Join(dir, "x.db")
	st, err := store.Open(dbp)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	h := (&Server{St: st, DBPath: dbp}).Handler()
	w := do(t, h, "GET", "/api/backup", nil)
	if w.Code != 200 || !strings.HasPrefix(w.Body.String(), "SQLite format 3") {
		t.Fatalf("%d", w.Code)
	}
	req := httptest.NewRequest("POST", "/api/restore", bytes.NewReader(w.Body.Bytes()))
	req.Header.Set("X-Requested-With", "copy-count")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"pending":true`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if _, err := os.Stat(store.PendingRestorePath(dbp)); err != nil {
		t.Fatal("debe quedar pendiente")
	}
	req = httptest.NewRequest("POST", "/api/restore", strings.NewReader("no soy sqlite"))
	req.Header.Set("X-Requested-With", "copy-count")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 400 {
		t.Fatalf("archivo inválido: %d", rec.Code)
	}
	if w := do(t, h, "DELETE", "/api/restore", nil); w.Code != 200 {
		t.Fatal(w.Code)
	}
	if _, err := os.Stat(store.PendingRestorePath(dbp)); err == nil {
		t.Fatal("debe cancelarse")
	}
}

func TestClientsAndReceipt(t *testing.T) {
	st, _ := store.Open(":memory:")
	defer st.Close()
	h := (&Server{St: st}).Handler()
	do(t, h, "POST", "/api/printers", map[string]any{"name": "Manual", "mode": "manual"})
	if w := do(t, h, "PUT", "/api/business", map[string]any{"name": "Mi negocio", "prefix": "R", "taxRate": 16}); w.Code != 200 {
		t.Fatalf("negocio: %d %s", w.Code, w.Body)
	}
	if w := do(t, h, "PUT", "/api/business", map[string]any{"prefix": "a b"}); w.Code != 400 {
		t.Errorf("prefijo con espacio debía fallar: %d", w.Code)
	}
	if w := do(t, h, "POST", "/api/clients", map[string]any{"name": ""}); w.Code != 400 {
		t.Errorf("cliente sin nombre debía fallar: %d", w.Code)
	}
	if w := do(t, h, "POST", "/api/clients", map[string]any{"name": "X", "printers": []int{99}}); w.Code != 400 {
		t.Errorf("impresora inexistente debía fallar: %d", w.Code)
	}
	if w := do(t, h, "POST", "/api/clients", map[string]any{"name": "Cliente Uno", "printers": []int{1}}); w.Code != 200 {
		t.Fatalf("alta cliente: %d %s", w.Code, w.Body)
	}
	if w := do(t, h, "PUT", "/api/clients/2", map[string]any{"name": "Cliente 1", "printers": []int{1}}); w.Code != 200 {
		t.Fatalf("edición: %d %s", w.Code, w.Body)
	}
	w := do(t, h, "GET", "/api/clients/2/receipt.pdf?lang=en", nil)
	if w.Code != 200 || w.Header().Get("Content-Type") != "application/pdf" || !strings.HasPrefix(w.Body.String(), "%PDF-") {
		t.Fatalf("recibo: %d %s", w.Code, w.Header())
	}
	if !strings.Contains(w.Header().Get("Content-Disposition"), "R-0002-") {
		t.Errorf("nombre de archivo: %s", w.Header().Get("Content-Disposition"))
	}
	if w := do(t, h, "GET", "/api/clients/2/receipt.pdf?lang=xx", nil); w.Code != 400 {
		t.Errorf("idioma inválido: %d", w.Code)
	}
	if w := do(t, h, "GET", "/api/clients/9/receipt.pdf", nil); w.Code != 400 {
		t.Errorf("cliente inexistente: %d", w.Code)
	}
	if w := do(t, h, "DELETE", "/api/clients/2", nil); w.Code != 200 {
		t.Fatalf("baja: %d", w.Code)
	}
}

func TestPushEndpoints(t *testing.T) {
	var mu sync.Mutex
	var texts []string
	tg := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var m map[string]any
		json.NewDecoder(r.Body).Decode(&m)
		mu.Lock()
		texts = append(texts, r.URL.Path+" "+m["text"].(string))
		mu.Unlock()
		w.Write([]byte(`{"ok":true}`))
	}))
	defer tg.Close()
	st, _ := store.Open(":memory:")
	defer st.Close()
	h := (&Server{St: st, TelegramAPI: tg.URL}).Handler()
	cfg := map[string]any{"telegramEnabled": true, "telegramToken": "123456:ABCDEFGHIJKL", "telegramChatId": "42"}
	if w := do(t, h, "PUT", "/api/push", map[string]any{"telegramEnabled": true, "telegramToken": "mal", "telegramChatId": "42"}); w.Code != 400 {
		t.Fatalf("token inválido: %d", w.Code)
	}
	if w := do(t, h, "PUT", "/api/push", cfg); w.Code != 200 || strings.Contains(w.Body.String(), "ABCDEFGHIJKL") || !strings.Contains(w.Body.String(), `"telegramTokenSet":true`) {
		t.Fatalf("guardar: %d %s", w.Code, w.Body)
	}
	// guardar sin token conserva el guardado
	do(t, h, "PUT", "/api/push", map[string]any{"telegramEnabled": true, "telegramChatId": "43"})
	if c, _ := push.Load(st); c.TelegramToken != "123456:ABCDEFGHIJKL" || c.TelegramChatID != "43" {
		t.Fatalf("debía conservar el token: %+v", c)
	}
	// la prueba usa lo enviado en el formulario (con el token guardado)
	if w := do(t, h, "POST", "/api/push/test", map[string]any{"telegramEnabled": true, "telegramChatId": "99", "channel": "telegram"}); w.Code != 200 {
		t.Fatalf("prueba: %d %s", w.Code, w.Body)
	}
	if len(texts) != 1 || !strings.HasPrefix(texts[0], "/bot123456:ABCDEFGHIJKL/sendMessage ") {
		t.Fatalf("Telegram recibió: %v", texts)
	}
	if w := do(t, h, "POST", "/api/push/test", map[string]any{"channel": "webhook"}); w.Code != 502 {
		t.Fatalf("webhook apagado: %d", w.Code)
	}
}

func TestQuotasAPI(t *testing.T) {
	st, _ := store.Open(":memory:")
	defer st.Close()
	h := (&Server{St: st}).Handler()
	if w := do(t, h, "POST", "/api/quotas", map[string]any{"scope": "user", "name": "Ana", "period": "day", "limit": 0}); w.Code != 400 {
		t.Fatalf("límite 0 debe rechazarse: %d", w.Code)
	}
	w := do(t, h, "POST", "/api/quotas", map[string]any{"scope": "department", "name": "Ventas", "period": "month", "limit": 200})
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	var us []map[string]any
	json.Unmarshal(w.Body.Bytes(), &us)
	if len(us) != 1 || us[0]["name"] != "Ventas" || us[0]["used"].(float64) != 0 {
		t.Fatalf("%v", us)
	}
	id := int(us[0]["id"].(float64))
	do(t, h, "DELETE", "/api/quotas/"+strconv.Itoa(id), nil)
	json.Unmarshal(do(t, h, "GET", "/api/quotas", nil).Body.Bytes(), &us)
	if len(us) != 0 {
		t.Fatalf("%v", us)
	}
}
