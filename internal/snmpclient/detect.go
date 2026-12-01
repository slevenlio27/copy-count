package snmpclient

import (
	"errors"
	"fmt"
	"time"

	"github.com/gosnmp/gosnmp"
	"github.com/slevenlio27/copy-count/internal/profiles"
)

// Detection es el resultado de identificar una impresora por SNMP.
type Detection struct {
	Profile     profiles.Profile
	Recognized  bool // false: marca desconocida, se usa el perfil estándar
	SysObjectID string
	Descr       string
	Model       string
	// HasPageCount es true si contesta el contador estándar de páginas de
	// Printer-MIB: distingue una impresora de cualquier otro equipo con SNMP.
	HasPageCount bool
}

// Detect identifica marca y modelo (sysObjectID, sysDescr, hrDeviceDescr y el
// modelo de Epson) y elige el perfil integrado. Si no reconoce la marca devuelve
// el perfil "generic" (Recognized=false). Error: la impresora no contesta.
func Detect(host, community string, timeout time.Duration) (*Detection, error) {
	return DetectRetries(host, community, timeout, DefaultRetries)
}

// DetectRetries es como Detect pero con un número de reintentos por petición
// (0 para un barrido rápido de la red).
func DetectRetries(host, community string, timeout time.Duration, retries int) (*Detection, error) {
	if timeout == 0 {
		timeout = DefaultTimeout
	}
	h, port, err := splitHost(host)
	if err != nil {
		return nil, err
	}
	var firstErr error
	for _, ver := range []gosnmp.SnmpVersion{gosnmp.Version2c, gosnmp.Version1} {
		d, err := detectVersion(h, port, community, timeout, retries, ver)
		if err == nil {
			return d, nil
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

func detectVersion(host string, port uint16, community string, timeout time.Duration, retries int, ver gosnmp.SnmpVersion) (*Detection, error) {
	g := &gosnmp.GoSNMP{Target: host, Port: port, Community: community, Version: ver, Timeout: timeout, Retries: retries}
	if err := g.Connect(); err != nil {
		return nil, fmt.Errorf("no se pudo conectar: %w", err)
	}
	defer g.Conn.Close()

	get := func(oid string) (string, error) {
		res, err := g.Get([]string{oid})
		if err != nil {
			return "", err
		}
		if len(res.Variables) != 1 {
			return "", nil
		}
		switch v := res.Variables[0].Value.(type) {
		case string:
			return v, nil // OID (ObjectIdentifier) o texto
		case []byte:
			return string(v), nil
		}
		return "", nil
	}

	d := &Detection{}
	var err error
	// El primero decide si la impresora contesta; el resto son opcionales.
	if d.SysObjectID, err = get(OIDSysObjectID); err != nil {
		return nil, fmt.Errorf("%w de %s (SNMP v%d): %v", errNoResponse, host, map[gosnmp.SnmpVersion]int{gosnmp.Version1: 1, gosnmp.Version2c: 2}[ver], err)
	}
	d.Descr, _ = get(OIDSysDescr)
	hr, _ := get(OIDHrDeviceDesc)
	d.Model, _ = get(OIDEpsonModel)
	if d.Model == "" {
		d.Model = hr
	}
	if res, err := g.Get([]string{OIDMarkerLifeCount}); err == nil && len(res.Variables) == 1 {
		switch res.Variables[0].Type {
		case gosnmp.Counter32, gosnmp.Counter64, gosnmp.Gauge32, gosnmp.Integer, gosnmp.Uinteger32:
			d.HasPageCount = true
		}
	}
	if p, ok := profiles.Detect(d.SysObjectID, d.Descr, d.Model, hr); ok {
		d.Profile, d.Recognized = p, true
	} else {
		d.Profile, _ = profiles.ByID("generic")
	}
	return d, nil
}
