package notify

import (
	"bufio"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/slevenlio27/copy-count/internal/store"
)

func okConfig() Config {
	c := Default()
	c.EmailEnabled, c.SMTPHost, c.From, c.To = true, "smtp.example.com", "Copy Count <cc@example.com>", "a@example.com, b@example.com"
	return c
}

func TestValidate(t *testing.T) {
	if err := okConfig().Validate(); err != nil {
		t.Fatal(err)
	}
	bad := map[string]func(*Config){
		"hora":         func(c *Config) { c.Time = "25:00" },
		"destinatario": func(c *Config) { c.To = "no-es-correo" },
		"sin destino":  func(c *Config) { c.To = " , " },
		"remitente":    func(c *Config) { c.From = "x" },
		"servidor":     func(c *Config) { c.SMTPHost = "" },
		"seguridad":    func(c *Config) { c.Security = "ssl3" },
		"frecuencia":   func(c *Config) { c.ExportFreq = "hourly" },
		"sin carpeta":  func(c *Config) { c.ExportFreq = "daily" },
		"inyección":    func(c *Config) { c.SMTPHost = "a\r\nRCPT TO:x" },
	}
	for name, mod := range bad {
		c := okConfig()
		mod(&c)
		if c.Validate() == nil {
			t.Errorf("%s debía rechazarse", name)
		}
	}
	off := Default() // apagado: no exige campos de correo
	if err := off.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestDueAndExportPeriod(t *testing.T) {
	at := func(d string, h, m int) time.Time {
		x, _ := time.ParseInLocation("2006-01-02", d, time.Local)
		return x.Add(time.Duration(h)*time.Hour + time.Duration(m)*time.Minute)
	}
	if due(at("2026-12-01", 19, 59), "20:00", "") || !due(at("2026-12-01", 20, 0), "20:00", "") || !due(at("2026-12-01", 23, 0), "20:00", "2026-11-30") {
		t.Fatal("hora de ejecución")
	}
	if due(at("2026-12-01", 21, 0), "20:00", "2026-12-01") {
		t.Fatal("no debe repetirse el mismo día")
	}
	if f, to, ok := exportPeriod("weekly", at("2026-12-06", 20, 0)); !ok || f.Format("2006-01-02") != "2026-11-30" || to.Format("2006-01-02") != "2026-12-06" {
		t.Fatalf("semanal: %v %v %v", f, to, ok)
	}
	if _, _, ok := exportPeriod("weekly", at("2026-12-05", 20, 0)); ok {
		t.Fatal("semanal solo domingo")
	}
	if f, to, ok := exportPeriod("monthly", at("2026-12-31", 20, 0)); !ok || f.Format("2006-01-02") != "2026-12-01" || to.Day() != 31 {
		t.Fatalf("mensual: %v %v %v", f, to, ok)
	}
	if _, _, ok := exportPeriod("monthly", at("2026-12-30", 20, 0)); ok {
		t.Fatal("mensual solo el último día")
	}
}

func seeded(t *testing.T, now time.Time) *store.Store {
	t.Helper()
	st, _ := store.Open(":memory:")
	t.Cleanup(func() { st.Close() })
	id, _ := st.AddPrinter(store.Printer{Name: "Recepción", Mode: "manual"})
	for _, r := range []struct {
		ts      time.Time
		tot, co int64
	}{{now.AddDate(0, 0, -1), 100, 10}, {now.Add(-time.Hour), 130, 15}} {
		st.AddReading(store.Reading{PrinterID: id, TS: r.ts.Unix(), Total: &r.tot, Color: &r.co, Source: "manual"})
	}
	st.SetSettings(store.Settings{Currency: "$", CostColor: 1, CostMono: 0.5})
	st.AddAlertRule(store.AlertRule{Metric: "total", Period: "day", Limit: 20})
	return st
}

func TestSchedulerSendsOnceAndExports(t *testing.T) {
	now := time.Date(2026, 12, 6, 20, 5, 0, 0, time.Local) // domingo
	st := seeded(t, now)
	dir := filepath.Join(t.TempDir(), "exportes")
	c := okConfig()
	c.Attach, c.ExportFreq, c.ExportDir = true, "weekly", dir
	if err := Save(st, c); err != nil {
		t.Fatal(err)
	}
	var sent []string
	var atts []int
	s := &Scheduler{St: st, Now: func() time.Time { return now }, Send: func(c Config, subj, body string, att []Attachment) error {
		sent = append(sent, subj+"\n"+body)
		atts = append(atts, len(att))
		return nil
	}}
	if errs := s.Tick(); len(errs) != 0 {
		t.Fatal(errs)
	}
	s.Tick() // el mismo día no repite
	if len(sent) != 1 || atts[0] != 1 {
		t.Fatalf("correos: %d %v", len(sent), atts)
	}
	for _, want := range []string{"06/12/2026", "Recepción", "Total: 30", "Color: 5", "Costo: $ 17.50", "superó el límite"} {
		if !strings.Contains(sent[0], want) {
			t.Errorf("falta %q en:\n%s", want, sent[0])
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "copy-count_2026-11-30_2026-12-06.xlsx")); err != nil {
		t.Fatalf("exporte semanal: %v", err)
	}
	if got, _ := Load(st); !strings.HasSuffix(got.LastResult, "correcto") || got.LastEmail != "2026-12-06" {
		t.Fatalf("estado: %+v", got)
	}
}

func TestSchedulerReportsErrorOnce(t *testing.T) {
	now := time.Date(2026, 12, 1, 21, 0, 0, 0, time.Local)
	st := seeded(t, now)
	Save(st, okConfig())
	calls := 0
	s := &Scheduler{St: st, Now: func() time.Time { return now }, Send: func(Config, string, string, []Attachment) error { calls++; return errors.New("rechazado") }}
	if errs := s.Tick(); len(errs) != 1 {
		t.Fatalf("%v", errs)
	}
	s.Tick()
	if calls != 1 {
		t.Fatalf("no debe reintentar cada minuto: %d", calls)
	}
	if got, _ := Load(st); !strings.Contains(got.LastResult, "rechazado") {
		t.Fatalf("%+v", got)
	}
}

// fakeSMTP es un servidor SMTP mínimo (sin TLS) que guarda el mensaje recibido.
func fakeSMTP(t *testing.T) (addr string, got func() (from string, rcpt []string, data string)) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	var mu sync.Mutex
	var from, data string
	var rcpt []string
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		r := bufio.NewReader(c)
		w := func(s string) { c.Write([]byte(s + "\r\n")) }
		w("220 fake")
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			cmd := strings.ToUpper(strings.TrimSpace(line))
			switch {
			case strings.HasPrefix(cmd, "EHLO"), strings.HasPrefix(cmd, "HELO"):
				w("250-fake")
				w("250 AUTH PLAIN")
			case strings.HasPrefix(cmd, "AUTH"):
				w("235 ok")
			case strings.HasPrefix(cmd, "MAIL FROM"):
				mu.Lock()
				from = strings.TrimSpace(line[10:])
				mu.Unlock()
				w("250 ok")
			case strings.HasPrefix(cmd, "RCPT TO"):
				mu.Lock()
				rcpt = append(rcpt, strings.TrimSpace(line[8:]))
				mu.Unlock()
				w("250 ok")
			case cmd == "DATA":
				w("354 go")
				var sb strings.Builder
				for {
					l, _ := r.ReadString('\n')
					if l == ".\r\n" {
						break
					}
					sb.WriteString(l)
				}
				mu.Lock()
				data = sb.String()
				mu.Unlock()
				w("250 queued")
			case cmd == "QUIT":
				w("221 bye")
				return
			default:
				w("250 ok")
			}
		}
	}()
	return ln.Addr().String(), func() (string, []string, string) {
		mu.Lock()
		defer mu.Unlock()
		return from, rcpt, data
	}
}

func TestSMTPSend(t *testing.T) {
	addr, got := fakeSMTP(t)
	host, port, _ := net.SplitHostPort(addr)
	c := okConfig()
	c.SMTPHost, c.Security, c.Username, c.Password = host, "none", "user", "pw"
	c.SMTPPort = atoi(port)
	err := SMTP(c, "Resumen ñandú", "Hola mundo", []Attachment{{Name: "a.xlsx", Data: []byte("datos"), Type: xlsxType}})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond)
	from, rcpt, data := got()
	if from != "FROM:<cc@example.com>" && !strings.Contains(from, "cc@example.com") {
		t.Fatalf("from: %q", from)
	}
	if len(rcpt) != 2 {
		t.Fatalf("destinatarios: %v", rcpt)
	}
	for _, want := range []string{"Subject: =?utf-8?q?Resumen_=C3=B1and=C3=BA?=", "To: a@example.com, b@example.com", "filename=\"a.xlsx\"", "multipart/mixed"} {
		if !strings.Contains(data, want) {
			t.Errorf("falta %q en el mensaje:\n%s", want, data)
		}
	}
}

func atoi(s string) int {
	n := 0
	for _, c := range s {
		n = n*10 + int(c-'0')
	}
	return n
}
