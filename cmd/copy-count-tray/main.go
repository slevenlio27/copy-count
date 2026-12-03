//go:build linux || windows

// Copy Count con icono en la bandeja del sistema: arranca el mismo programa y
// añade un icono con acceso directo al panel. Es un ejecutable aparte porque
// el icono depende de cada sistema (en macOS exige CGO y no se incluye).
package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"os/exec"
	"runtime"
	"sync/atomic"
	"time"

	"fyne.io/systray"
	"github.com/slevenlio27/copy-count/internal/app"
)

var version = "dev"

func openURL(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	if err := cmd.Start(); err != nil {
		log.Printf("no se pudo abrir el navegador: %v (abre %s a mano)", err, url)
		return
	}
	go cmd.Wait()
}

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "dirección donde sirve el panel")
	dbPath := flag.String("db", app.DefaultDB(), "archivo de la base de datos SQLite")
	interval := flag.Duration("interval", 60*time.Minute, "cada cuánto se leen las impresoras SNMP")
	open := flag.Bool("open", false, "abre el panel en el navegador al arrancar")
	flag.Parse()
	url := app.PanelURL(*addr)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	var restart atomic.Bool
	go func() {
		defer close(done)
		err := app.Run(ctx, app.Options{Addr: *addr, DB: *dbPath, Interval: *interval, Version: version})
		if errors.Is(err, app.ErrRestart) {
			restart.Store(true)
			systray.Quit()
		} else if err != nil {
			log.Printf("Copy Count: %v", err)
		}
	}()

	systray.Run(func() {
		systray.SetIcon(icon)
		systray.SetTitle("Copy Count")
		systray.SetTooltip("Copy Count — " + url)
		mOpen := systray.AddMenuItem("Abrir panel", "Abre el panel en el navegador")
		systray.AddSeparator()
		mQuit := systray.AddMenuItem("Salir", "Cierra Copy Count")
		if *open {
			openURL(url)
		}
		go func() {
			for {
				select {
				case <-mOpen.ClickedCh:
					openURL(url)
				case <-mQuit.ClickedCh:
					systray.Quit()
					return
				}
			}
		}()
	}, func() {
		cancel()
		select { // deja cerrar la base de datos con calma
		case <-done:
		case <-time.After(5 * time.Second):
		}
	})
	if restart.Load() { // actualización aplicada: arranca la versión nueva
		log.Print("Reiniciando con la versión actualizada…")
		if err := app.Relaunch(); err != nil {
			log.Fatal(err)
		}
	}
}
