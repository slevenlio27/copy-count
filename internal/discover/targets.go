// Package discover busca impresoras en la red local: barrido SNMP de las
// subredes privadas del equipo, más mDNS (Bonjour/IPP) como ayuda opcional.
//
// Límites de seguridad: solo direcciones privadas (RFC 1918 / enlace local),
// nunca más de MaxHosts equipos por búsqueda, una búsqueda a la vez y una
// pausa entre búsquedas.
package discover

import (
	"fmt"
	"net"
	"net/netip"
)

// MaxHosts es el máximo de direcciones que se sondean en una búsqueda (un /22).
const MaxHosts = 1024

func localOK(a netip.Addr) bool {
	return a.Is4() && (a.IsPrivate() || a.IsLinkLocalUnicast()) && !a.IsLoopback()
}

// ParseCIDR valida un rango indicado por el usuario: IPv4, privado y de a lo
// sumo MaxHosts direcciones.
func ParseCIDR(s string) (netip.Prefix, error) {
	p, err := netip.ParsePrefix(s)
	if err != nil {
		return p, fmt.Errorf("rango inválido %q (ejemplo: 192.168.1.0/24)", s)
	}
	p = p.Masked()
	if !localOK(p.Addr()) {
		return p, fmt.Errorf("solo se buscan redes locales privadas (192.168.x.x, 10.x.x.x, 172.16-31.x.x)")
	}
	if p.Bits() < 22 {
		return p, fmt.Errorf("el rango es demasiado grande (máximo /22, %d direcciones)", MaxHosts)
	}
	return p, nil
}

// LocalPrefixes devuelve las subredes IPv4 privadas de las interfaces activas.
// Las máscaras mayores a /24 se reducen al /24 del equipo para no barrer redes enormes.
func LocalPrefixes() []netip.Prefix {
	ifs, _ := net.Interfaces()
	var out []netip.Prefix
	for _, ifc := range ifs {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&(net.FlagLoopback|net.FlagPointToPoint) != 0 {
			continue
		}
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip, ok := netip.AddrFromSlice(ipn.IP.To4())
			if !ok || !localOK(ip) {
				continue
			}
			ones, _ := ipn.Mask.Size()
			if ones < 24 {
				ones = 24
			}
			out = append(out, netip.PrefixFrom(ip, ones).Masked())
		}
	}
	return out
}

// Hosts lista las direcciones a sondear en los rangos dados (sin duplicados,
// sin la de red ni la de difusión, sin las direcciones propias) con tope MaxHosts.
func Hosts(prefixes []netip.Prefix, self map[netip.Addr]bool) []netip.Addr {
	seen := map[netip.Addr]bool{}
	var out []netip.Addr
	for _, p := range prefixes {
		p = p.Masked()
		first := p.Addr()
		for a := first; p.Contains(a); a = a.Next() {
			if a == first && p.Bits() < 31 { // dirección de red
				continue
			}
			if p.Bits() < 31 && !p.Contains(a.Next()) { // difusión
				break
			}
			if seen[a] || self[a] {
				continue
			}
			seen[a] = true
			out = append(out, a)
			if len(out) >= MaxHosts {
				return out
			}
		}
	}
	return out
}

// SelfAddrs son las direcciones IPv4 de este equipo.
func SelfAddrs() map[netip.Addr]bool {
	m := map[netip.Addr]bool{}
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if ipn, ok := a.(*net.IPNet); ok {
			if ip, ok := netip.AddrFromSlice(ipn.IP.To4()); ok {
				m[ip] = true
			}
		}
	}
	return m
}
