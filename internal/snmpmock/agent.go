// Package snmpmock es un agente SNMP v2c mínimo (solo GET) para pruebas y demos
// sin impresora real.
package snmpmock

import (
	"errors"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Agent struct {
	mu        sync.Mutex
	counters  map[string]int64 // OID (sin punto inicial) -> valor Counter32
	strings   map[string]string
	ints      map[string]int64  // OID -> valor INTEGER (admite negativos)
	oids      map[string]string // OID -> valor ObjectIdentifier (p. ej. sysObjectID)
	community string
	// MaxVarbinds > 0: ignora (no responde) las peticiones con más OID que este
	// límite, como hacen algunos agentes de impresora. Delay retrasa cada respuesta.
	MaxVarbinds int
	Delay       time.Duration
	conn        net.PacketConn
	done        chan struct{}
}

// New crea un agente con la comunidad dada.
func New(community string) *Agent {
	return &Agent{counters: map[string]int64{}, strings: map[string]string{}, ints: map[string]int64{}, oids: map[string]string{}, community: community, done: make(chan struct{})}
}

func trim(oid string) string { return strings.TrimPrefix(oid, ".") }

func (a *Agent) SetCounter(oid string, v int64) {
	a.mu.Lock()
	a.counters[trim(oid)] = v
	a.mu.Unlock()
}
func (a *Agent) AddCounter(oid string, d int64) {
	a.mu.Lock()
	a.counters[trim(oid)] += d
	a.mu.Unlock()
}

// SetInt fija un valor INTEGER con signo (p. ej. -2 = desconocido en Printer-MIB).
func (a *Agent) SetInt(oid string, v int64) { a.mu.Lock(); a.ints[trim(oid)] = v; a.mu.Unlock() }
func (a *Agent) SetString(oid, v string)    { a.mu.Lock(); a.strings[trim(oid)] = v; a.mu.Unlock() }

// SetOID fija un valor de tipo ObjectIdentifier (p. ej. sysObjectID).
func (a *Agent) SetOID(oid, v string) { a.mu.Lock(); a.oids[trim(oid)] = trim(v); a.mu.Unlock() }

// Listen empieza a atender en addr (p. ej. "127.0.0.1:0") y devuelve la dirección real.
func (a *Agent) Listen(addr string) (string, error) {
	c, err := net.ListenPacket("udp", addr)
	if err != nil {
		return "", err
	}
	a.conn = c
	go a.serve()
	return c.LocalAddr().String(), nil
}

func (a *Agent) Close() error {
	err := a.conn.Close()
	<-a.done
	return err
}

func (a *Agent) serve() {
	defer close(a.done)
	buf := make([]byte, 65535)
	for {
		n, from, err := a.conn.ReadFrom(buf)
		if err != nil {
			return
		}
		if resp, err := a.handle(buf[:n]); err == nil {
			a.conn.WriteTo(resp, from)
		}
	}
}

// ---- BER mínimo ----

func readTLV(b []byte) (tag byte, val, rest []byte, err error) {
	if len(b) < 2 {
		return 0, nil, nil, errors.New("truncado")
	}
	tag = b[0]
	l := int(b[1])
	i := 2
	if l&0x80 != 0 {
		nb := l & 0x7f
		if nb == 0 || nb > 3 || len(b) < 2+nb {
			return 0, nil, nil, errors.New("longitud inválida")
		}
		l = 0
		for _, x := range b[2 : 2+nb] {
			l = l<<8 | int(x)
		}
		i = 2 + nb
	}
	if len(b) < i+l {
		return 0, nil, nil, errors.New("truncado")
	}
	return tag, b[i : i+l], b[i+l:], nil
}

func tlv(tag byte, val []byte) []byte {
	l := len(val)
	var h []byte
	switch {
	case l < 128:
		h = []byte{tag, byte(l)}
	case l < 256:
		h = []byte{tag, 0x81, byte(l)}
	default:
		h = []byte{tag, 0x82, byte(l >> 8), byte(l)}
	}
	return append(h, val...)
}

func encInt(v int64) []byte {
	b := []byte{byte(v)}
	for v >>= 8; (v != 0 && v != -1) || (v == 0 && b[0]&0x80 != 0) || (v == -1 && b[0]&0x80 == 0); v >>= 8 {
		b = append([]byte{byte(v)}, b...)
	}
	return b
}

func encUint(v uint64) []byte {
	b := []byte{byte(v)}
	for v >>= 8; v != 0; v >>= 8 {
		b = append([]byte{byte(v)}, b...)
	}
	if b[0]&0x80 != 0 {
		b = append([]byte{0}, b...)
	}
	return b
}

func decInt(b []byte) int64 {
	var v int64
	if len(b) > 0 && b[0]&0x80 != 0 {
		v = -1
	}
	for _, x := range b {
		v = v<<8 | int64(x)
	}
	return v
}

func decOID(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	parts := []string{strconv.Itoa(int(b[0]) / 40), strconv.Itoa(int(b[0]) % 40)}
	var v uint64
	for _, x := range b[1:] {
		v = v<<7 | uint64(x&0x7f)
		if x&0x80 == 0 {
			parts = append(parts, strconv.FormatUint(v, 10))
			v = 0
		}
	}
	return strings.Join(parts, ".")
}

func encOID(s string) []byte {
	p := strings.Split(s, ".")
	n := make([]uint64, len(p))
	for i, x := range p {
		n[i], _ = strconv.ParseUint(x, 10, 64)
	}
	out := []byte{byte(n[0]*40 + n[1])}
	for _, v := range n[2:] {
		var tmp []byte
		tmp = append(tmp, byte(v&0x7f))
		for v >>= 7; v != 0; v >>= 7 {
			tmp = append([]byte{byte(v&0x7f) | 0x80}, tmp...)
		}
		out = append(out, tmp...)
	}
	return out
}

func (a *Agent) handle(pkt []byte) ([]byte, error) {
	_, msg, _, err := readTLV(pkt)
	if err != nil {
		return nil, err
	}
	_, ver, rest, err := readTLV(msg)
	if err != nil {
		return nil, err
	}
	_, comm, rest, err := readTLV(rest)
	if err != nil {
		return nil, err
	}
	if string(comm) != a.community {
		return nil, errors.New("comunidad incorrecta") // un agente real no responde
	}
	ptag, pdu, _, err := readTLV(rest)
	if err != nil || ptag != 0xA0 {
		return nil, errors.New("solo GetRequest")
	}
	_, reqID, pr, err := readTLV(pdu)
	if err != nil {
		return nil, err
	}
	_, _, pr, _ = readTLV(pr) // error-status
	_, _, pr, _ = readTLV(pr) // error-index
	_, vbl, _, err := readTLV(pr)
	if err != nil {
		return nil, err
	}
	var out []byte
	if a.MaxVarbinds > 0 {
		n, rest := 0, vbl
		for len(rest) > 0 {
			_, _, rest, _ = readTLV(rest)
			n++
		}
		if n > a.MaxVarbinds {
			return nil, errors.New("demasiados OID")
		}
	}
	if a.Delay > 0 {
		time.Sleep(a.Delay)
	}
	a.mu.Lock()
	for len(vbl) > 0 {
		var vb []byte
		_, vb, vbl, err = readTLV(vbl)
		if err != nil {
			a.mu.Unlock()
			return nil, err
		}
		_, oidb, _, err := readTLV(vb)
		if err != nil {
			a.mu.Unlock()
			return nil, err
		}
		oid := decOID(oidb)
		var val []byte
		if v, ok := a.counters[oid]; ok {
			val = tlv(0x41, encUint(uint64(v))) // Counter32
		} else if n, ok := a.ints[oid]; ok {
			val = tlv(0x02, encInt(n))
		} else if s, ok := a.strings[oid]; ok {
			val = tlv(0x04, []byte(s))
		} else if o, ok := a.oids[oid]; ok {
			val = tlv(0x06, encOID(o))
		} else {
			val = []byte{0x80, 0x00} // noSuchObject
		}
		out = append(out, tlv(0x30, append(tlv(0x06, encOID(oid)), val...))...)
	}
	a.mu.Unlock()
	body := append(tlv(0x02, reqID), tlv(0x02, encInt(0))...)
	body = append(body, tlv(0x02, encInt(0))...)
	body = append(body, tlv(0x30, out)...)
	resp := append(tlv(0x02, ver), tlv(0x04, comm)...)
	resp = append(resp, tlv(0xA2, body)...)
	return tlv(0x30, resp), nil
}
