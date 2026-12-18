// Package push envía los avisos de consumibles bajos (tóner, tinta, residuos) por
// Telegram, por un webhook genérico y por correo. Cada aviso se envía una vez; vuelve
// a enviarse si empeora (de aviso a crítico) o si el consumible se repone y vuelve a bajar.
package push

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/slevenlio27/copy-count/internal/alerts"
	"github.com/slevenlio27/copy-count/internal/notify"
	"github.com/slevenlio27/copy-count/internal/store"
)

const (
	settingKey  = "push"
	stateKey    = "push_state"
	telegramAPI = "https://api.telegram.org"
)

// Config son los ajustes de los avisos de consumibles. Los secretos (token del bot y
// secreto del webhook) se guardan en la base de datos local sin cifrar.
type Config struct {
	TelegramEnabled bool   `json:"telegramEnabled"`
	TelegramToken   string `json:"telegramToken,omitempty"`
	TelegramChatID  string `json:"telegramChatId"`
	WebhookEnabled  bool   `json:"webhookEnabled"`
	WebhookURL      string `json:"webhookUrl"`
	WebhookSecret   string `json:"webhookSecret,omitempty"`
	// EmailEnabled usa los ajustes SMTP de «Correo y exportes programados».
	EmailEnabled bool `json:"emailEnabled"`
}

var (
	tokenRe = regexp.MustCompile(`^\d{3,}:[A-Za-z0-9_-]{10,}$`)
	chatRe  = regexp.MustCompile(`^(-?\d{1,20}|@[A-Za-z][A-Za-z0-9_]{3,})$`)
)

// Validate comprueba los campos de los canales activados.
func (c Config) Validate() error {
	if c.TelegramEnabled {
		if !tokenRe.MatchString(c.TelegramToken) {
			return errors.New("token de Telegram inválido (tiene la forma 123456:ABC...; se obtiene con @BotFather)")
		}
		if !chatRe.MatchString(c.TelegramChatID) {
			return errors.New("ID de chat de Telegram inválido (un número, o @canal)")
		}
	}
	if c.WebhookEnabled {
		u, err := url.Parse(c.WebhookURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return errors.New("URL del webhook inválida (debe empezar por http:// o https://)")
		}
		if strings.ContainsAny(c.WebhookSecret, "\r\n") {
			return errors.New("secreto del webhook inválido")
		}
	}
	return nil
}

// Any indica si hay algún canal activado.
func (c Config) Any() bool { return c.TelegramEnabled || c.WebhookEnabled || c.EmailEnabled }

// Load lee la configuración guardada.
func Load(st *store.Store) (Config, error) {
	var c Config
	raw, err := st.Setting(settingKey)
	if err != nil || raw == "" {
		return c, err
	}
	return c, json.Unmarshal([]byte(raw), &c)
}

// Save valida y guarda la configuración.
func Save(st *store.Store, c Config) error {
	if err := c.Validate(); err != nil {
		return err
	}
	b, _ := json.Marshal(c)
	return st.SetSetting(settingKey, string(b))
}

// Notifier envía mensajes por los canales configurados.
type Notifier struct {
	Client      *http.Client // nil: cliente con tiempo límite de 15 s
	TelegramAPI string       // nil: https://api.telegram.org (se cambia en pruebas)
	Mail        notify.Sender
	St          *store.Store
}

func (n *Notifier) client() *http.Client {
	if n.Client != nil {
		return n.Client
	}
	return &http.Client{Timeout: 15 * time.Second}
}

// cleanErr quita la URL de un error de red: la del bot de Telegram lleva el token.
func cleanErr(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return fmt.Errorf("%s: %w", ue.Op, ue.Err)
	}
	return err
}

func (n *Notifier) telegram(c Config, text string) error {
	base := n.TelegramAPI
	if base == "" {
		base = telegramAPI
	}
	body, _ := json.Marshal(map[string]any{"chat_id": c.TelegramChatID, "text": text, "disable_web_page_preview": true})
	resp, err := n.client().Post(base+"/bot"+c.TelegramToken+"/sendMessage", "application/json", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("Telegram: %w", cleanErr(err))
	}
	defer resp.Body.Close()
	var r struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
	}
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	json.Unmarshal(data, &r)
	if resp.StatusCode != 200 || !r.OK {
		if r.Description == "" {
			r.Description = resp.Status
		}
		return fmt.Errorf("Telegram rechazó el mensaje: %s", r.Description)
	}
	return nil
}

// webhookPayload es el cuerpo JSON del webhook. «text» y «content» llevan el mismo texto
// para que sirva directo con Slack, Discord, ntfy, Home Assistant, Make, Zapier, etc.
type webhookPayload struct {
	Event   string         `json:"event"`
	Text    string         `json:"text"`
	Content string         `json:"content"`
	Time    string         `json:"time"`
	Alerts  []alerts.Alert `json:"alerts"`
}

