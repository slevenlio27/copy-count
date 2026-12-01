// Package store guarda impresoras y lecturas de contadores en SQLite.
package store

import (
	"database/sql"
	"errors"
	"time"

	_ "modernc.org/sqlite"
)

// Printer es una impresora registrada.
type Printer struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Mode       string `json:"mode"` // "snmp" o "manual"
	Host       string `json:"host"` // host o host:puerto (solo SNMP)
	Community  string `json:"community"`
	Profile    string `json:"profile"` // "generic" o "custom"
	OIDTotal   string `json:"oidTotal"`
	OIDColor   string `json:"oidColor"`
	OIDMono    string `json:"oidMono"`
	LastPollAt int64  `json:"lastPollAt"`
	LastError  string `json:"lastError"`
	CreatedAt  int64  `json:"createdAt"`
	LastTotal  *int64 `json:"lastTotal"`
	LastColor  *int64 `json:"lastColor"`
	LastMono   *int64 `json:"lastMono"`
	LastReadAt int64  `json:"lastReadAt"`
}

// Reading es una lectura de los contadores acumulados de una impresora.
type Reading struct {
	ID        int64  `json:"id"`
	PrinterID int64  `json:"printerId"`
	TS        int64  `json:"ts"` // unix segundos
	Total     *int64 `json:"total"`
	Color     *int64 `json:"color"`
	Mono      *int64 `json:"mono"`
	Source    string `json:"source"` // "snmp" o "manual"
}

type Store struct{ db *sql.DB }

const schema = `
CREATE TABLE IF NOT EXISTS printers(
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL,
  mode TEXT NOT NULL DEFAULT 'snmp',
  host TEXT NOT NULL DEFAULT '',
  community TEXT NOT NULL DEFAULT 'public',
  profile TEXT NOT NULL DEFAULT 'generic',
  oid_total TEXT NOT NULL DEFAULT '',
  oid_color TEXT NOT NULL DEFAULT '',
  oid_mono TEXT NOT NULL DEFAULT '',
  last_poll_at INTEGER NOT NULL DEFAULT 0,
  last_error TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS readings(
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  printer_id INTEGER NOT NULL REFERENCES printers(id) ON DELETE CASCADE,
  ts INTEGER NOT NULL,
  total INTEGER, color INTEGER, mono INTEGER,
  source TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_readings_printer_ts ON readings(printer_id, ts);
`

