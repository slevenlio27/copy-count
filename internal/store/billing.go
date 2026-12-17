package store

import (
	"errors"
	"sort"
	"strconv"
	"strings"
)

const billingSchema = `
CREATE TABLE IF NOT EXISTS clients(
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL,
  tax_id TEXT NOT NULL DEFAULT '',
  address TEXT NOT NULL DEFAULT '',
  email TEXT NOT NULL DEFAULT '',
  notes TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS client_printers(
  client_id INTEGER NOT NULL REFERENCES clients(id) ON DELETE CASCADE,
  printer_id INTEGER NOT NULL REFERENCES printers(id) ON DELETE CASCADE,
  PRIMARY KEY(client_id, printer_id)
);
`

// Client es un cliente al que se le emiten recibos. Se le cobran las copias de
// las impresoras que tiene asignadas.
type Client struct {
	ID       int64   `json:"id"`
	Name     string  `json:"name"`
	TaxID    string  `json:"taxId"`
	Address  string  `json:"address"`
	Email    string  `json:"email"`
	Notes    string  `json:"notes"`
	Printers []int64 `json:"printers"`
}

func (c *Client) clean() error {
	c.Name, c.TaxID, c.Address = strings.TrimSpace(c.Name), strings.TrimSpace(c.TaxID), strings.TrimSpace(c.Address)
	c.Email, c.Notes = strings.TrimSpace(c.Email), strings.TrimSpace(c.Notes)
	if c.Name == "" {
		return errors.New("falta el nombre del cliente")
	}
	for _, f := range []struct {
		v string
		n int
	}{{c.Name, 100}, {c.TaxID, 40}, {c.Address, 200}, {c.Email, 100}, {c.Notes, 300}} {
		if len([]rune(f.v)) > f.n {
			return errors.New("un dato del cliente es demasiado largo")
		}
	}
	seen := map[int64]bool{}
	ps := []int64{}
	for _, id := range c.Printers {
		if !seen[id] {
			seen[id] = true
			ps = append(ps, id)
		}
	}
	sort.Slice(ps, func(i, j int) bool { return ps[i] < ps[j] })
	c.Printers = ps
	return nil
}

