package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newDB(t *testing.T, path string) *Store {
	t.Helper()
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func TestBackupVerifyRestore(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "a.db")
	st := newDB(t, db)
	if _, err := st.db.Exec("INSERT INTO printers(name,mode,created_at) VALUES('P1','manual','2026-01-01')"); err != nil {
		t.Fatal(err)
	}
	bak := filepath.Join(dir, "copia.db")
	if err := st.Backup(bak); err != nil {
		t.Fatal(err)
	}
	if err := st.Backup(bak); err == nil {
		t.Fatal("no debe sobrescribir una copia existente")
	}
	info, err := Verify(bak)
	if err != nil || info.Printers != 1 {
		t.Fatalf("%+v %v", info, err)
	}
	// Se agrega otra impresora y se restaura la copia: debe volver a 1.
	st.db.Exec("INSERT INTO printers(name,mode,created_at) VALUES('P2','manual','2026-01-01')")
	st.Close()
	prev, err := Restore(db, bak, time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC))
	if err != nil || !strings.HasSuffix(prev, "20260102-030405.bak") {
		t.Fatalf("%q %v", prev, err)
	}
	if i, err := Verify(db); err != nil || i.Printers != 1 {
		t.Fatalf("%+v %v", i, err)
	}
	if i, err := Verify(prev); err != nil || i.Printers != 2 {
		t.Fatalf("la base anterior debe quedar guardada: %+v %v", i, err)
	}
}

func TestVerifyRechaza(t *testing.T) {
	dir := t.TempDir()
	w := func(name, data string) string {
		p := filepath.Join(dir, name)
		os.WriteFile(p, []byte(data), 0o600)
		return p
	}
	for name, p := range map[string]string{
		"vacío":     w("v.db", ""),
		"texto":     w("t.db", "hola, esto no es sqlite"),
		"no existe": filepath.Join(dir, "nada.db"),
	} {
		if _, err := Verify(p); err == nil {
			t.Errorf("%s: debía fallar", name)
		}
	}
	// SQLite válido pero ajeno a Copy Count.
	ajena := filepath.Join(dir, "x.db")
	st, _ := Open(":memory:")
	st.db.Exec("DROP TABLE readings")
	if err := st.Backup(ajena); err != nil {
		t.Fatal(err)
	}
	if _, err := Verify(ajena); err == nil || !strings.Contains(err.Error(), "readings") {
		t.Fatalf("%v", err)
	}
	// Truncada: la integridad o el encabezado deben fallar.
	ok := filepath.Join(dir, "ok.db")
	s2 := newDB(t, filepath.Join(dir, "b.db"))
	s2.Backup(ok)
	s2.Close()
	b, _ := os.ReadFile(ok)
	if _, err := Verify(w("cortada.db", string(b[:len(b)/2]))); err == nil {
		t.Fatal("una copia truncada debe fallar")
	}
}

func TestCopiaAntesDeActualizar(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "v1.db")
	st := newDB(t, db)
	st.db.Exec("INSERT INTO printers(name,mode,created_at) VALUES('Vieja','manual','2026-01-01')")
	st.db.Exec("PRAGMA user_version=0") // simula una base de v0.1.0
	st.Close()
	st = newDB(t, db)
	st.Close()
	bak := db + ".antes-de-actualizar-v0.bak"
	if i, err := Verify(bak); err != nil || i.Printers != 1 {
		t.Fatalf("falta la copia previa: %+v %v", i, err)
	}
	// Una base ya actualizada no genera otra copia.
	os.Remove(bak)
	st = newDB(t, db)
	st.Close()
	if _, err := os.Stat(bak); err == nil {
		t.Fatal("no debe copiar si la versión ya es la actual")
	}
	// Una base nueva tampoco.
	n := filepath.Join(dir, "n.db")
	newDB(t, n).Close()
	if m, _ := filepath.Glob(n + ".antes*"); len(m) != 0 {
		t.Fatal(m)
	}
}

func TestApplyPendingRestore(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "a.db")
	if ok, _, err := ApplyPendingRestore(db, time.Now()); ok || err != nil {
		t.Fatal("sin pendiente no hace nada")
	}
	st := newDB(t, db)
	st.db.Exec("INSERT INTO printers(name,mode,created_at) VALUES('A','manual',1)")
	bak := filepath.Join(dir, "c.db")
	st.Backup(bak)
	st.db.Exec("INSERT INTO printers(name,mode,created_at) VALUES('B','manual',1)")
	st.Close()
	os.Rename(bak, PendingRestorePath(db))
	ok, prev, err := ApplyPendingRestore(db, time.Now())
	if !ok || err != nil || prev == "" {
		t.Fatalf("%v %q %v", ok, prev, err)
	}
	if _, err := os.Stat(PendingRestorePath(db)); err == nil {
		t.Fatal("el pendiente debe borrarse")
	}
	if i, _ := Verify(db); i.Printers != 1 {
		t.Fatalf("%+v", i)
	}
	// Pendiente inválido: se descarta y la base queda intacta.
	os.WriteFile(PendingRestorePath(db), []byte("basura"), 0o600)
	if ok, _, err := ApplyPendingRestore(db, time.Now()); ok || err == nil {
		t.Fatal("debe rechazar")
	}
	if i, err := Verify(db); err != nil || i.Printers != 1 {
		t.Fatal("la base no debe tocarse")
	}
}
