package store

import (
	"database/sql"
	"errors"
	"strings"
)

const jobsSchema = `
CREATE TABLE IF NOT EXISTS print_jobs(
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  ts INTEGER NOT NULL,
  user TEXT NOT NULL,
  printer TEXT NOT NULL,
  pages INTEGER NOT NULL,
  doc TEXT NOT NULL DEFAULT '',
  ref TEXT NOT NULL DEFAULT '',
  source TEXT NOT NULL,
  UNIQUE(source, ts, user, printer, ref, pages)
);
CREATE INDEX IF NOT EXISTS idx_jobs_ts ON print_jobs(ts);
CREATE TABLE IF NOT EXISTS user_depts(user TEXT PRIMARY KEY, dept TEXT NOT NULL);
`

// PrintJob es un trabajo de impresión importado de un registro.
type PrintJob struct {
	TS      int64
	User    string
	Printer string
	Pages   int64
	Doc     string
	Ref     string
	Source  string
}

// AddPrintJobs guarda trabajos ignorando los ya importados. Devuelve cuántos eran nuevos.
func (s *Store) AddPrintJobs(jobs []PrintJob) (int, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	n := 0
	for _, j := range jobs {
		if j.User == "" || j.Printer == "" || j.Pages <= 0 {
			continue
		}
		r, err := tx.Exec(`INSERT OR IGNORE INTO print_jobs(ts,user,printer,pages,doc,ref,source) VALUES(?,?,?,?,?,?,?)`,
			j.TS, j.User, j.Printer, j.Pages, j.Doc, j.Ref, j.Source)
		if err != nil {
			return 0, err
		}
		if c, _ := r.RowsAffected(); c > 0 {
			n++
		}
	}
	return n, tx.Commit()
}

// JobUsage es lo impreso por un usuario, departamento o impresora.
type JobUsage struct {
	Key   string `json:"key"`
	Jobs  int64  `json:"jobs"`
	Pages int64  `json:"pages"`
}

// NoDept es el nombre del grupo de usuarios sin departamento.
const NoDept = "(sin departamento)"

// JobReport suma las páginas entre from (incl.) y to (excl.) agrupadas por
// "user", "department" o "printer", de mayor a menor.
func (s *Store) JobReport(from, to int64, by string) ([]JobUsage, error) {
	var q string
	switch by {
	case "user":
		q = `SELECT user, COUNT(*), SUM(pages) FROM print_jobs WHERE ts>=? AND ts<? GROUP BY user`
	case "printer":
		q = `SELECT printer, COUNT(*), SUM(pages) FROM print_jobs WHERE ts>=? AND ts<? GROUP BY printer`
	case "department":
		q = `SELECT COALESCE(d.dept, '` + NoDept + `'), COUNT(*), SUM(j.pages) FROM print_jobs j LEFT JOIN user_depts d ON d.user=j.user WHERE j.ts>=? AND j.ts<? GROUP BY COALESCE(d.dept, '` + NoDept + `')`
	default:
		return nil, errors.New("agrupación inválida (user, department o printer)")
	}
	rows, err := s.db.Query(q+` ORDER BY 3 DESC, 1 COLLATE NOCASE`, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []JobUsage{}
	for rows.Next() {
		var u JobUsage
		if err := rows.Scan(&u.Key, &u.Jobs, &u.Pages); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// UserDept es la asignación de un usuario a un departamento.
type UserDept struct {
	User string `json:"user"`
	Dept string `json:"dept"`
}

// JobUsers lista los usuarios con trabajos importados junto con su departamento ("" si no tiene).
func (s *Store) JobUsers() ([]UserDept, error) {
	rows, err := s.db.Query(`SELECT j.user, COALESCE(d.dept,'') FROM (SELECT DISTINCT user FROM print_jobs) j LEFT JOIN user_depts d ON d.user=j.user ORDER BY j.user COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []UserDept{}
	for rows.Next() {
		var u UserDept
		if err := rows.Scan(&u.User, &u.Dept); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// SetUserDept asigna un departamento a un usuario (vacío = quitarlo).
func (s *Store) SetUserDept(user, dept string) error {
	user, dept = strings.TrimSpace(user), strings.TrimSpace(dept)
	if user == "" {
		return errors.New("falta el usuario")
	}
	if len([]rune(dept)) > 60 {
		return errors.New("el nombre del departamento es demasiado largo")
	}
	var err error
	if dept == "" {
		_, err = s.db.Exec(`DELETE FROM user_depts WHERE user=?`, user)
	} else {
		_, err = s.db.Exec(`INSERT INTO user_depts(user,dept) VALUES(?,?) ON CONFLICT(user) DO UPDATE SET dept=excluded.dept`, user, dept)
	}
	return err
}

// CountPrintJobs cuenta los trabajos guardados.
func (s *Store) CountPrintJobs() (n int, err error) {
	err = s.db.QueryRow(`SELECT COUNT(*) FROM print_jobs`).Scan(&n)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return
}
