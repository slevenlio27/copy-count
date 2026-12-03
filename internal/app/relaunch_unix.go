//go:build !windows

package app

import (
	"os"
	"syscall"

	"github.com/slevenlio27/copy-count/internal/update"
)

// Relaunch sustituye este proceso por el ejecutable (ya actualizado), con los mismos
// argumentos. Conserva el PID, así que systemd y launchd no notan el cambio.
func Relaunch() error {
	exe, err := update.ExePath()
	if err != nil {
		return err
	}
	return syscall.Exec(exe, os.Args, os.Environ())
}
