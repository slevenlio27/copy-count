package web

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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
