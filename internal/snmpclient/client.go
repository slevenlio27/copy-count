// Package snmpclient lee los contadores de una impresora por SNMP v2c.
package snmpclient

import (
	"errors"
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

	// Epson (L-series / EcoTank): verificados en una L3250 (total 907 = 370 color + 537 B/N).
	OIDEpsonColor = ".1.3.6.1.4.1.1248.1.2.2.27.1.1.3.1.1"
	OIDEpsonMono  = ".1.3.6.1.4.1.1248.1.2.2.27.1.1.4.1.1"
)

// Counters son los contadores leídos; nil = la impresora no lo informa.
type Counters struct {
	Total, Color, Mono *int64
	Descr              string
}

// Perfiles: "generic" lee solo el total estándar. "epson" lee total, color y B/N
// de las Epson L-series/EcoTank. "custom" usa los OID que el
// usuario indique para total, color y blanco y negro (cada uno opcional).
// Los OID de color/B/N de cada fabricante varían; ver docs/impresoras.md.
func oidsFor(p store.Printer) (total, color, mono string) {
	switch p.Profile {
	case "epson":
		return OIDMarkerLifeCount, OIDEpsonColor, OIDEpsonMono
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

// Tiempos por defecto. Algunas impresoras (p. ej. Epson EcoTank en reposo o con
// Wi-Fi) tardan varios segundos en contestar la primera petición.
const (
	DefaultTimeout = 5 * time.Second
	DefaultRetries = 2
)

// Poll lee los contadores de la impresora. timeout 0 = DefaultTimeout (por intento).
//
// Cada OID se pide en un GET independiente: algunos agentes SNMP de impresora
// ignoran en silencio las peticiones con varios OID (o con alguno que no
// entienden) y el resultado era un "request timeout" aunque snmpget funcionara.
// Si no hay respuesta con SNMP v2c se reintenta con v1.
func Poll(p store.Printer, timeout time.Duration) (*Counters, error) {
	if timeout == 0 {
		timeout = DefaultTimeout
	}
	host, port := p.Host, uint16(161)
	if h, ps, err := net.SplitHostPort(p.Host); err == nil {
		n, err := strconv.Atoi(ps)
		if err != nil || n < 1 || n > 65535 {
			return nil, fmt.Errorf("puerto inválido %q", ps)
		}
		host, port = h, uint16(n)
	}
	oTotal, oColor, oMono := oidsFor(p)
	if oTotal == "" && oColor == "" && oMono == "" {
		return nil, fmt.Errorf("no hay contadores configurados")
	}

	var firstErr error
	for _, ver := range []gosnmp.SnmpVersion{gosnmp.Version2c, gosnmp.Version1} {
		c, err := pollVersion(p, host, port, timeout, ver, oTotal, oColor, oMono)
		if err == nil {
			return c, nil
		}
		if firstErr == nil {
			firstErr = err
		}
		if !errors.Is(err, errNoResponse) {
			return nil, err // la impresora contestó: cambiar de versión no ayuda
		}
	}
	return nil, firstErr
}

var errNoResponse = errors.New("sin respuesta")

func pollVersion(p store.Printer, host string, port uint16, timeout time.Duration, ver gosnmp.SnmpVersion, oTotal, oColor, oMono string) (*Counters, error) {
	g := &gosnmp.GoSNMP{
		Target: host, Port: port, Community: p.Community,
		Version: ver, Timeout: timeout, Retries: DefaultRetries,
	}
	if err := g.Connect(); err != nil {
		return nil, fmt.Errorf("no se pudo conectar: %w", err)
	}
	defer g.Conn.Close()

	vname := "v2c"
	if ver == gosnmp.Version1 {
		vname = "v1"
	}
	// get pide un solo OID. ok=false: sin respuesta; valor nil: la impresora
	// contestó pero no tiene ese OID.
	var answered bool
	get := func(oid string) (*gosnmp.SnmpPDU, error) {
		res, err := g.Get([]string{oid})
		if err != nil {
			return nil, err
		}
		answered = true
		if len(res.Variables) != 1 {
			return nil, nil
		}
		return &res.Variables[0], nil
	}
	num := func(v *gosnmp.SnmpPDU) *int64 {
		if v == nil {
			return nil
		}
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

	c := &Counters{}
	var lastErr error
	for _, it := range []struct {
		oid string
		dst **int64
	}{{oTotal, &c.Total}, {oColor, &c.Color}, {oMono, &c.Mono}} {
		if it.oid == "" {
			continue
		}
		v, err := get(it.oid)
		if err != nil {
			lastErr = err
			if !answered {
				break // ni siquiera contesta: no gastar más tiempo con otros OID
			}
			continue
		}
		*it.dst = num(v)
	}
	if !answered {
		return nil, fmt.Errorf("%w de %s (SNMP %s, %d intentos de %s): %v", errNoResponse, p.Host, vname, DefaultRetries+1, timeout, lastErr)
	}
	// Descripción: opcional, un fallo aquí no invalida los contadores.
	if v, err := get(OIDSysDescr); err == nil && v != nil && v.Type == gosnmp.OctetString {
		switch d := v.Value.(type) {
		case string:
			c.Descr = d
		case []byte:
			c.Descr = string(d)
		}
	}
	if c.Total == nil && c.Color == nil && c.Mono == nil {
		return nil, fmt.Errorf("la impresora no devolvió ningún contador (¿OID no soportado o comunidad incorrecta?)")
	}
	return c, nil
}

// Reading convierte los contadores en una lectura lista para guardar.
func (c *Counters) Reading(printerID int64) store.Reading {
	return store.Reading{PrinterID: printerID, Total: c.Total, Color: c.Color, Mono: c.Mono, Source: "snmp"}
}
