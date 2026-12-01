package notify

import (
	"bytes"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"
)

// Attachment es un archivo adjunto.
type Attachment struct {
	Name string
	Data []byte
	Type string
}

// Sender envía un correo. Se puede reemplazar en pruebas.
type Sender func(c Config, subject, body string, att []Attachment) error

// BuildMessage arma un correo MIME (texto UTF-8 y adjuntos).
func BuildMessage(from string, to []string, subject, body string, att []Attachment, now time.Time) []byte {
	var b bytes.Buffer
	boundary := fmt.Sprintf("cc-%d", now.UnixNano())
	h := func(k, v string) { fmt.Fprintf(&b, "%s: %s\r\n", k, v) }
	h("From", from)
	h("To", strings.Join(to, ", "))
	h("Subject", mime.QEncoding.Encode("utf-8", subject))
	h("Date", now.Format(time.RFC1123Z))
	h("MIME-Version", "1.0")
	h("Content-Type", `multipart/mixed; boundary="`+boundary+`"`)
	b.WriteString("\r\n")
	fmt.Fprintf(&b, "--%s\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: base64\r\n\r\n", boundary)
	writeB64(&b, []byte(body))
	for _, a := range att {
		name := mime.QEncoding.Encode("utf-8", strings.NewReplacer(`"`, "", "\r", "", "\n", "").Replace(a.Name))
		fmt.Fprintf(&b, "--%s\r\nContent-Type: %s; name=\"%s\"\r\nContent-Disposition: attachment; filename=\"%s\"\r\nContent-Transfer-Encoding: base64\r\n\r\n", boundary, a.Type, name, name)
		writeB64(&b, a.Data)
	}
	fmt.Fprintf(&b, "--%s--\r\n", boundary)
	return b.Bytes()
}

func writeB64(b *bytes.Buffer, data []byte) {
	enc := base64.StdEncoding.EncodeToString(data)
	for len(enc) > 76 {
		b.WriteString(enc[:76] + "\r\n")
		enc = enc[76:]
	}
	b.WriteString(enc + "\r\n")
}

// SMTP envía el correo con net/smtp según la seguridad configurada.
func SMTP(c Config, subject, body string, att []Attachment) error {
	from, err := mail.ParseAddress(c.From)
	if err != nil {
		return fmt.Errorf("remitente inválido: %w", err)
	}
	to := c.Recipients()
	addr := net.JoinHostPort(c.SMTPHost, strconv.Itoa(c.SMTPPort))
	dialer := &net.Dialer{Timeout: 15 * time.Second}
	var conn net.Conn
	if c.Security == "ssl" {
		conn, err = tls.DialWithDialer(dialer, "tcp", addr, &tls.Config{ServerName: c.SMTPHost})
	} else {
		conn, err = dialer.Dial("tcp", addr)
	}
	if err != nil {
		return fmt.Errorf("no se pudo conectar con %s: %w", addr, err)
	}
	conn.SetDeadline(time.Now().Add(60 * time.Second))
	cl, err := smtp.NewClient(conn, c.SMTPHost)
	if err != nil {
		conn.Close()
		return fmt.Errorf("el servidor SMTP no respondió bien: %w", err)
	}
	defer cl.Close()
	if c.Security == "starttls" {
		if err := cl.StartTLS(&tls.Config{ServerName: c.SMTPHost}); err != nil {
			return fmt.Errorf("falló STARTTLS: %w", err)
		}
	}
	if c.Username != "" {
		if err := cl.Auth(smtp.PlainAuth("", c.Username, c.Password, c.SMTPHost)); err != nil {
			return fmt.Errorf("usuario o contraseña SMTP rechazados: %w", err)
		}
	}
	if err := cl.Mail(from.Address); err != nil {
		return err
	}
	addrs := make([]string, 0, len(to))
	for _, t := range to {
		p, err := mail.ParseAddress(t)
		if err != nil {
			return fmt.Errorf("destinatario inválido: %q", t)
		}
		addrs = append(addrs, p.Address)
		if err := cl.Rcpt(p.Address); err != nil {
			return err
		}
	}
	w, err := cl.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(BuildMessage(c.From, addrs, subject, body, att, time.Now())); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return cl.Quit()
}
