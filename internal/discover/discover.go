package discover

import (
	"context"
	"errors"
	"net/netip"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/slevenlio27/copy-count/internal/snmpclient"
)

// Device es una impresora encontrada.
type Device struct {
	Host       string `json:"host"`
	Name       string `json:"name"`    // modelo o nombre anunciado
	Brand      string `json:"brand"`   // nombre del perfil, vacío si no se reconoce
	Profile    string `json:"profile"` // id del perfil sugerido ("auto" si no hay SNMP)
	Recognized bool   `json:"recognized"`
	SNMP       bool   `json:"snmp"`   // contesta SNMP (se puede leer sola)
	Source     string `json:"source"` // "snmp", "mdns" o "snmp+mdns"
	Added      bool   `json:"added"`  // ya está registrada
}

// Status es el estado de la búsqueda en curso o de la última.
type Status struct {
	State      string   `json:"state"` // "idle", "running", "done"
	Scanned    int32    `json:"scanned"`
	Total      int      `json:"total"`
	Devices    []Device `json:"devices"`
	Error      string   `json:"error,omitempty"`
	StartedAt  int64    `json:"startedAt"`
	FinishedAt int64    `json:"finishedAt"`
}

var (
	ErrBusy     = errors.New("ya hay una búsqueda en curso")
	ErrCooldown = errors.New("espera unos segundos antes de buscar de nuevo")
)

// Scanner ejecuta búsquedas. Los campos de función se pueden reemplazar en pruebas.
type Scanner struct {
	Prefixes func() []netip.Prefix
	Self     func() map[netip.Addr]bool
	Probe    func(host, community string, retries int) (*snmpclient.Detection, error)
	MDNS     func(ctx context.Context) []Service

	Workers  int           // sondeos simultáneos (48)
	Timeout  time.Duration // por sondeo (800 ms)
	Limit    time.Duration // duración máxima de una búsqueda (90 s)
	Cooldown time.Duration // pausa entre búsquedas (10 s)

	mu      sync.Mutex
	st      Status
	scanned atomic.Int32
	last    time.Time
}

// New crea un Scanner con los valores por defecto.
func New() *Scanner {
	s := &Scanner{Workers: 48, Timeout: 800 * time.Millisecond, Limit: 90 * time.Second, Cooldown: 10 * time.Second}
	s.Prefixes, s.Self = LocalPrefixes, SelfAddrs
	s.Probe = func(h, c string, r int) (*snmpclient.Detection, error) {
		return snmpclient.DetectRetries(h, c, s.Timeout, r)
	}
	s.MDNS = func(ctx context.Context) []Service { return QueryMDNS(ctx, 3*time.Second) }
	return s
}

// Status devuelve una copia del estado actual.
func (s *Scanner) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.st
	if st.State == "" {
		st.State = "idle"
	}
	st.Scanned = s.scanned.Load()
	st.Devices = append([]Device{}, st.Devices...)
	return st
}

// Start inicia una búsqueda en segundo plano. cidr vacío = subredes locales.
func (s *Scanner) Start(community, cidr string) error {
	if community == "" {
		community = "public"
	}
	prefixes := []netip.Prefix(nil)
	if strings.TrimSpace(cidr) != "" {
		p, err := ParseCIDR(strings.TrimSpace(cidr))
		if err != nil {
			return err
		}
		prefixes = []netip.Prefix{p}
	} else {
		prefixes = s.Prefixes()
	}
	hosts := Hosts(prefixes, s.Self())

	s.mu.Lock()
	if s.st.State == "running" {
		s.mu.Unlock()
		return ErrBusy
	}
	if !s.last.IsZero() && time.Since(s.last) < s.Cooldown {
		s.mu.Unlock()
		return ErrCooldown
	}
	s.scanned.Store(0)
	s.st = Status{State: "running", Total: len(hosts), Devices: []Device{}, StartedAt: time.Now().Unix()}
	s.mu.Unlock()

	go s.run(community, hosts)
	return nil
}

