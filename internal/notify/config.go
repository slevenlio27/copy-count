// Package notify envía el resumen diario por correo (SMTP) y guarda exportes
// programados a Excel en una carpeta.
package notify

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"regexp"
	"strings"

	"github.com/slevenlio27/copy-count/internal/store"
)

const settingKey = "notify"

// Config son los ajustes de correo y exportes programados.
// La contraseña SMTP se guarda en la base de datos local, sin cifrar.
type Config struct {
	// Correo
	EmailEnabled bool   `json:"emailEnabled"`
	SMTPHost     string `json:"smtpHost"`
	SMTPPort     int    `json:"smtpPort"`
	Security     string `json:"security"` // "starttls", "ssl" o "none"
	Username     string `json:"username"`
	Password     string `json:"password,omitempty"`
	From         string `json:"from"`
	To           string `json:"to"`     // varias direcciones separadas por coma
	Attach       bool   `json:"attach"` // adjuntar el Excel del mes en curso
	// Exportes programados
	ExportFreq string `json:"exportFreq"` // "" (apagado), "daily", "weekly" o "monthly"
	ExportDir  string `json:"exportDir"`
	// Hora local HH:MM a la que se ejecutan el correo y el exporte
	Time string `json:"time"`
	// Control interno: último día en que corrió cada tarea (AAAA-MM-DD)
	LastResult string `json:"lastResult,omitempty"` // resultado de la última tarea, para mostrarlo en el panel
	LastEmail  string `json:"lastEmail,omitempty"`
	LastExport string `json:"lastExport,omitempty"`
}

// Default devuelve la configuración inicial (todo apagado, 20:00).
func Default() Config { return Config{SMTPPort: 587, Security: "starttls", Time: "20:00"} }

// Load lee la configuración guardada.
func Load(st *store.Store) (Config, error) {
	c := Default()
	raw, err := st.Setting(settingKey)
	if err != nil || raw == "" {
		return c, err
	}
	if err := json.Unmarshal([]byte(raw), &c); err != nil {
		return Default(), err
	}
	return c, nil
}

// Save valida y guarda la configuración.
func Save(st *store.Store, c Config) error {
	if err := c.Validate(); err != nil {
		return err
	}
	b, _ := json.Marshal(c)
	return st.SetSetting(settingKey, string(b))
}

var hhmm = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)

// Recipients devuelve las direcciones de destino.
func (c Config) Recipients() []string {
	var out []string
	for _, a := range strings.Split(c.To, ",") {
		if a = strings.TrimSpace(a); a != "" {
			out = append(out, a)
		}
	}
	return out
}

// Validate comprueba los campos. Los campos de correo solo se exigen si está activado.
func (c Config) Validate() error {
	if !hhmm.MatchString(c.Time) {
		return errors.New("la hora debe tener formato HH:MM (por ejemplo 20:00)")
	}
	switch c.ExportFreq {
	case "", "daily", "weekly", "monthly":
	default:
		return errors.New("frecuencia de exporte inválida")
	}
	if c.ExportFreq != "" && strings.TrimSpace(c.ExportDir) == "" {
		return errors.New("indica la carpeta donde guardar los exportes")
	}
	if strings.ContainsAny(c.ExportDir, "\x00\r\n") {
		return errors.New("carpeta inválida")
	}
	if c.Security != "starttls" && c.Security != "ssl" && c.Security != "none" {
		return errors.New("seguridad inválida (starttls, ssl o none)")
	}
	if c.SMTPPort < 0 || c.SMTPPort > 65535 {
		return errors.New("puerto SMTP inválido")
	}
	if !c.EmailEnabled {
		return nil
	}
	if strings.TrimSpace(c.SMTPHost) == "" || c.SMTPPort == 0 {
		return errors.New("indica el servidor SMTP y el puerto")
	}
	if strings.ContainsAny(c.SMTPHost+c.Username, "\r\n") {
		return errors.New("servidor o usuario inválido")
	}
	if _, err := mail.ParseAddress(c.From); err != nil {
		return fmt.Errorf("remitente inválido: %q", c.From)
	}
	rc := c.Recipients()
	if len(rc) == 0 {
		return errors.New("indica al menos un destinatario")
	}
	for _, a := range rc {
		if _, err := mail.ParseAddress(a); err != nil {
			return fmt.Errorf("destinatario inválido: %q", a)
		}
	}
	return nil
}