func (n *Notifier) webhook(c Config, text string, list []alerts.Alert, event string) error {
	body, _ := json.Marshal(webhookPayload{Event: event, Text: text, Content: text, Time: time.Now().Format(time.RFC3339), Alerts: list})
	req, err := http.NewRequest("POST", c.WebhookURL, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("webhook: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "copy-count")
	if c.WebhookSecret != "" {
		req.Header.Set("X-Copy-Count-Secret", c.WebhookSecret)
	}
	resp, err := n.client().Do(req)
	if err != nil {
		return fmt.Errorf("webhook: %w", cleanErr(err))
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("el webhook respondió %s", resp.Status)
	}
	return nil
}

func (n *Notifier) email(subject, text string) error {
	nc, err := notify.Load(n.St)
	if err != nil {
		return err
	}
	if !nc.EmailEnabled {
		return errors.New("activa y guarda el correo en «Correo y exportes programados» para usar este canal")
	}
	if err := nc.Validate(); err != nil {
		return err
	}
	send := n.Mail
	if send == nil {
		send = notify.SMTP
	}
	return send(nc, subject, text, nil)
}

// Send envía el texto por todos los canales activados. Devuelve un error por canal fallido.
func (n *Notifier) Send(c Config, text string, list []alerts.Alert, event string) []error {
	var errs []error
	if c.TelegramEnabled {
		if err := n.telegram(c, text); err != nil {
			errs = append(errs, err)
		}
	}
	if c.WebhookEnabled {
		if err := n.webhook(c, text, list, event); err != nil {
			errs = append(errs, err)
		}
	}
	if c.EmailEnabled {
		if err := n.email("Copy Count - consumibles", text); err != nil {
			errs = append(errs, fmt.Errorf("correo: %w", err))
		}
	}
	return errs
}

// Test envía un mensaje de prueba. Con only != "" prueba un solo canal (telegram, webhook, email).
func (n *Notifier) Test(c Config, only string) error {
	if err := c.Validate(); err != nil {
		return err
	}
	switch only {
	case "telegram":
		c.WebhookEnabled, c.EmailEnabled = false, false
		if !c.TelegramEnabled {
			return errors.New("activa Telegram primero")
		}
	case "webhook":
		c.TelegramEnabled, c.EmailEnabled = false, false
		if !c.WebhookEnabled {
			return errors.New("activa el webhook primero")
		}
	case "email":
		c.TelegramEnabled, c.WebhookEnabled = false, false
		if !c.EmailEnabled {
			return errors.New("activa el correo primero")
		}
	}
	if !c.Any() {
		return errors.New("no hay ningún canal activado")
	}
	errs := n.Send(c, "Copy Count: mensaje de prueba. Los avisos de consumibles bajos llegarán por aquí.", nil, "test")
	return errors.Join(errs...)
}

// state guarda, por consumible, la gravedad del último aviso enviado.
type state map[string]string

func (n *Notifier) loadState() state {
	s := state{}
	if raw, _ := n.St.Setting(stateKey); raw != "" {
		json.Unmarshal([]byte(raw), &s)
	}
	return s
}

func (n *Notifier) saveState(s state) error {
	b, _ := json.Marshal(s)
	return n.St.SetSetting(stateKey, string(b))
}

func rank(sev string) int {
	if sev == "critical" {
		return 2
	}
	return 1
}

// Message arma el texto del aviso.
func Message(list []alerts.Alert) string {
	var b strings.Builder
	b.WriteString("Copy Count: consumibles de las impresoras\n")
	for _, a := range list {
		mark := "⚠️ "
		if a.Severity == "critical" {
			mark = "🔴 "
		}
		b.WriteString("\n" + mark + a.Message)
	}
	return b.String()
}

// Check evalúa los consumibles y envía solo los avisos nuevos o que empeoraron.
// Devuelve los avisos enviados y los errores de envío (los avisos que fallaron se reintentan en la
// siguiente pasada).
func (n *Notifier) Check(now time.Time) ([]alerts.Alert, []error) {
	c, err := Load(n.St)
	if err != nil {
		return nil, []error{err}
	}
	if !c.Any() || c.Validate() != nil {
		return nil, nil
	}
	all, err := alerts.Evaluate(n.St, now)
	if err != nil {
		return nil, []error{err}
	}
	prev := n.loadState()
	next := state{}
	var fresh []alerts.Alert
	for _, a := range all {
		if a.Kind != "supply" {
			continue
		}
		next[a.Key] = a.Severity
		if old, seen := prev[a.Key]; !seen || rank(a.Severity) > rank(old) {
			fresh = append(fresh, a)
		}
	}
	if len(fresh) > 0 {
		if errs := n.Send(c, Message(fresh), fresh, "supply_low"); len(errs) > 0 {
			// no se marca como enviado: se reintenta; el resto del estado sí se actualiza
			for _, a := range fresh {
				if old, seen := prev[a.Key]; seen {
					next[a.Key] = old
				} else {
					delete(next, a.Key)
				}
			}
			n.saveState(next)
			return nil, errs
		}
	}
	if err := n.saveState(next); err != nil {
		return fresh, []error{err}
	}
	return fresh, nil
}

// Run revisa los consumibles cada 5 minutos hasta que ctx termine.
func (n *Notifier) Run(ctx context.Context) {
	t := time.NewTicker(5 * time.Minute)
	defer t.Stop()
	for {
		if _, errs := n.Check(time.Now()); len(errs) > 0 {
			for _, e := range errs {
				log.Printf("push: %v", e)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
