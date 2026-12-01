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
	c, err := snmpclient.Poll(p, 0)
	if err != nil {
		st.SetPollResult(p.ID, err.Error())
		return err
	}
	if err := st.AddReading(c.Reading(p.ID)); err != nil {
		st.SetPollResult(p.ID, err.Error())
		return err
	}
	return st.SetPollResult(p.ID, "")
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
