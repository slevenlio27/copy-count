package app

import (
	"net"
	"strings"
)

// PanelURL devuelve la dirección web para abrir el panel a partir de la de escucha
// (0.0.0.0, :: o sin equipo se abren como 127.0.0.1).
func PanelURL(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "http://" + addr
	}
	switch host {
	case "", "0.0.0.0", "::", "[::]":
		host = "127.0.0.1"
	}
	if strings.Contains(host, ":") { // IPv6
		host = "[" + host + "]"
	}
	return "http://" + host + ":" + port
}

// IsLoopback indica si la dirección de escucha acepta conexiones solo de este equipo.
func IsLoopback(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return ip != nil && ip.IsLoopback()
}
