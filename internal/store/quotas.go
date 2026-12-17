package store

import (
	"errors"
	"strings"
)

const quotasSchema = `
CREATE TABLE IF NOT EXISTS quotas(
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  scope TEXT NOT NULL,
  name TEXT NOT NULL,
  period TEXT NOT NULL,
  lim INTEGER NOT NULL
);
`

// Quota es un tope de páginas impresas por un usuario o un departamento en un
// periodo. Cuenta las páginas de los trabajos importados (CUPS / Windows), que
// no distinguen color de blanco y negro: para topes por color usa los límites
// por impresora (alert_rules).
type Quota struct {
	ID     int64  `json:"id"`
	Scope  string `json:"scope"` // "user" o "department"
	Name   string `json:"name"`
	Period string `json:"period"` // "day" o "month"
	Limit  int64  `json:"limit"`
}

func (s *Store) AddQuota(q Quota) (int64, error) {
	q.Name = strings.TrimSpace(q.Name)
	if q.Scope != "user" && q.Scope != "department" {
		return 0, errors.New("el alcance debe ser user o department")
	}
	if q.Name == "" || len([]rune(q.Name)) > 60 {
		return 0, errors.New("falta el nombre del usuario o departamento (máx. 60 caracteres)")
	}
	if q.Period != "day" && q.Period != "month" {
		return 0, errors.New("el periodo debe ser day o month")
	}
	if q.Limit < 1 || q.Limit > 1e9 {
		return 0, errors.New("el límite debe ser un número positivo")
	}
	res, err := s.db.Exec(`INSERT INTO quotas(scope,name,period,lim) VALUES(?,?,?,?)`, q.Scope, q.Name, q.Period, q.Limit)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) Quotas() ([]Quota, error) {
	rows, err := s.db.Query(`SELECT id,scope,name,period,lim FROM quotas ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Quota{}
	for rows.Next() {
		var q Quota
		if err := rows.Scan(&q.ID, &q.Scope, &q.Name, &q.Period, &q.Limit); err != nil {
			return nil, err
		}
		out = append(out, q)
	}
	return out, rows.Err()
}

func (s *Store) DeleteQuota(id int64) error {
	_, err := s.db.Exec(`DELETE FROM quotas WHERE id=?`, id)
	return err
}
