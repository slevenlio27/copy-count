// Package poller lee periódicamente las impresoras SNMP.
package poller

import (
	"context"
	"log"
	"time"

	"github.com/slevenlio27/copy-count/internal/snmpclient"
	"github.com/slevenlio27/copy-count/internal/store"
)

// PollOne lee una impresora SNMP, guarda la lectura y registra el resultado.
func PollOne(st *store.Store, p store.Printer) error {
	// Perfil "auto": identifica la marca y guarda el perfil elegido.
	if p.Profile == "auto" {
		d, err := snmpclient.Detect(p.Host, p.Community, 0)
		if err != nil {
			st.SetPollResult(p.ID, err.Error())
			return err
		}
		if err := st.SetProfile(p.ID, d.Profile.ID); err != nil {
			return err
		}
		p.Profile = d.Profile.ID
	}
	c, err := snmpclient.Poll(p, 0)
	if err != nil {
		st.SetPollResult(p.ID, err.Error())
		return err
	}
	if err := st.AddReading(c.Reading(p.ID)); err != nil {
		st.SetPollResult(p.ID, err.Error())
		return err
	}
	pollSupplies(st, p)
	return st.SetPollResult(p.ID, c.Warning) // vacío, o un aviso (no es un fallo de lectura)
}

// pollSupplies guarda el nivel de tinta o tóner. Es opcional: si la impresora no
// informa consumibles o falla la lectura, se conserva lo último que se sabía.
func pollSupplies(st *store.Store, p store.Printer) {
	list, err := snmpclient.Supplies(p, 0)
	if err != nil {
		log.Printf("poller: %s: consumibles: %v", p.Name, err)
		return
	}
	if len(list) == 0 {
		return
	}
	out := make([]store.Supply, len(list))
	for i, x := range list {
		out[i] = store.Supply{Name: x.Name, Color: x.Color, Waste: x.Waste, Percent: x.Percent, State: x.State}
	}
	if err := st.ReplaceSupplies(p.ID, out); err != nil {
		log.Printf("poller: %s: consumibles: %v", p.Name, err)
	}
}

// PollAll lee todas las impresoras en modo SNMP.
func PollAll(st *store.Store) {
	ps, err := st.Printers()
	if err != nil {
		log.Printf("poller: %v", err)
		return
	}
	for _, p := range ps {
		if p.Mode != "snmp" {
			continue
		}
		if err := PollOne(st, p); err != nil {
			log.Printf("poller: %s: %v", p.Name, err)
		}
	}
}

// Run lee al arrancar y luego cada interval hasta que ctx termine.
func Run(ctx context.Context, st *store.Store, interval time.Duration) {
	PollAll(st)
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			PollAll(st)
		}
	}
}
