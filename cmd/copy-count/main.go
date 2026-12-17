// Copy Count: cuenta las copias impresas (color y blanco y negro) de tus impresoras.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"time"

	"github.com/slevenlio27/copy-count/internal/app"
	"github.com/slevenlio27/copy-count/internal/billing"
	"github.com/slevenlio27/copy-count/internal/printlog"
	"github.com/slevenlio27/copy-count/internal/profiles"
	"github.com/slevenlio27/copy-count/internal/snmpclient"
	"github.com/slevenlio27/copy-count/internal/snmpmock"
	"github.com/slevenlio27/copy-count/internal/store"
)

var version = "dev"

func defaultDB() string { return app.DefaultDB() }

func main() {
	if len(os.Args) > 1 && os.Args[1] == "mock" {
		runMock(os.Args[2:])
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "import" {
		runImport(os.Args[2:])
		return
	}
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "backup":
			runBackup(os.Args[2:])
			return
		case "restore":
			runRestore(os.Args[2:])
			return
		case "verify":
			runVerify(os.Args[2:])
			return
		}
	}
	if len(os.Args) > 1 && os.Args[1] == "receipt" {
		runReceipt(os.Args[2:])
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "profile" {
		runProfile(os.Args[2:])
		return
	}
	addr := flag.String("addr", "127.0.0.1:8080", "dirección donde sirve el panel")
	dbPath := flag.String("db", defaultDB(), "archivo de la base de datos SQLite")
	interval := flag.Duration("interval", 60*time.Minute, "cada cuánto se leen las impresoras SNMP")
	showVersion := flag.Bool("version", false, "muestra la versión")
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "Uso: copy-count [opciones]\n     copy-count import -format cups|csv -file RUTA   (importa un registro de impresión)\n     copy-count backup [-out ARCHIVO.db]   (copia de seguridad de la base de datos)\n     copy-count verify ARCHIVO.db   (comprueba que una copia esté íntegra)\n     copy-count restore -file ARCHIVO.db   (restaura una copia; cierra antes Copy Count)\n     copy-count profile -walk ARCHIVO [-color N -mono N]   (genera un perfil de impresora desde un snmpwalk)\n     copy-count profile -check profiles.json   (valida un archivo de perfiles)\n     copy-count receipt -client NOMBRE|ID [-from AAAA-MM-DD -to AAAA-MM-DD] [-lang es|en|pt|fr] [-out ARCHIVO.pdf]   (recibo PDF de un cliente; -list muestra los clientes)\n     copy-count mock [-addr 127.0.0.1:1161]   (impresora SNMP simulada para pruebas)\n\n")
		flag.PrintDefaults()
	}
	flag.Parse()
	if *showVersion {
		fmt.Println("copy-count", version)
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	err := app.Run(ctx, app.Options{Addr: *addr, DB: *dbPath, Interval: *interval, Version: version})
	if errors.Is(err, app.ErrRestart) {
		log.Print("Reiniciando con la versión actualizada…")
		err = app.Relaunch()
	}
	if err != nil {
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

// runProfile genera un perfil comunitario desde un snmpwalk o valida un profiles.json.
func runProfile(args []string) {
	fs := flag.NewFlagSet("profile", flag.ExitOnError)
	walk := fs.String("walk", "", "archivo con la salida de snmpwalk -On")
	check := fs.String("check", "", "valida un archivo JSON de perfiles")
	color := fs.Int64("color", -1, "contador de color que muestra la hoja de uso de la impresora")
	mono := fs.Int64("mono", -1, "contador de blanco y negro que muestra la hoja de uso")
	id := fs.String("id", "", "id del perfil (opcional)")
	fs.Parse(args)
	if *check != "" {
		b, err := os.ReadFile(*check)
		if err != nil {
			log.Fatal(err)
		}
		ps, err := profiles.Parse(b)
		if err != nil {
			log.Fatalf("inválido: %v", err)
		}
		fmt.Printf("OK: %d perfiles válidos.\n", len(ps))
		return
	}
	if *walk == "" {
		fmt.Fprintln(os.Stderr, "Uso: copy-count profile -walk ARCHIVO [-color N -mono N] [-id ID]\n     copy-count profile -check profiles.json")
		os.Exit(2)
	}
	b, err := os.ReadFile(*walk)
	if err != nil {
		log.Fatal(err)
	}
	entries, err := profiles.ParseWalk(strings.NewReader(string(b)))
	if err != nil {
		log.Fatal(err)
	}
	h := profiles.ParseHints(string(b))
	if *color >= 0 {
		h.Color = color
	}
	if *mono >= 0 {
		h.Mono = mono
	}
	if *id != "" {
		h.ID = *id
	}
	s, err := profiles.Suggest(entries, h)
	if err != nil {
		log.Fatal(err)
	}
	for _, w := range s.Warnings {
		fmt.Fprintln(os.Stderr, "Aviso:", w)
	}
	fmt.Println(s.JSON())
}

func runBackup(args []string) {
	fs := flag.NewFlagSet("backup", flag.ExitOnError)
	dbPath := fs.String("db", defaultDB(), "archivo de la base de datos SQLite")
	out := fs.String("out", "", "archivo de destino (por omisión copy-count-AAAA-MM-DD.db en la carpeta actual)")
	fs.Parse(args)
	if _, err := os.Stat(*dbPath); err != nil {
		log.Fatalf("no existe la base de datos %s", *dbPath)
	}
	if *out == "" {
		*out = "copy-count-" + time.Now().Format("2006-01-02") + ".db"
	}
	st, err := store.Open(*dbPath)
	if err != nil {
		log.Fatalf("no se pudo abrir la base de datos: %v", err)
	}
	defer st.Close()
	if err := st.Backup(*out); err != nil {
		log.Fatal(err)
	}
	info, err := store.Verify(*out)
	if err != nil {
		os.Remove(*out)
		log.Fatalf("la copia salió dañada y se descartó: %v", err)
	}
	fmt.Printf("Copia guardada en %s (%d impresoras, %d lecturas, %d cuentas). Integridad verificada.\n", *out, info.Printers, info.Readings, info.Users)
}

func runVerify(args []string) {
	if len(args) != 1 {
		fmt.Fprintln(os.Stderr, "Uso: copy-count verify ARCHIVO.db")
		os.Exit(2)
	}
	info, err := store.Verify(args[0])
	if err != nil {
		log.Fatalf("copia no válida: %v", err)
	}
	fmt.Printf("OK: %d impresoras, %d lecturas, %d cuentas.\n", info.Printers, info.Readings, info.Users)
}

func runRestore(args []string) {
	fs := flag.NewFlagSet("restore", flag.ExitOnError)
	dbPath := fs.String("db", defaultDB(), "archivo de la base de datos SQLite")
	file := fs.String("file", "", "copia de seguridad a restaurar")
	fs.Parse(args)
	if *file == "" {
		fmt.Fprintln(os.Stderr, "Uso: copy-count restore -file ARCHIVO.db [-db BASE.db]   (cierra Copy Count antes)")
		os.Exit(2)
	}
	prev, err := store.Restore(*dbPath, *file, time.Now())
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Base restaurada en %s.\n", *dbPath)
	if prev != "" {
		fmt.Printf("La base anterior se guardó en %s.\n", prev)
	}
}

func runReceipt(args []string) {
	fs := flag.NewFlagSet("receipt", flag.ExitOnError)
	dbPath := fs.String("db", defaultDB(), "archivo de la base de datos SQLite")
	client := fs.String("client", "", "nombre o id del cliente")
	list := fs.Bool("list", false, "lista los clientes y termina")
	from := fs.String("from", "", "primer día, AAAA-MM-DD (por omisión el día 1 del mes pasado)")
	to := fs.String("to", "", "último día, AAAA-MM-DD (por omisión el fin del mes pasado)")
	lang := fs.String("lang", "es", "idioma del recibo: es, en, pt o fr")
	out := fs.String("out", "", "archivo de destino (por omisión NUMERO_cliente.pdf en la carpeta actual)")
	fs.Parse(args)
	if _, err := os.Stat(*dbPath); err != nil {
		log.Fatalf("no existe la base de datos %s", *dbPath)
	}
	st, err := store.Open(*dbPath)
	if err != nil {
		log.Fatalf("no se pudo abrir la base de datos: %v", err)
	}
	defer st.Close()
	cs, err := st.Clients()
	if err != nil {
		log.Fatal(err)
	}
	if *list {
		for _, c := range cs {
			fmt.Printf("%d\t%s\n", c.ID, c.Name)
		}
		return
	}
	if *client == "" {
		fmt.Fprintln(os.Stderr, "Uso: copy-count receipt -client NOMBRE|ID [-from F -to F] [-lang es] [-out ARCHIVO.pdf]")
		os.Exit(2)
	}
	if !billing.ValidLang(*lang) {
		log.Fatalf("idioma no válido: %s", *lang)
	}
	var found *store.Client
	for i, c := range cs {
		if strconv.FormatInt(c.ID, 10) == *client || strings.EqualFold(c.Name, *client) {
			found = &cs[i]
			break
		}
	}
	if found == nil {
		log.Fatalf("no hay un cliente %q (usa -list para verlos)", *client)
	}
	now := time.Now()
	first := time.Date(now.Year(), now.Month()-1, 1, 0, 0, 0, 0, now.Location())
	f, t := first, first.AddDate(0, 1, -1)
	if *from != "" {
		if f, err = time.ParseInLocation("2006-01-02", *from, now.Location()); err != nil {
			log.Fatalf("-from inválido: %v", err)
		}
		t = f
	}
	if *to != "" {
		if t, err = time.ParseInLocation("2006-01-02", *to, now.Location()); err != nil {
			log.Fatalf("-to inválido: %v", err)
		}
	}
	rc, err := billing.Build(st, found.ID, f, t, now)
	if err != nil {
		log.Fatal(err)
	}
	data, err := rc.PDF(*lang)
	if err != nil {
		log.Fatal(err)
	}
	if *out == "" {
		*out = rc.Number + ".pdf"
	}
	if err := os.WriteFile(*out, data, 0o644); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Recibo %s de %s guardado en %s (total %.2f %s).\n", rc.Number, found.Name, *out, rc.Total, rc.Currency)
}