func (s *Store) setClientPrinters(id int64, ps []int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM client_printers WHERE client_id=?`, id); err != nil {
		return err
	}
	for _, p := range ps {
		if _, err := tx.Exec(`INSERT INTO client_printers(client_id,printer_id) VALUES(?,?)`, id, p); err != nil {
			return errors.New("impresora inexistente en la lista del cliente")
		}
	}
	return tx.Commit()
}

// AddClient crea un cliente y devuelve su id.
func (s *Store) AddClient(c Client) (int64, error) {
	if err := c.clean(); err != nil {
		return 0, err
	}
	r, err := s.db.Exec(`INSERT INTO clients(name,tax_id,address,email,notes) VALUES(?,?,?,?,?)`, c.Name, c.TaxID, c.Address, c.Email, c.Notes)
	if err != nil {
		return 0, err
	}
	id, _ := r.LastInsertId()
	if err := s.setClientPrinters(id, c.Printers); err != nil {
		s.DeleteClient(id)
		return 0, err
	}
	return id, nil
}

// UpdateClient reemplaza los datos y las impresoras de un cliente.
func (s *Store) UpdateClient(c Client) error {
	if err := c.clean(); err != nil {
		return err
	}
	r, err := s.db.Exec(`UPDATE clients SET name=?,tax_id=?,address=?,email=?,notes=? WHERE id=?`, c.Name, c.TaxID, c.Address, c.Email, c.Notes, c.ID)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return errors.New("cliente inexistente")
	}
	return s.setClientPrinters(c.ID, c.Printers)
}

// DeleteClient borra un cliente.
func (s *Store) DeleteClient(id int64) error {
	_, err := s.db.Exec(`DELETE FROM clients WHERE id=?`, id)
	return err
}

// Clients lista los clientes por nombre, con sus impresoras.
func (s *Store) Clients() ([]Client, error) {
	rows, err := s.db.Query(`SELECT id,name,tax_id,address,email,notes FROM clients ORDER BY name COLLATE NOCASE, id`)
	if err != nil {
		return nil, err
	}
	out := []Client{}
	idx := map[int64]int{}
	for rows.Next() {
		var c Client
		if err := rows.Scan(&c.ID, &c.Name, &c.TaxID, &c.Address, &c.Email, &c.Notes); err != nil {
			rows.Close()
			return nil, err
		}
		c.Printers = []int64{}
		idx[c.ID] = len(out)
		out = append(out, c)
	}
	rows.Close()
	pr, err := s.db.Query(`SELECT client_id,printer_id FROM client_printers ORDER BY printer_id`)
	if err != nil {
		return nil, err
	}
	defer pr.Close()
	for pr.Next() {
		var cid, pid int64
		if err := pr.Scan(&cid, &pid); err != nil {
			return nil, err
		}
		if i, ok := idx[cid]; ok {
			out[i].Printers = append(out[i].Printers, pid)
		}
	}
	return out, pr.Err()
}

// Client devuelve un cliente por id.
func (s *Store) Client(id int64) (Client, error) {
	cs, err := s.Clients()
	if err != nil {
		return Client{}, err
	}
	for _, c := range cs {
		if c.ID == id {
			return c, nil
		}
	}
	return Client{}, errors.New("cliente inexistente")
}

// Business son los datos del negocio que emite los recibos.
type Business struct {
	Name    string  `json:"name"`
	TaxID   string  `json:"taxId"`
	Address string  `json:"address"`
	Phone   string  `json:"phone"`
	Email   string  `json:"email"`
	Footer  string  `json:"footer"`  // nota al pie (condiciones de pago, gracias…)
	TaxRate float64 `json:"taxRate"` // impuesto en %, 0 = sin impuesto
	Prefix  string  `json:"prefix"`  // prefijo del número de recibo
}

var bizKeys = []string{"name", "tax_id", "address", "phone", "email", "footer", "tax_rate", "prefix"}

// Business devuelve los datos del negocio (prefijo por omisión "R").
func (s *Store) Business() (Business, error) {
	b := Business{Prefix: "R"}
	rows, err := s.db.Query(`SELECT key,value FROM settings WHERE key LIKE 'biz\_%' ESCAPE '\'`)
	if err != nil {
		return b, err
	}
	defer rows.Close()
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return b, err
		}
		switch strings.TrimPrefix(k, "biz_") {
		case "name":
			b.Name = v
		case "tax_id":
			b.TaxID = v
		case "address":
			b.Address = v
		case "phone":
			b.Phone = v
		case "email":
			b.Email = v
		case "footer":
			b.Footer = v
		case "tax_rate":
			b.TaxRate, _ = strconv.ParseFloat(v, 64)
		case "prefix":
			b.Prefix = v
		}
	}
	return b, rows.Err()
}

// SetBusiness guarda los datos del negocio.
func (s *Store) SetBusiness(b Business) error {
	b.Name, b.TaxID, b.Address = strings.TrimSpace(b.Name), strings.TrimSpace(b.TaxID), strings.TrimSpace(b.Address)
	b.Phone, b.Email, b.Footer = strings.TrimSpace(b.Phone), strings.TrimSpace(b.Email), strings.TrimSpace(b.Footer)
	b.Prefix = strings.TrimSpace(b.Prefix)
	if b.TaxRate < 0 || b.TaxRate > 100 {
		return errors.New("el impuesto debe estar entre 0 y 100 %")
	}
	if n := len([]rune(b.Prefix)); n < 1 || n > 8 || strings.ContainsAny(b.Prefix, `/\ "`) {
		return errors.New("el prefijo debe tener de 1 a 8 caracteres, sin espacios ni barras")
	}
	for _, f := range []struct {
		v string
		n int
	}{{b.Name, 100}, {b.TaxID, 40}, {b.Address, 200}, {b.Phone, 40}, {b.Email, 100}, {b.Footer, 300}} {
		if len([]rune(f.v)) > f.n {
			return errors.New("un dato del negocio es demasiado largo")
		}
	}
	vals := map[string]string{"name": b.Name, "tax_id": b.TaxID, "address": b.Address, "phone": b.Phone,
		"email": b.Email, "footer": b.Footer, "tax_rate": strconv.FormatFloat(b.TaxRate, 'f', -1, 64), "prefix": b.Prefix}
	for _, k := range bizKeys {
		if err := s.SetSetting("biz_"+k, vals[k]); err != nil {
			return err
		}
	}
	return nil
}
