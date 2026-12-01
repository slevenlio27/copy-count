// Package snmpclient lee los contadores de una impresora por SNMP v2c.
package snmpclient

import (
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/gosnmp/gosnmp"
	"github.com/slevenlio27/copy-count/internal/store"
)

// OIDs estándar (Printer-MIB, RFC 3805).
const (
	OIDMarkerLifeCount = ".1.3.6.1.2.1.43.10.2.1.4.1.1" // total de páginas impresas de por vida
	OIDSysDescr        = ".1.3.6.1.2.1.1.1.0"
)

// Counters son los contadores leídos; nil = la impresora no lo informa.
type Counters struct {
	Total, Color, Mono *int64
	Descr              string
}

// Perfiles: "generic" lee solo el total estándar. "custom" usa los OID que el
// usuario indique para total, color y blanco y negro (cada uno opcional).
// Los OID de color/B/N de cada fabricante varían; ver docs/impresoras.md.
func oidsFor(p store.Printer) (total, color, mono string) {
	switch p.Profile {
	case "custom":
		return norm(p.OIDTotal), norm(p.OIDColor), norm(p.OIDMono)
	default:
		return OIDMarkerLifeCount, "", ""
	}
}

func norm(o string) string {
	o = strings.TrimSpace(o)
	if o != "" && !strings.HasPrefix(o, ".") {
		o = "." + o
	}
	return o
}

// Poll lee los contadores de la impresora. timeout 0 = 3 s.
func Poll(p store.Printer, timeout time.Duration) (*Counters, error) {
	if timeout == 0 {
		timeout = 3 * time.Second
	}
	host, port := p.Host, uint16(161)
	if h, ps, err := net.SplitHostPort(p.Host); err == nil {
		n, err := strconv.Atoi(ps)
		if err != nil || n < 1 || n > 65535 {
			return nil, fmt.Errorf("puerto inválido %q", ps)
		}
		host, port = h, uint16(n)
	}
	g := &gosnmp.GoSNMP{
		Target: host, Port: port, Community: p.Community,
		Version: gosnmp.Version2c, Timeout: timeout, Retries: 1,
	}
	if err := g.Connect(); err != nil {
		return nil, fmt.Errorf("no se pudo conectar: %w", err)
	}
	defer g.Conn.Close()

	oTotal, oColor, oMono := oidsFor(p)
	oids := []string{OIDSysDescr}
	idx := map[string]int{}
	for k, o := range map[string]string{"total": oTotal, "color": oColor, "mono": oMono} {
		if o != "" {
			idx[k] = len(oids)
			oids = append(oids, o)
		}
	}
	if len(idx) == 0 {
		return nil, fmt.Errorf("no hay contadores configurados")
	}
	res, err := g.Get(oids)
	if err != nil {
		return nil, fmt.Errorf("sin respuesta de %s: %w", p.Host, err)
	}
	if len(res.Variables) != len(oids) {
		return nil, fmt.Errorf("respuesta incompleta")
	}
	c := &Counters{}
	if v := res.Variables[0]; v.Type == gosnmp.OctetString {
		c.Descr, _ = v.Value.(string)
		if b, ok := v.Value.([]byte); ok {
			c.Descr = string(b)
		}
	}
	get := func(k string) *int64 {
		i, ok := idx[k]
		if !ok {
			return nil
		}
		v := res.Variables[i]
		switch v.Type {
		case gosnmp.Counter32, gosnmp.Counter64, gosnmp.Gauge32, gosnmp.Integer, gosnmp.Uinteger32:
			n := gosnmp.ToBigInt(v.Value).Int64()
			if n < 0 {
				return nil
			}
			return &n
		}
		return nil // NoSuchObject, NoSuchInstance, etc.
	}
	c.Total, c.Color, c.Mono = get("total"), get("color"), get("mono")
	if c.Total == nil && c.Color == nil && c.Mono == nil {
		return nil, fmt.Errorf("la impresora no devolvió ningún contador (¿OID no soportado o comunidad incorrecta?)")
	}
	return c, nil
}

// Reading convierte los contadores en una lectura lista para guardar.
func (c *Counters) Reading(printerID int64) store.Reading {
	return store.Reading{PrinterID: printerID, Total: c.Total, Color: c.Color, Mono: c.Mono, Source: "snmp"}
}
