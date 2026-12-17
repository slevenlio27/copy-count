// Package store guarda impresoras y lecturas de contadores en SQLite.
package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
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
	// Precio por copia de esta impresora; nil = usa el precio global.
	CostColor *float64 `json:"costColor"`
	CostMono  *float64 `json:"costMono"`
}

// Settings son los ajustes globales de la aplicación.
type Settings struct {
	Currency  string  `json:"currency"`  // símbolo, p. ej. "$"
	CostColor float64 `json:"costColor"` // precio por copia a color
	CostMono  float64 `json:"costMono"`  // precio por copia en blanco y negro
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
CREATE TABLE IF NOT EXISTS alert_rules(
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  printer_id INTEGER NOT NULL DEFAULT 0,
  metric TEXT NOT NULL,
  period TEXT NOT NULL,
  lim INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS supplies(
  printer_id INTEGER NOT NULL REFERENCES printers(id) ON DELETE CASCADE,
  idx INTEGER NOT NULL,
  name TEXT NOT NULL,
  color TEXT NOT NULL DEFAULT '',
  waste INTEGER NOT NULL DEFAULT 0,
  percent INTEGER,
  state TEXT NOT NULL,
  updated_at INTEGER NOT NULL,
  PRIMARY KEY(printer_id, idx)
);
CREATE TABLE IF NOT EXISTS settings(key TEXT PRIMARY KEY, value TEXT NOT NULL);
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
	if err := preUpgradeBackup(db, path); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec(schema + jobsSchema + usersSchema + quotasSchema + billingSchema); err != nil {
		db.Close()
		return nil, err
	}
	if path == ":memory:" {
		db.Exec("PRAGMA foreign_keys=ON")
	}
	for _, c := range []string{"cost_color", "cost_mono"} {
		if err := addColumn(db, "printers", c, "REAL"); err != nil {
			db.Close()
			return nil, err
		}
	}
	if _, err := db.Exec(fmt.Sprintf("PRAGMA user_version=%d", schemaVersion)); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db}, nil
}

// addColumn agrega una columna si la tabla (de una versión anterior) no la tiene.
func addColumn(db *sql.DB, table, col, typ string) error {
	rows, err := db.Query("PRAGMA table_info(" + table + ")")
	if err != nil {
		return err
	}
	found := false
	for rows.Next() {
		var cid, notnull, pk int
		var name, ctype string
		var dflt any
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			rows.Close()
			return err
		}
		found = found || name == col
	}
	rows.Close()
	if found {
		return nil
	}
	_, err = db.Exec("ALTER TABLE " + table + " ADD COLUMN " + col + " " + typ)
	return err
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
	if _, err := s.db.Exec(`DELETE FROM alert_rules WHERE printer_id=?`, id); err != nil {
		return err
	}
	_, err := s.db.Exec(`DELETE FROM printers WHERE id=?`, id)
	return err
}

// AlertRule es un límite de copias: aviso cuando una impresora (o cada una, si
// PrinterID es 0) llega al límite de páginas en el periodo.
type AlertRule struct {
	ID        int64  `json:"id"`
	PrinterID int64  `json:"printerId"` // 0 = cada impresora
	Metric    string `json:"metric"`    // "total", "color" o "mono"
	Period    string `json:"period"`    // "day" o "month"
	Limit     int64  `json:"limit"`
}

