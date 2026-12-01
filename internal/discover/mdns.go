package discover

import (
	"context"
	"net"
	"net/netip"
	"strings"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

// Service es una impresora anunciada por mDNS/Bonjour.
type Service struct {
	Name string // nombre de la instancia, p. ej. "EPSON L3250 Series"
	IP   netip.Addr
}

var mdnsTypes = []string{"_ipp._tcp.local.", "_printer._tcp.local.", "_pdl-datastream._tcp.local."}

// QueryMDNS pregunta por servicios de impresión en la red local y escucha las
// respuestas hasta que venza el contexto o pase wait. Falla en silencio (nil)
// si la red no permite multicast.
func QueryMDNS(ctx context.Context, wait time.Duration) []Service {
	conn, err := net.ListenPacket("udp4", ":0") // puerto efímero: los equipos responden por unicast
	if err != nil {
		return nil
	}
	defer conn.Close()
	dst := &net.UDPAddr{IP: net.IPv4(224, 0, 0, 251), Port: 5353}
	for _, t := range mdnsTypes {
		q, err := buildQuery(t)
		if err != nil {
			continue
		}
		conn.WriteTo(q, dst)
	}
	deadline := time.Now().Add(wait)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	conn.SetReadDeadline(deadline)
	var pkts [][]byte
	buf := make([]byte, 9000)
	for ctx.Err() == nil && len(pkts) < 500 {
		n, _, err := conn.ReadFrom(buf)
		if err != nil {
			break
		}
		pkts = append(pkts, append([]byte(nil), buf[:n]...))
	}
	return ParseMDNS(pkts)
}

func buildQuery(name string) ([]byte, error) {
	n, err := dnsmessage.NewName(name)
	if err != nil {
		return nil, err
	}
	m := dnsmessage.Message{
		Header:    dnsmessage.Header{},
		Questions: []dnsmessage.Question{{Name: n, Type: dnsmessage.TypePTR, Class: dnsmessage.ClassINET}},
	}
	return m.Pack()
}

// ParseMDNS une los registros PTR (instancia), SRV (equipo) y A (IPv4) de las
// respuestas y devuelve un servicio por cada dirección local distinta.
func ParseMDNS(pkts [][]byte) []Service {
	instances := map[string]bool{}
	srvTarget := map[string]string{} // instancia -> equipo
	hostIP := map[string]netip.Addr{}
	for _, pk := range pkts {
		var m dnsmessage.Message
		if m.Unpack(pk) != nil {
			continue
		}
		for _, r := range append(append([]dnsmessage.Resource{}, m.Answers...), m.Additionals...) {
			switch b := r.Body.(type) {
			case *dnsmessage.PTRResource:
				for _, t := range mdnsTypes {
					if strings.EqualFold(r.Header.Name.String(), t) {
						instances[b.PTR.String()] = true
					}
				}
			case *dnsmessage.SRVResource:
				srvTarget[r.Header.Name.String()] = strings.ToLower(b.Target.String())
			case *dnsmessage.AResource:
				if ip := netip.AddrFrom4(b.A); localOK(ip) {
					hostIP[strings.ToLower(r.Header.Name.String())] = ip
				}
			}
		}
	}
	var out []Service
	seen := map[netip.Addr]bool{}
	for inst := range instances {
		ip, ok := hostIP[srvTarget[inst]]
		if !ok || seen[ip] {
			continue
		}
		seen[ip] = true
		out = append(out, Service{Name: instanceLabel(inst), IP: ip})
	}
	return out
}

// instanceLabel deja solo el nombre legible: "EPSON L3250._ipp._tcp.local." -> "EPSON L3250".
func instanceLabel(inst string) string {
	for _, t := range mdnsTypes {
		inst = strings.TrimSuffix(inst, "."+t)
	}
	return strings.TrimSuffix(inst, ".")
}
