package store

import (
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"time"
)

// schemaVersion es la versión de esquema que escribe esta versión del programa
// (PRAGMA user_version). Si una base trae un número menor, se copia antes de migrarla.
const schemaVersion = 1

// BackupInfo resume el contenido de una copia de seguridad.
type BackupInfo struct {
	Printers int `json:"printers"`
	Readings int `json:"readings"`
	Users    int `json:"users"`
}

// Backup guarda una copia consistente de la base de datos en dest (que no debe existir).
func (s *Store) Backup(dest string) error {
	if _, err := os.Stat(dest); err == nil {
		return fmt.Errorf("ya existe %s", dest)
	}
	_, err := s.db.Exec("VACUUM INTO ?", dest)
	return err
}

// Verify abre path en solo lectura, comprueba su integridad y que sea una base de Copy Count.
func Verify(path string) (BackupInfo, error) {
	var info BackupInfo
	st, err := os.Stat(path)
	if err != nil {
		return info, err
	}
	if st.Size() == 0 {
		return info, errors.New("el archivo está vacío")
	}
	hdr := make([]byte, 16)
	f, err := os.Open(path)
	if err != nil {
		return info, err
	}
	_, err = io.ReadFull(f, hdr)
	f.Close()
	if err != nil || string(hdr) != "SQLite format 3\x00" {
		return info, errors.New("no es una base de datos SQLite")
	}
	u := url.URL{Scheme: "file", Path: filepath.ToSlash(path), RawQuery: "mode=ro&immutable=1"}
	if filepath.VolumeName(path) != "" {
		u.Path = "/" + u.Path
	}
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return info, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	var res string
	if err := db.QueryRow("PRAGMA integrity_check").Scan(&res); err != nil {
		return info, fmt.Errorf("base dañada: %w", err)
	}
	if res != "ok" {
		return info, fmt.Errorf("la base está dañada: %s", res)
	}
	for _, t := range []string{"printers", "readings"} {
		var n int
		if err := db.QueryRow("SELECT count(*) FROM sqlite_master WHERE type='table' AND name=?", t).Scan(&n); err != nil || n == 0 {
			return info, errors.New("no parece una base de Copy Count (falta la tabla " + t + ")")
		}
	}
	db.QueryRow("SELECT count(*) FROM printers").Scan(&info.Printers)
	db.QueryRow("SELECT count(*) FROM readings").Scan(&info.Readings)
	db.QueryRow("SELECT count(*) FROM sqlite_master WHERE name='users'").Scan(&info.Users)
	if info.Users > 0 {
		db.QueryRow("SELECT count(*) FROM users").Scan(&info.Users)
	}
	return info, nil
}

// Restore reemplaza la base dbPath por la copia backup. Debe llamarse con la base cerrada.
// Antes valida la copia y guarda la base actual junto a ella (…​.antes-de-restaurar-FECHA.bak).
// Devuelve la ruta de esa copia de la base anterior ("" si no había base).
func Restore(dbPath, backup string, now time.Time) (string, error) {
	if _, err := Verify(backup); err != nil {
		return "", fmt.Errorf("la copia no es válida: %w", err)
	}
	prev := ""
	if st, err := os.Stat(dbPath); err == nil && st.Size() > 0 {
		cur, err := Open(dbPath)
		if err != nil {
			return "", fmt.Errorf("no se pudo guardar la base actual: %w", err)
		}
		prev = dbPath + ".antes-de-restaurar-" + now.Format("20060102-150405") + ".bak"
		err = cur.Backup(prev)
		cur.Close()
		if err != nil {
			return "", fmt.Errorf("no se pudo guardar la base actual: %w", err)
		}
	}
	tmp := dbPath + ".restore-tmp"
	if err := copyFile(backup, tmp); err != nil {
		return prev, err
	}
	os.Remove(dbPath + "-wal")
	os.Remove(dbPath + "-shm")
	if err := os.Rename(tmp, dbPath); err != nil {
		os.Remove(tmp)
		return prev, err
	}
	return prev, nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// preUpgradeBackup copia el archivo existente antes de migrar su esquema a una versión nueva.
func preUpgradeBackup(db *sql.DB, path string) error {
	if path == ":memory:" {
		return nil
	}
	st, err := os.Stat(path)
	if err != nil || st.Size() == 0 {
		return nil // base nueva: nada que copiar
	}
	var v int
	if err := db.QueryRow("PRAGMA user_version").Scan(&v); err != nil || v >= schemaVersion {
		return err
	}
	var n int
	db.QueryRow("SELECT count(*) FROM sqlite_master WHERE type='table'").Scan(&n)
	if n == 0 {
		return nil
	}
	dest := fmt.Sprintf("%s.antes-de-actualizar-v%d.bak", path, v)
	if _, err := os.Stat(dest); err == nil {
		return nil
	}
	if _, err := db.Exec("VACUUM INTO ?", dest); err != nil {
		return fmt.Errorf("no se pudo copiar la base antes de actualizarla: %w", err)
	}
	return nil
}

// PendingRestorePath es donde el panel deja una copia subida para restaurarla al reiniciar.
func PendingRestorePath(dbPath string) string { return dbPath + ".restaurar" }

// ApplyPendingRestore aplica, antes de abrir la base, una restauración que el panel dejó pendiente.
// Si la copia no es válida, la descarta y devuelve el error (la base actual no se toca).
func ApplyPendingRestore(dbPath string, now time.Time) (applied bool, prev string, err error) {
	p := PendingRestorePath(dbPath)
	if _, e := os.Stat(p); e != nil {
		return false, "", nil
	}
	defer os.Remove(p)
	prev, err = Restore(dbPath, p, now)
	return err == nil, prev, err
}