func (s *Store) AddAlertRule(r AlertRule) (int64, error) {
	if r.Metric != "total" && r.Metric != "color" && r.Metric != "mono" {
		return 0, errors.New("la medida debe ser total, color o mono")
	}
	if r.Period != "day" && r.Period != "month" {
		return 0, errors.New("el periodo debe ser day o month")
	}
	if r.Limit < 1 || r.Limit > 1e9 {
		return 0, errors.New("el límite debe ser un número positivo")
	}
	if r.PrinterID != 0 {
		if _, err := s.Printer(r.PrinterID); err != nil {
			return 0, errors.New("impresora no encontrada")
		}
	}
	res, err := s.db.Exec(`INSERT INTO alert_rules(printer_id,metric,period,lim) VALUES(?,?,?,?)`, r.PrinterID, r.Metric, r.Period, r.Limit)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) AlertRules() ([]AlertRule, error) {
	rows, err := s.db.Query(`SELECT id,printer_id,metric,period,lim FROM alert_rules ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AlertRule{}
	for rows.Next() {
		var r AlertRule
		if err := rows.Scan(&r.ID, &r.PrinterID, &r.Metric, &r.Period, &r.Limit); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) DeleteAlertRule(id int64) error {
	_, err := s.db.Exec(`DELETE FROM alert_rules WHERE id=?`, id)
	return err
}

const printerCols = `p.id,p.name,p.mode,p.host,p.community,p.profile,p.oid_total,p.oid_color,p.oid_mono,p.last_poll_at,p.last_error,p.created_at,
 r.total,r.color,r.mono,COALESCE(r.ts,0),p.cost_color,p.cost_mono`

const printerFrom = ` FROM printers p LEFT JOIN readings r ON r.id=(SELECT id FROM readings WHERE printer_id=p.id ORDER BY ts DESC,id DESC LIMIT 1) `

func scanPrinter(sc interface{ Scan(...any) error }) (Printer, error) {
	var p Printer
	err := sc.Scan(&p.ID, &p.Name, &p.Mode, &p.Host, &p.Community, &p.Profile, &p.OIDTotal, &p.OIDColor, &p.OIDMono,
		&p.LastPollAt, &p.LastError, &p.CreatedAt, &p.LastTotal, &p.LastColor, &p.LastMono, &p.LastReadAt, &p.CostColor, &p.CostMono)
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

func validPrice(v *float64) error {
	if v != nil && (*v < 0 || *v > 1e6 || *v != *v) {
		return errors.New("el precio debe estar entre 0 y 1.000.000")
	}
	return nil
}

// SetPrinterCosts fija el precio por copia de una impresora (nil = usar el global).
func (s *Store) SetPrinterCosts(id int64, color, mono *float64) error {
	if err := validPrice(color); err != nil {
		return err
	}
	if err := validPrice(mono); err != nil {
		return err
	}
	r, err := s.db.Exec(`UPDATE printers SET cost_color=?, cost_mono=? WHERE id=?`, color, mono, id)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// Settings devuelve los ajustes globales (con valores por defecto).
func (s *Store) Settings() (Settings, error) {
	out := Settings{Currency: "$"}
	rows, err := s.db.Query(`SELECT key,value FROM settings`)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return out, err
		}
		switch k {
		case "currency":
			out.Currency = v
		case "cost_color":
			out.CostColor, _ = strconv.ParseFloat(v, 64)
		case "cost_mono":
			out.CostMono, _ = strconv.ParseFloat(v, 64)
		}
	}
	return out, rows.Err()
}

// SetSettings guarda los ajustes globales.
func (s *Store) SetSettings(in Settings) error {
	in.Currency = strings.TrimSpace(in.Currency)
	if in.Currency == "" || len([]rune(in.Currency)) > 8 {
		return errors.New("la moneda debe tener de 1 a 8 caracteres")
	}
	if err := validPrice(&in.CostColor); err != nil {
		return err
	}
	if err := validPrice(&in.CostMono); err != nil {
		return err
	}
	for k, v := range map[string]string{"currency": in.Currency,
		"cost_color": strconv.FormatFloat(in.CostColor, 'f', -1, 64), "cost_mono": strconv.FormatFloat(in.CostMono, 'f', -1, 64)} {
		if _, err := s.db.Exec(`INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, k, v); err != nil {
			return err
		}
	}
	return nil
}

// Supply es el último estado conocido de un consumible de una impresora.
type Supply struct {
	PrinterID int64  `json:"printerId"`
	Name      string `json:"name"`
	Color     string `json:"color"`
	Waste     bool   `json:"waste"`   // recipiente de residuos: el porcentaje indica cuánto se llenó
	Percent   *int   `json:"percent"` // nil = la impresora no informa la cantidad
	State     string `json:"state"`   // "level", "ok" o "unknown"
	UpdatedAt int64  `json:"updatedAt"`
}

// ReplaceSupplies sustituye los consumibles guardados de una impresora.
func (s *Store) ReplaceSupplies(printerID int64, list []Supply) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM supplies WHERE printer_id=?`, printerID); err != nil {
		return err
	}
	now := time.Now().Unix()
	for i, x := range list {
		if _, err := tx.Exec(`INSERT INTO supplies(printer_id,idx,name,color,waste,percent,state,updated_at) VALUES(?,?,?,?,?,?,?,?)`,
			printerID, i+1, x.Name, x.Color, x.Waste, x.Percent, x.State, now); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Supplies devuelve los consumibles de todas las impresoras (por impresora y orden de lectura).
func (s *Store) Supplies() ([]Supply, error) {
	rows, err := s.db.Query(`SELECT printer_id,name,color,waste,percent,state,updated_at FROM supplies ORDER BY printer_id, idx`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Supply{}
	for rows.Next() {
		var x Supply
		if err := rows.Scan(&x.PrinterID, &x.Name, &x.Color, &x.Waste, &x.Percent, &x.State, &x.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// Setting lee un ajuste suelto ("" si no existe).
func (s *Store) Setting(key string) (string, error) {
	var v string
	err := s.db.QueryRow(`SELECT value FROM settings WHERE key=?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

// SetSetting guarda un ajuste suelto.
func (s *Store) SetSetting(key, value string) error {
	_, err := s.db.Exec(`INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, value)
	return err
}

// SetProfile cambia el perfil de contadores de una impresora.
func (s *Store) SetProfile(id int64, profile string) error {
	_, err := s.db.Exec(`UPDATE printers SET profile=? WHERE id=?`, profile, id)
	return err
}
