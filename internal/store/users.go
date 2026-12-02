package store

import (
	"database/sql"
	"errors"
	"strings"
	"time"
)

const usersSchema = `
CREATE TABLE IF NOT EXISTS users(
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  username TEXT NOT NULL UNIQUE COLLATE NOCASE,
  pass_hash TEXT NOT NULL,
  role TEXT NOT NULL,
  created_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS sessions(
  token_hash TEXT PRIMARY KEY,
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  created_at INTEGER NOT NULL,
  expires_at INTEGER NOT NULL
);
`

// User es una cuenta del panel. Roles: "admin" (todo) y "viewer" (solo consulta).
type User struct {
	ID        int64  `json:"id"`
	Username  string `json:"username"`
	Role      string `json:"role"`
	CreatedAt int64  `json:"createdAt"`
	PassHash  string `json:"-"`
}

var (
	ErrUserExists = errors.New("ya existe un usuario con ese nombre")
	ErrLastAdmin  = errors.New("debe quedar al menos un administrador")
)

func (s *Store) CountUsers() (n int, err error) {
	err = s.db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&n)
	return
}

func (s *Store) AddUser(username, hash, role string) (int64, error) {
	if role != "admin" && role != "viewer" {
		return 0, errors.New("rol inválido (admin o viewer)")
	}
	r, err := s.db.Exec(`INSERT INTO users(username,pass_hash,role,created_at) VALUES(?,?,?,?)`, strings.TrimSpace(username), hash, role, time.Now().Unix())
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return 0, ErrUserExists
		}
		return 0, err
	}
	return r.LastInsertId()
}

func scanUser(sc interface{ Scan(...any) error }) (User, error) {
	var u User
	err := sc.Scan(&u.ID, &u.Username, &u.PassHash, &u.Role, &u.CreatedAt)
	return u, err
}

// UserByName busca por nombre (sin distinguir mayúsculas). sql.ErrNoRows si no existe.
func (s *Store) UserByName(name string) (User, error) {
	return scanUser(s.db.QueryRow(`SELECT id,username,pass_hash,role,created_at FROM users WHERE username=?`, name))
}

func (s *Store) UserByID(id int64) (User, error) {
	return scanUser(s.db.QueryRow(`SELECT id,username,pass_hash,role,created_at FROM users WHERE id=?`, id))
}

func (s *Store) Users() ([]User, error) {
	rows, err := s.db.Query(`SELECT id,username,pass_hash,role,created_at FROM users ORDER BY username COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []User{}
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// DeleteUser borra un usuario y sus sesiones; no deja el sistema sin administradores.
func (s *Store) DeleteUser(id int64) error {
	u, err := s.UserByID(id)
	if err != nil {
		return err
	}
	if u.Role == "admin" {
		var n int
		if err := s.db.QueryRow(`SELECT COUNT(*) FROM users WHERE role='admin'`).Scan(&n); err != nil {
			return err
		}
		if n <= 1 {
			return ErrLastAdmin
		}
	}
	_, err = s.db.Exec(`DELETE FROM users WHERE id=?`, id)
	return err
}

// SetPassword cambia la contraseña y cierra todas las sesiones del usuario salvo keepToken.
func (s *Store) SetPassword(id int64, hash, keepTokenHash string) error {
	r, err := s.db.Exec(`UPDATE users SET pass_hash=? WHERE id=?`, hash, id)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	_, err = s.db.Exec(`DELETE FROM sessions WHERE user_id=? AND token_hash<>?`, id, keepTokenHash)
	return err
}

// CreateSession guarda la huella de un token con su vencimiento (unix) y limpia las vencidas.
func (s *Store) CreateSession(userID int64, tokenHash string, expires int64) error {
	s.db.Exec(`DELETE FROM sessions WHERE expires_at<?`, time.Now().Unix())
	_, err := s.db.Exec(`INSERT INTO sessions(token_hash,user_id,created_at,expires_at) VALUES(?,?,?,?)`, tokenHash, userID, time.Now().Unix(), expires)
	return err
}

// SessionUser devuelve el usuario dueño de una sesión vigente.
func (s *Store) SessionUser(tokenHash string, now int64) (User, error) {
	return scanUser(s.db.QueryRow(`SELECT u.id,u.username,u.pass_hash,u.role,u.created_at FROM sessions s JOIN users u ON u.id=s.user_id WHERE s.token_hash=? AND s.expires_at>?`, tokenHash, now))
}

func (s *Store) DeleteSession(tokenHash string) error {
	_, err := s.db.Exec(`DELETE FROM sessions WHERE token_hash=?`, tokenHash)
	return err
}