// Open abre (o crea) la base de datos en path. Usa ":memory:" en pruebas.
func Open(path string) (*Store, error) {
	dsn := path
	if path != ":memory:" {
		dsn = "file:" + path + "?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, err
	}
	if path == ":memory:" {
		db.Exec("PRAGMA foreign_keys=ON")
	}
	return &Store{db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) AddPrinter(p Printer) (int64, error) {
	if p.Name == "" {
		return 0, errors.New("el nombre es obligatorio")
	}
	if p.Mode == "" {
		p.Mode = "snmp"
	}
	if p.Mode != "snmp" && p.Mode != "manual" {
		return 0, errors.New("modo inválido")
	}
	if p.Mode == "snmp" && p.Host == "" {
		return 0, errors.New("la dirección de la impresora es obligatoria en modo SNMP")
	}
	if p.Community == "" {
		p.Community = "public"
	}
	if p.Profile == "" {
		p.Profile = "generic"
	}
	r, err := s.db.Exec(`INSERT INTO printers(name,mode,host,community,profile,oid_total,oid_color,oid_mono,created_at)
		VALUES(?,?,?,?,?,?,?,?,?)`, p.Name, p.Mode, p.Host, p.Community, p.Profile, p.OIDTotal, p.OIDColor, p.OIDMono, time.Now().Unix())
	if err != nil {
		return 0, err
	}
	return r.LastInsertId()
}

func (s *Store) DeletePrinter(id int64) error {
	_, err := s.db.Exec(`DELETE FROM printers WHERE id=?`, id)
	return err
}

const printerCols = `p.id,p.name,p.mode,p.host,p.community,p.profile,p.oid_total,p.oid_color,p.oid_mono,p.last_poll_at,p.last_error,p.created_at,
 r.total,r.color,r.mono,COALESCE(r.ts,0)`

const printerFrom = ` FROM printers p LEFT JOIN readings r ON r.id=(SELECT id FROM readings WHERE printer_id=p.id ORDER BY ts DESC,id DESC LIMIT 1) `

func scanPrinter(sc interface{ Scan(...any) error }) (Printer, error) {
	var p Printer
	err := sc.Scan(&p.ID, &p.Name, &p.Mode, &p.Host, &p.Community, &p.Profile, &p.OIDTotal, &p.OIDColor, &p.OIDMono,
		&p.LastPollAt, &p.LastError, &p.CreatedAt, &p.LastTotal, &p.LastColor, &p.LastMono, &p.LastReadAt)
	return p, err
}

func (s *Store) Printers() ([]Printer, error) {
	rows, err := s.db.Query(`SELECT ` + printerCols + printerFrom + ` ORDER BY p.name COLLATE NOCASE, p.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Printer{}
	for rows.Next() {
		p, err := scanPrinter(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) Printer(id int64) (Printer, error) {
	return scanPrinter(s.db.QueryRow(`SELECT `+printerCols+printerFrom+` WHERE p.id=?`, id))
}

// AddReading guarda una lectura. Si ts es 0 usa la hora actual.
func (s *Store) AddReading(r Reading) error {
	if r.Total == nil && r.Color == nil && r.Mono == nil {
		return errors.New("la lectura no contiene contadores")
	}
	if r.TS == 0 {
		r.TS = time.Now().Unix()
	}
	_, err := s.db.Exec(`INSERT INTO readings(printer_id,ts,total,color,mono,source) VALUES(?,?,?,?,?,?)`,
		r.PrinterID, r.TS, r.Total, r.Color, r.Mono, r.Source)
	return err
}

// Readings devuelve las lecturas de una impresora (id=0: todas) en orden cronológico.
func (s *Store) Readings(printerID int64, from, to int64) ([]Reading, error) {
	q := `SELECT id,printer_id,ts,total,color,mono,source FROM readings WHERE ts>=? AND ts<?`
	args := []any{from, to}
	if printerID != 0 {
		q += ` AND printer_id=?`
		args = append(args, printerID)
	}
	q += ` ORDER BY printer_id, ts, id`
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Reading{}
	for rows.Next() {
		var r Reading
		if err := rows.Scan(&r.ID, &r.PrinterID, &r.TS, &r.Total, &r.Color, &r.Mono, &r.Source); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// LastReadingBefore devuelve la última lectura de la impresora anterior a ts.
func (s *Store) LastReadingBefore(printerID, ts int64) (*Reading, error) {
	var r Reading
	err := s.db.QueryRow(`SELECT id,printer_id,ts,total,color,mono,source FROM readings
		WHERE printer_id=? AND ts<? ORDER BY ts DESC,id DESC LIMIT 1`, printerID, ts).
		Scan(&r.ID, &r.PrinterID, &r.TS, &r.Total, &r.Color, &r.Mono, &r.Source)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &r, nil
}

// SetPollResult registra el resultado del último intento de lectura SNMP.
func (s *Store) SetPollResult(id int64, errMsg string) error {
	_, err := s.db.Exec(`UPDATE printers SET last_poll_at=?, last_error=? WHERE id=?`, time.Now().Unix(), errMsg, id)
	return err
}

// SetProfile cambia el perfil de contadores de una impresora.
func (s *Store) SetProfile(id int64, profile string) error {
	_, err := s.db.Exec(`UPDATE printers SET profile=? WHERE id=?`, profile, id)
	return err
}
