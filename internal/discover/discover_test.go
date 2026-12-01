package discover

import (
	"context"
	"net/netip"
	"testing"
	"time"

	"github.com/slevenlio27/copy-count/internal/snmpclient"
	"github.com/slevenlio27/copy-count/internal/snmpmock"
	"golang.org/x/net/dns/dnsmessage"
)

func TestParseCIDRLimits(t *testing.T) {
	for _, bad := range []string{"8.8.8.0/24", "127.0.0.0/24", "192.168.0.0/16", "10.0.0.0/8", "nada", "2001:db8::/64"} {
		if _, err := ParseCIDR(bad); err == nil {
			t.Errorf("%s debía rechazarse", bad)
		}
	}
	for _, good := range []string{"192.168.1.0/24", "10.1.2.0/23", "172.16.0.0/22", "192.168.1.77/24"} {
		if _, err := ParseCIDR(good); err != nil {
			t.Errorf("%s: %v", good, err)
		}
	}
}

func TestHostsSkipsNetworkBroadcastSelfAndCaps(t *testing.T) {
	p := netip.MustParsePrefix("192.168.1.0/24")
	self := map[netip.Addr]bool{netip.MustParseAddr("192.168.1.10"): true}
	h := Hosts([]netip.Prefix{p, p}, self)
	if len(h) != 253 || h[0].String() != "192.168.1.1" || h[len(h)-1].String() != "192.168.1.254" {
		t.Fatalf("%d %v %v", len(h), h[0], h[len(h)-1])
	}
	for _, a := range h {
		if a == netip.MustParseAddr("192.168.1.10") {
			t.Fatal("incluye la dirección propia")
		}
	}
	big := Hosts([]netip.Prefix{netip.MustParsePrefix("10.0.0.0/16")}, nil)
	if len(big) != MaxHosts {
		t.Fatalf("tope: %d", len(big))
	}
}

func wait(t *testing.T, s *Scanner) Status {
	t.Helper()
	for i := 0; i < 400; i++ {
		if st := s.Status(); st.State == "done" {
			return st
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("la búsqueda no terminó")
	return Status{}
}

func TestScanFindsOnlyPrinters(t *testing.T) {
	a := snmpmock.New("public")
	a.SetOID(snmpclient.OIDSysObjectID, "1.3.6.1.4.1.1248.1.1.3.1.3.8.2")
	a.SetString(snmpclient.OIDSysDescr, "EPSON Built-in")
	a.SetString(snmpclient.OIDEpsonModel, "L3250 Series")
	a.SetCounter(snmpclient.OIDMarkerLifeCount, 907)
	addr, err := a.Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()

	s := New()
	s.Cooldown = 0
	s.Prefixes = func() []netip.Prefix { return []netip.Prefix{netip.MustParsePrefix("10.9.9.0/29")} }
	s.Self = func() map[netip.Addr]bool { return nil }
	s.MDNS = func(context.Context) []Service {
		return []Service{{Name: "Impresora sin SNMP", IP: netip.MustParseAddr("10.9.9.5")}}
	}
	s.Probe = func(host, community string, retries int) (*snmpclient.Detection, error) {
		switch host {
		case "10.9.9.1":
			return snmpclient.DetectRetries(addr, community, 500*time.Millisecond, 0)
		case "10.9.9.2": // responde SNMP pero no es impresora (p. ej. un router)
			return &snmpclient.Detection{}, nil
		}
		return nil, context.DeadlineExceeded
	}
	if err := s.Start("public", ""); err != nil {
		t.Fatal(err)
	}
	st := wait(t, s)
	if st.Total != 6 || int(st.Scanned) != 6 {
		t.Fatalf("progreso: %+v", st)
	}
	if len(st.Devices) != 2 {
		t.Fatalf("dispositivos: %+v", st.Devices)
	}
	d := st.Devices[0]
	if d.Host != "10.9.9.1" || d.Profile != "epson" || !d.Recognized || !d.SNMP || d.Name != "L3250 Series" || d.Brand == "" {
		t.Fatalf("epson: %+v", d)
	}
	m := st.Devices[1]
	if m.Host != "10.9.9.5" || m.SNMP || m.Source != "mdns" || m.Profile != "auto" {
		t.Fatalf("mdns: %+v", m)
	}
}

func TestStartRejectsBusyCooldownAndPublicRange(t *testing.T) {
	s := New()
	s.Prefixes = func() []netip.Prefix { return []netip.Prefix{netip.MustParsePrefix("10.9.9.0/30")} }
	s.Self = func() map[netip.Addr]bool { return nil }
	s.MDNS = nil
	release := make(chan struct{})
	s.Probe = func(string, string, int) (*snmpclient.Detection, error) {
		<-release
		return nil, context.Canceled
	}
	if err := s.Start("", "8.8.8.0/24"); err == nil {
		t.Fatal("un rango público debía rechazarse")
	}
	if err := s.Start("", ""); err != nil {
		t.Fatal(err)
	}
	if err := s.Start("", ""); err != ErrBusy {
		t.Fatalf("esperaba ErrBusy: %v", err)
	}
	close(release)
	wait(t, s)
	if err := s.Start("", ""); err != ErrCooldown {
		t.Fatalf("esperaba ErrCooldown: %v", err)
	}
}

func TestParseMDNS(t *testing.T) {
	name := func(s string) dnsmessage.Name { return dnsmessage.MustNewName(s) }
	hdr := func(n string, ty dnsmessage.Type) dnsmessage.ResourceHeader {
		return dnsmessage.ResourceHeader{Name: name(n), Type: ty, Class: dnsmessage.ClassINET}
	}
	m := dnsmessage.Message{
		Header: dnsmessage.Header{Response: true},
		Answers: []dnsmessage.Resource{
			{Header: hdr("_ipp._tcp.local.", dnsmessage.TypePTR), Body: &dnsmessage.PTRResource{PTR: name("EPSON L3250 Series._ipp._tcp.local.")}},
			{Header: hdr("_ipp._tcp.local.", dnsmessage.TypePTR), Body: &dnsmessage.PTRResource{PTR: name("Remota._ipp._tcp.local.")}},
		},
		Additionals: []dnsmessage.Resource{
			{Header: hdr("EPSON L3250 Series._ipp._tcp.local.", dnsmessage.TypeSRV), Body: &dnsmessage.SRVResource{Target: name("EPSON123.local.")}},
			{Header: hdr("EPSON123.local.", dnsmessage.TypeA), Body: &dnsmessage.AResource{A: [4]byte{192, 168, 1, 24}}},
			{Header: hdr("Remota._ipp._tcp.local.", dnsmessage.TypeSRV), Body: &dnsmessage.SRVResource{Target: name("remota.local.")}},
			{Header: hdr("remota.local.", dnsmessage.TypeA), Body: &dnsmessage.AResource{A: [4]byte{8, 8, 8, 8}}}, // pública: se ignora
		},
	}
	b, err := m.Pack()
	if err != nil {
		t.Fatal(err)
	}
	got := ParseMDNS([][]byte{b, []byte("basura")})
	if len(got) != 1 || got[0].Name != "EPSON L3250 Series" || got[0].IP.String() != "192.168.1.24" {
		t.Fatalf("%+v", got)
	}
}
