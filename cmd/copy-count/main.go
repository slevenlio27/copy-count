// Copy Count: cuenta las copias impresas (color y blanco y negro) de tus impresoras.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"time"

	"github.com/slevenlio27/copy-count/internal/notify"
	"github.com/slevenlio27/copy-count/internal/poller"
	"github.com/slevenlio27/copy-count/internal/printlog"
	"github.com/slevenlio27/copy-count/internal/snmpclient"
	"github.com/slevenlio27/copy-count/internal/snmpmock"
	"github.com/slevenlio27/copy-count/internal/store"
	"github.com/slevenlio27/copy-count/internal/web"
)

var version = "dev"

func defaultDB() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "copy-count.db"
	}
	dir = filepath.Join(dir, "copy-count")
	os.MkdirAll(dir, 0o755)
	return filepath.Join(dir, "copy-count.db")
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "mock" {
		runMock(os.Args[2:])
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "import" {
		runImport(os.Args[2:])
		return
	}
	addr := flag.String("addr", "127.0.0.1:8080", "dirección donde sirve el panel")
	dbPath := flag.String("db", defaultDB(), "archivo de la base de datos SQLite")
	interval := flag.Duration("interval", 60*time.Minute, "cada cuánto se leen las impresoras SNMP")
	showVersion := flag.Bool("version", false, "muestra la versión")
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "Uso: copy-count [opciones]\n     copy-count import -format cups|csv -file RUTA   (importa un registro de impresión)\n     copy-count mock [-addr 127.0.0.1:1161]   (impresora SNMP simulada para pruebas)\n\n")
		flag.PrintDefaults()
	}
	flag.Parse()
	if *showVersion {
		fmt.Println("copy-count", version)
		return
	}
	st, err := store.Open(*dbPath)
	if err != nil {
		log.Fatalf("no se pudo abrir la base de datos: %v", err)
	}
	defer st.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	go poller.Run(ctx, st, *interval)
	go (&notify.Scheduler{St: st, Send: notify.SMTP}).Run(ctx)

	srv := &http.Server{Addr: *addr, Handler: (&web.Server{St: st}).Handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		sc, c := context.WithTimeout(context.Background(), 3*time.Second)
		defer c()
		srv.Shutdown(sc)
	}()
	log.Printf("Copy Count %s — panel en http://%s  (base de datos: %s)", version, *addr, *dbPath)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}

// runImport importa un registro de impresión (CUPS page_log o CSV) a la base de datos.
func runImport(args []string) {
	fs := flag.NewFlagSet("import", flag.ExitOnError)
	format := fs.String("format", "cups", "formato del archivo: cups o csv")
	file := fs.String("file", "", "archivo a importar (para CUPS: /var/log/cups/page_log)")
	dbPath := fs.String("db", defaultDB(), "archivo de la base de datos SQLite")
	fs.Parse(args)
	if *file == "" {
		fmt.Fprintln(os.Stderr, "Uso: copy-count import -format cups|csv -file RUTA [-db BASE.db]")
		os.Exit(2)
	}
	f, err := os.Open(*file)
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	var res printlog.Result
	switch *format {
	case "cups":
		res, err = printlog.ParseCUPS(f)
	case "csv":
		res, err = printlog.ParseCSV(f, time.Local)
	default:
		log.Fatalf("formato inválido %q (cups o csv)", *format)
	}
	if err != nil {
		log.Fatal(err)
	}
	st, err := store.Open(*dbPath)
	if err != nil {
		log.Fatalf("no se pudo abrir la base de datos: %v", err)
	}
	defer st.Close()
	jobs := make([]store.PrintJob, len(res.Jobs))
	for i, j := range res.Jobs {
		jobs[i] = store.PrintJob{TS: j.TS, User: j.User, Printer: j.Printer, Pages: j.Pages, Doc: j.Doc, Ref: j.Ref, Source: j.Source}
	}
	n, err := st.AddPrintJobs(jobs)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Leídos %d trabajos: %d nuevos, %d ya importados, %d líneas ignoradas.\n", len(res.Jobs), n, len(res.Jobs)-n, res.Skipped)
}

// runMock levanta una impresora SNMP simulada cuyos contadores suben con el tiempo.
func runMock(args []string) {
	fs := flag.NewFlagSet("mock", flag.ExitOnError)
	addr := fs.String("addr", "127.0.0.1:1161", "dirección UDP del agente simulado")
	fs.Parse(args)
	const oidColor, oidMono = ".1.3.6.1.4.1.99999.1.1", ".1.3.6.1.4.1.99999.1.2"
	a := snmpmock.New("public")
	a.SetString(snmpclient.OIDSysDescr, "Impresora simulada Copy Count")
	a.SetCounter(snmpclient.OIDMarkerLifeCount, 5000)
	a.SetCounter(oidColor, 1000)
	a.SetCounter(oidMono, 4000)
	// Consumibles de ejemplo (Printer-MIB): negro 80 %, cian 12 %, magenta sin dato y caja de residuos 92 %.
	for i, sp := range []struct {
		name, color    string
		class, max, lv int64
	}{{"Tóner negro", "black", 3, 100, 80}, {"Tóner cian", "cyan", 3, 100, 12}, {"Tóner magenta", "magenta", 3, -2, -2}, {"Caja de residuos", "", 4, 100, 92}} {
		n := fmt.Sprint(i + 1)
		a.SetString(".1.3.6.1.2.1.43.11.1.1.6.1."+n, sp.name)
		a.SetInt(".1.3.6.1.2.1.43.11.1.1.4.1."+n, sp.class)
		a.SetInt(".1.3.6.1.2.1.43.11.1.1.8.1."+n, sp.max)
		a.SetInt(".1.3.6.1.2.1.43.11.1.1.9.1."+n, sp.lv)
		if sp.color != "" {
			a.SetInt(".1.3.6.1.2.1.43.11.1.1.3.1."+n, int64(i+1))
			a.SetString(".1.3.6.1.2.1.43.12.1.1.4.1."+n, sp.color)
		}
	}
	real, err := a.Listen(*addr)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("Impresora simulada en %s (comunidad public). Perfil personalizado: total %s, color %s, B/N %s",
		real, snmpclient.OIDMarkerLifeCount, oidColor, oidMono)
	for range time.Tick(5 * time.Second) { // ~12 páginas por minuto
		a.AddCounter(snmpclient.OIDMarkerLifeCount, 1)
		a.AddCounter(oidMono, 1)
	}
}
