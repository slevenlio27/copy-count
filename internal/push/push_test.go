package push

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/slevenlio27/copy-count/internal/notify"
	"github.com/slevenlio27/copy-count/internal/store"
)

type hits struct {
	mu   sync.Mutex
	tg   []map[string]any
	wh   []webhookPayload
	hdr  http.Header
	fail bool
	path string
}

func server(h *hits) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		h.mu.Lock()
		defer h.mu.Unlock()
		if h.fail {
			w.WriteHeader(500)
			w.Write([]byte(`{"ok":false,"description":"Bad Request: chat not found"}`))
			return
		}
		if strings.HasPrefix(r.URL.Path, "/bot") {
			h.path = r.URL.Path
			var m map[string]any
			json.Unmarshal(b, &m)
			h.tg = append(h.tg, m)
			w.Write([]byte(`{"ok":true}`))
			return
		}
		var p webhookPayload
		json.Unmarshal(b, &p)
		h.wh = append(h.wh, p)
		h.hdr = r.Header.Clone()
		w.WriteHeader(204)
	}))
}

func pct(n int) *int { return &n }

func setup(t *testing.T) (*store.Store, int64) {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	id, _ := st.AddPrinter(store.Printer{Name: "Laser", Mode: "manual"})
	return st, id
}

func level(t *testing.T, st *store.Store, id int64, black int) {
	t.Helper()
	if err := st.ReplaceSupplies(id, []store.Supply{
		{PrinterID: id, Name: "Tóner negro", State: "level", Percent: pct(black)},
		{PrinterID: id, Name: "Tóner cian", State: "level", Percent: pct(80)},
	}); err != nil {
		t.Fatal(err)
	}
}

func cfg(url string) Config {
	return Config{TelegramEnabled: true, TelegramToken: "123456:ABCDEFGHIJKL", TelegramChatID: "-1001",
		WebhookEnabled: true, WebhookURL: url + "/hook", WebhookSecret: "s3"}
}

func TestValidate(t *testing.T) {
	if err := cfg("http://x.test").Validate(); err != nil {
		t.Fatal(err)
	}
	for name, mod := range map[string]func(*Config){
		"token":   func(c *Config) { c.TelegramToken = "abc" },
		"chat":    func(c *Config) { c.TelegramChatID = "hola mundo" },
		"esquema": func(c *Config) { c.WebhookURL = "file:///etc/passwd" },
		"sin url": func(c *Config) { c.WebhookURL = "" },
		"secreto": func(c *Config) { c.WebhookSecret = "a\r\nX: y" },
	} {
		c := cfg("http://x.test")
		mod(&c)
		if c.Validate() == nil {
			t.Errorf("%s debía rechazarse", name)
		}
	}
	if (Config{}).Validate() != nil {
		t.Error("todo apagado es válido")
	}
}

func TestCheckSendsOnceAndOnEscalation(t *testing.T) {
	h := &hits{}
	srv := server(h)
	defer srv.Close()
	st, id := setup(t)
	if err := Save(st, cfg(srv.URL)); err != nil {
		t.Fatal(err)
	}
	n := &Notifier{St: st, TelegramAPI: srv.URL}
	now := time.Now()

	level(t, st, id, 50)
	if sent, errs := n.Check(now); len(sent) != 0 || len(errs) != 0 || len(h.tg) != 0 {
		t.Fatalf("sin consumibles bajos no se envía nada: %v %v", sent, errs)
	}
	level(t, st, id, 12)
	sent, errs := n.Check(now)
	if len(errs) != 0 || len(sent) != 1 || len(h.tg) != 1 || len(h.wh) != 1 {
		t.Fatalf("debía enviarse 1 aviso por canal: %v %v tg=%d wh=%d", sent, errs, len(h.tg), len(h.wh))
	}
	if !strings.Contains(h.tg[0]["text"].(string), "Tóner negro") || h.tg[0]["chat_id"] != "-1001" || h.path != "/bot123456:ABCDEFGHIJKL/sendMessage" {
		t.Fatalf("mensaje de Telegram: %v %s", h.tg[0], h.path)
	}
	if h.hdr.Get("X-Copy-Count-Secret") != "s3" || h.wh[0].Event != "supply_low" || len(h.wh[0].Alerts) != 1 || h.wh[0].Text != h.wh[0].Content {
		t.Fatalf("webhook: %+v %v", h.wh[0], h.hdr)
	}
	// misma situación: no repite
	n.Check(now)
	if len(h.tg) != 1 {
		t.Fatal("no debe repetir el mismo aviso")
	}
	// empeora a crítico: avisa de nuevo
	level(t, st, id, 4)
	if sent, _ := n.Check(now); len(sent) != 1 || sent[0].Severity != "critical" || len(h.tg) != 2 {
		t.Fatalf("debía avisar al pasar a crítico: %v", sent)
	}
	// se repone y vuelve a bajar: avisa otra vez
	level(t, st, id, 100)
	n.Check(now)
	level(t, st, id, 10)
	if sent, _ := n.Check(now); len(sent) != 1 || len(h.tg) != 3 {
		t.Fatalf("tras reponer debía avisar de nuevo: %v", sent)
	}
}

func TestFailureRetriesAndHidesToken(t *testing.T) {
	h := &hits{fail: true}
	srv := server(h)
	defer srv.Close()
	st, id := setup(t)
	c := cfg(srv.URL)
	c.WebhookEnabled = false
	Save(st, c)
	level(t, st, id, 10)
	n := &Notifier{St: st, TelegramAPI: srv.URL}
	sent, errs := n.Check(time.Now())
	if len(sent) != 0 || len(errs) != 1 || !strings.Contains(errs[0].Error(), "chat not found") {
		t.Fatalf("debía fallar con la causa: %v %v", sent, errs)
	}
	h.mu.Lock()
	h.fail = false
	h.mu.Unlock()
	if sent, errs := n.Check(time.Now()); len(sent) != 1 || len(errs) != 0 || len(h.tg) != 1 {
		t.Fatalf("debía reintentar: %v %v", sent, errs)
	}
	// un error de red no revela el token
	srv.Close()
	n.TelegramAPI = srv.URL
	err := n.telegram(c, "x")
	if err == nil || strings.Contains(err.Error(), c.TelegramToken) {
		t.Fatalf("el error no debe incluir el token: %v", err)
	}
}

func TestEmailChannelAndTest(t *testing.T) {
	st, id := setup(t)
	var got []string
	mail := func(c notify.Config, subj, body string, att []notify.Attachment) error {
		got = append(got, subj+"|"+body)
		return nil
	}
	n := &Notifier{St: st, Mail: mail}
	if err := n.Test(Config{EmailEnabled: true}, ""); err == nil {
		t.Fatal("sin correo configurado debía fallar")
	}
	nc := notify.Default()
	nc.EmailEnabled, nc.SMTPHost, nc.From, nc.To = true, "smtp.example.com", "cc@example.com", "a@example.com"
	if err := notify.Save(st, nc); err != nil {
		t.Fatal(err)
	}
	if err := n.Test(Config{EmailEnabled: true}, "email"); err != nil || len(got) != 1 {
		t.Fatalf("prueba por correo: %v %v", err, got)
	}
	Save(st, Config{EmailEnabled: true})
	level(t, st, id, 3)
	if sent, errs := n.Check(time.Now()); len(sent) != 1 || len(errs) != 0 || len(got) != 2 || !strings.Contains(got[1], "casi vacío") {
		t.Fatalf("correo de consumible: %v %v %v", sent, errs, got)
	}
	if err := n.Test(Config{}, ""); err == nil {
		t.Fatal("sin canales debía fallar")
	}
}
