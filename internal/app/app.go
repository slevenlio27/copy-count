// Package app arranca Copy Count: base de datos, lectura periódica, tareas
// programadas y panel web. Lo comparten el ejecutable normal y el de bandeja.
package app

import (
	"context"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/slevenlio27/copy-count/internal/notify"
	"github.com/slevenlio27/copy-count/internal/poller"
	"github.com/slevenlio27/copy-count/internal/store"
	"github.com/slevenlio27/copy-count/internal/web"
)

// Options son los ajustes de arranque.
type Options struct {
	Addr     string        // dirección del panel, p. ej. 127.0.0.1:8080
	DB       string        // archivo SQLite
	Interval time.Duration // cada cuánto se leen las impresoras SNMP
	Version  string
}

// DefaultDB es la ruta de la base de datos en la carpeta de configuración del usuario.
func DefaultDB() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "copy-count.db"
	}
	dir = filepath.Join(dir, "copy-count")
	os.MkdirAll(dir, 0o755)
	return filepath.Join(dir, "copy-count.db")
}

// Run abre la base de datos y sirve el panel hasta que ctx termine.
func Run(ctx context.Context, o Options) error {
	if ok, prev, err := store.ApplyPendingRestore(o.DB, time.Now()); err != nil {
		log.Printf("restauración pendiente descartada: %v", err)
	} else if ok {
		log.Printf("Copia de seguridad restaurada. La base anterior se guardó en %s", prev)
	}
	st, err := store.Open(o.DB)
	if err != nil {
		return err
	}
	defer st.Close()

	go poller.Run(ctx, st, o.Interval)
	go (&notify.Scheduler{St: st, Send: notify.SMTP}).Run(ctx)

	srv := &http.Server{Addr: o.Addr, Handler: (&web.Server{St: st, Auth: true, DBPath: o.DB, Loopback: IsLoopback(o.Addr)}).Handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		sc, c := context.WithTimeout(context.Background(), 3*time.Second)
		defer c()
		srv.Shutdown(sc)
	}()
	log.Printf("Copy Count %s — panel en http://%s  (base de datos: %s)", o.Version, o.Addr, o.DB)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}
