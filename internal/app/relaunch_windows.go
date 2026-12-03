//go:build windows

package app

import (
	"os"
	"os/exec"

	"github.com/slevenlio27/copy-count/internal/update"
)

// Relaunch arranca el ejecutable (ya actualizado) con los mismos argumentos.
// El llamador debe terminar el proceso actual enseguida.
func Relaunch() error {
	exe, err := update.ExePath()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, os.Args[1:]...)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
