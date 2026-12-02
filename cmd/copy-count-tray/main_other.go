//go:build !linux && !windows

package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "El icono de bandeja solo está disponible en Windows y Linux. Usa copy-count y abre el panel en el navegador.")
	os.Exit(1)
}