func (s *Scanner) add(d Device) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, e := range s.st.Devices {
		if e.Host == d.Host {
			if d.Name != "" && (e.Name == "" || !e.SNMP) {
				s.st.Devices[i].Name = d.Name
			}
			if e.Source != d.Source {
				s.st.Devices[i].Source = "snmp+mdns"
			}
			return
		}
	}
	s.st.Devices = append(s.st.Devices, d)
}

func (s *Scanner) device(host, community string, retries int) (Device, bool) {
	det, err := s.Probe(host, community, retries)
	if err != nil || !(det.HasPageCount || det.Recognized) {
		return Device{}, false
	}
	d := Device{Host: host, SNMP: true, Source: "snmp", Profile: det.Profile.ID, Recognized: det.Recognized, Name: det.Model}
	if det.Recognized {
		d.Brand = det.Profile.Name
	}
	if d.Name == "" {
		d.Name = det.Descr
	}
	if len(d.Name) > 80 {
		d.Name = d.Name[:80]
	}
	return d, true
}

func (s *Scanner) run(community string, hosts []netip.Addr) {
	ctx, cancel := context.WithTimeout(context.Background(), s.Limit)
	defer cancel()

	// mDNS en paralelo con el barrido.
	var mdns []Service
	var wg sync.WaitGroup
	if s.MDNS != nil {
		wg.Add(1)
		go func() { defer wg.Done(); mdns = s.MDNS(ctx) }()
	}

	ch := make(chan netip.Addr)
	var pw sync.WaitGroup
	for i := 0; i < s.Workers; i++ {
		pw.Add(1)
		go func() {
			defer pw.Done()
			for ip := range ch {
				if d, ok := s.device(ip.String(), community, 0); ok {
					s.add(d)
				}
				s.scanned.Add(1)
			}
		}()
	}
feed:
	for _, ip := range hosts {
		select {
		case ch <- ip:
		case <-ctx.Done():
			break feed
		}
	}
	close(ch)
	pw.Wait()
	wg.Wait()

	// Anunciadas por mDNS: completa el nombre o las agrega sin SNMP.
	known := map[string]bool{}
	for _, h := range hosts {
		known[h.String()] = true
	}
	for _, sv := range mdns {
		host := sv.IP.String()
		if known[host] {
			s.markMDNS(host, sv.Name)
			continue
		}
		if ctx.Err() != nil {
			break
		}
		if d, ok := s.device(host, community, 1); ok {
			d.Source = "snmp+mdns"
			if sv.Name != "" {
				d.Name = sv.Name
			}
			s.add(d)
		} else {
			s.add(Device{Host: host, Name: sv.Name, Profile: "auto", Source: "mdns"})
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if ctx.Err() != nil {
		s.st.Error = "la búsqueda tardó demasiado y se detuvo; los resultados pueden estar incompletos"
	}
	sort.Slice(s.st.Devices, func(i, j int) bool {
		a, b := netip.MustParseAddr(s.st.Devices[i].Host), netip.MustParseAddr(s.st.Devices[j].Host)
		return a.Less(b)
	})
	s.st.State, s.st.FinishedAt = "done", time.Now().Unix()
	s.last = time.Now()
}

// markMDNS anota que una impresora ya hallada por SNMP también se anuncia por
// mDNS, o agrega la que no contestó SNMP en el barrido.
func (s *Scanner) markMDNS(host, name string) {
	s.mu.Lock()
	for i, e := range s.st.Devices {
		if e.Host == host {
			s.st.Devices[i].Source = "snmp+mdns"
			if name != "" {
				s.st.Devices[i].Name = name
			}
			s.mu.Unlock()
			return
		}
	}
	s.mu.Unlock()
	s.add(Device{Host: host, Name: name, Profile: "auto", Source: "mdns"})
}
