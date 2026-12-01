package snmpclient

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gosnmp/gosnmp"
	"github.com/slevenlio27/copy-count/internal/store"
)

// Printer-MIB (RFC 3805): prtMarkerSuppliesTable y prtMarkerColorantTable.
// Cada columna se indica con su sufijo ".1.<n>" (hrDeviceIndex 1, fila n).
const (
	oidSupColorant = ".1.3.6.1.2.1.43.11.1.1.3.1." // prtMarkerSuppliesColorantIndex
	oidSupClass    = ".1.3.6.1.2.1.43.11.1.1.4.1." // 3 = se consume (tinta, tóner), 4 = recipiente (residuos)
	oidSupDesc     = ".1.3.6.1.2.1.43.11.1.1.6.1." // descripción
	oidSupMax      = ".1.3.6.1.2.1.43.11.1.1.8.1." // capacidad máxima
	oidSupLevel    = ".1.3.6.1.2.1.43.11.1.1.9.1." // nivel actual
	oidColorant    = ".1.3.6.1.2.1.43.12.1.1.4.1." // nombre del color

	maxSupplies = 16
)

// Niveles especiales de Printer-MIB.
const (
	levelOther   = -1
	levelUnknown = -2
	levelOK      = -3 // queda algo, pero no se sabe cuánto
)

// Supply es un consumible leído por SNMP.
type Supply struct {
	Name    string // p. ej. "Black Ink Bottle"
	Color   string // "black", "cyan"...; vacío si no se informa
	Waste   bool   // recipiente de residuos: el nivel indica cuánto se llenó
	Percent *int   // 0-100; nil = la impresora no informa la cantidad
	// State aclara los casos sin porcentaje: "ok" (queda, cantidad desconocida) o "unknown".
	State string
}

// percent convierte nivel y capacidad en un porcentaje (nil si no se puede).
func percent(level, max int64) *int {
	if level < 0 || max <= 0 {
		return nil
	}
	p := int(level * 100 / max)
	if p > 100 {
		p = 100
	}
	return &p
}

// Supplies lee los consumibles de la impresora. Una lista vacía con error nil
// significa que la impresora no informa consumibles.
func Supplies(p store.Printer, timeout time.Duration) ([]Supply, error) {
	if timeout == 0 {
		timeout = DefaultTimeout
	}
	host, port, err := splitHost(p.Host)
	if err != nil {
		return nil, err
	}
	var firstErr error
	for _, ver := range []gosnmp.SnmpVersion{gosnmp.Version2c, gosnmp.Version1} {
		out, err := suppliesVersion(p, host, port, timeout, ver)
		if err == nil {
			return out, nil
		}
		if firstErr == nil {
			firstErr = err
		}
		if !errors.Is(err, errNoResponse) {
			return nil, err
		}
	}
	return nil, firstErr
}

func suppliesVersion(p store.Printer, host string, port uint16, timeout time.Duration, ver gosnmp.SnmpVersion) ([]Supply, error) {
	g := &gosnmp.GoSNMP{Target: host, Port: port, Community: p.Community, Version: ver, Timeout: timeout, Retries: DefaultRetries}
	if err := g.Connect(); err != nil {
		return nil, fmt.Errorf("no se pudo conectar: %w", err)
	}
	defer g.Conn.Close()
	// Un GET por OID (algunos agentes ignoran las peticiones con varios).
	get := func(oid string) (*gosnmp.SnmpPDU, error) {
		res, err := g.Get([]string{oid})
		if err != nil {
			return nil, err
		}
		if len(res.Variables) != 1 {
			return nil, nil
		}
		return &res.Variables[0], nil
	}
	str := func(v *gosnmp.SnmpPDU) string {
		if v == nil {
			return ""
		}
		switch x := v.Value.(type) {
		case string:
			return x
		case []byte:
			return string(x)
		}
		return ""
	}
	num := func(v *gosnmp.SnmpPDU) (int64, bool) {
		if v == nil {
			return 0, false
		}
		switch v.Type {
		case gosnmp.Integer, gosnmp.Counter32, gosnmp.Gauge32, gosnmp.Uinteger32, gosnmp.Counter64:
			return gosnmp.ToBigInt(v.Value).Int64(), true
		}
		return 0, false
	}
	var out []Supply
	for i := 1; i <= maxSupplies; i++ {
		idx := fmt.Sprint(i)
		d, err := get(oidSupDesc + idx)
		if err != nil {
			if i == 1 {
				return nil, fmt.Errorf("%w de %s (SNMP): %v", errNoResponse, p.Host, err)
			}
			break
		}
		if d == nil || d.Type != gosnmp.OctetString {
			break // fin de la tabla (noSuchInstance / noSuchObject)
		}
		s := Supply{Name: strings.TrimSpace(str(d)), State: "unknown"}
		if v, _ := get(oidSupClass + idx); v != nil {
			if c, ok := num(v); ok && c == 4 {
				s.Waste = true
			}
		}
		var level, max int64 = levelUnknown, levelUnknown
		if v, _ := get(oidSupLevel + idx); v != nil {
			if n, ok := num(v); ok {
				level = n
			}
		}
		if v, _ := get(oidSupMax + idx); v != nil {
			if n, ok := num(v); ok {
				max = n
			}
		}
		if v, _ := get(oidSupColorant + idx); v != nil {
			if c, ok := num(v); ok && c > 0 {
				if cv, _ := get(oidColorant + fmt.Sprint(c)); cv != nil {
					s.Color = strings.ToLower(strings.TrimSpace(str(cv)))
				}
			}
		}
		s.Percent = percent(level, max)
		switch {
		case s.Percent != nil:
			s.State = "level"
		case level == levelOK:
			s.State = "ok"
		}
		out = append(out, s)
	}
	return out, nil
}
