package web

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/slevenlio27/copy-count/internal/auth"
	"github.com/slevenlio27/copy-count/internal/store"
)

const (
	cookieName      = "cc_session"
	sessionShort    = 12 * time.Hour
	sessionRemember = 30 * 24 * time.Hour
	settingNoAuth   = "auth_disabled"
)

type ctxKey struct{}

// currentUser es el usuario de la petición (nil si el panel está sin contraseña).
func currentUser(r *http.Request) *store.User {
	u, _ := r.Context().Value(ctxKey{}).(*store.User)
	return u
}

var setupMu sync.Mutex

func (s *Server) lim() *auth.Limiter {
	s.limOnce.Do(func() { s.limiter = &auth.Limiter{Max: 5, Window: 5 * time.Minute, Now: s.Now} })
	return s.limiter
}

// openMode: sin usuarios y con la contraseña desactivada de forma explícita; solo
// vale si el panel escucha únicamente en este equipo.
func (s *Server) openMode(nUsers int) bool {
	if nUsers > 0 || !s.Loopback {
		return false
	}
	v, _ := s.St.Setting(settingNoAuth)
	return v == "1"
}

func hostOnly(h string) string {
	if hh, _, err := net.SplitHostPort(h); err == nil {
		return hh
	}
	return strings.Trim(h, "[]")
}

// guard protege el panel: valida el Host (contra DNS rebinding) y el Origin de
// las escrituras, y exige sesión en la API cuando hay usuarios.
func (s *Server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.Loopback {
			switch hostOnly(r.Host) {
			case "localhost", "127.0.0.1", "::1":
			default:
				fail(w, 403, "dirección no permitida")
				return
			}
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if o := r.Header.Get("Origin"); o != "" {
				if u, err := url.Parse(o); err != nil || u.Host != r.Host {
					fail(w, 403, "origen no permitido")
					return
				}
			}
		}
		p := r.URL.Path
		if !strings.HasPrefix(p, "/api/") || p == "/api/session" || p == "/api/login" || p == "/api/setup" || p == "/api/logout" {
			next.ServeHTTP(w, r)
			return
		}
		n, err := s.St.CountUsers()
		if err != nil {
			fail(w, 500, err.Error())
			return
		}
		if n == 0 {
			if s.openMode(0) {
				next.ServeHTTP(w, r)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(401)
			json.NewEncoder(w).Encode(map[string]any{"error": "primero crea el administrador", "setup": true})
			return
		}
		u, ok := s.sessionUser(r)
		if !ok {
			fail(w, 401, "inicia sesión")
			return
		}
		if u.Role != "admin" && (r.Method != http.MethodGet || strings.HasPrefix(p, "/api/users") || p == "/api/notifications" || p == "/api/backup") {
			fail(w, 403, "tu cuenta es de solo consulta")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, &u)))
	})
}

func (s *Server) sessionUser(r *http.Request) (store.User, bool) {
	c, err := r.Cookie(cookieName)
	if err != nil || c.Value == "" {
		return store.User{}, false
	}
	u, err := s.St.SessionUser(auth.HashToken(c.Value), s.now().Unix())
	return u, err == nil
}

func isHTTPS(r *http.Request) bool {
	return r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"
}

func (s *Server) startSession(w http.ResponseWriter, r *http.Request, u store.User, remember bool) error {
	token, hash, err := auth.NewToken()
	if err != nil {
		return err
	}
	ttl := sessionShort
	if remember {
		ttl = sessionRemember
	}
	if err := s.St.CreateSession(u.ID, hash, s.now().Add(ttl).Unix()); err != nil {
		return err
	}
	c := &http.Cookie{Name: cookieName, Value: token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: isHTTPS(r)}
	if remember {
		c.MaxAge = int(ttl.Seconds())
	}
	http.SetCookie(w, c)
	return nil
}

func clientIP(r *http.Request) string {
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return h
}

func (s *Server) session(w http.ResponseWriter, r *http.Request) {
	n, err := s.St.CountUsers()
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	out := map[string]any{"setup": false, "authDisabled": false, "authenticated": false, "canDisableAuth": s.Loopback, "users": n}
	switch {
	case n == 0 && s.openMode(0):
		out["authDisabled"], out["authenticated"] = true, true
		out["user"] = map[string]string{"username": "", "role": "admin"}
	case n == 0:
		out["setup"] = true
	default:
		if u, ok := s.sessionUser(r); ok {
			out["authenticated"] = true
			out["user"] = map[string]string{"username": u.Username, "role": u.Role}
		}
	}
	ok(w, out)
}

type creds struct {
	Username    string `json:"username"`
	Password    string `json:"password"`
	Remember    bool   `json:"remember"`
	DisableAuth bool   `json:"disableAuth"`
}

func (s *Server) setup(w http.ResponseWriter, r *http.Request) {
	var in creds
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in); err != nil {
		fail(w, 400, "JSON inválido")
		return
	}
	setupMu.Lock()
	defer setupMu.Unlock()
	if n, _ := s.St.CountUsers(); n > 0 {
		fail(w, 409, "ya hay un administrador")
		return
	}
	if in.DisableAuth {
		if !s.Loopback {
			fail(w, 400, "solo se puede quitar la contraseña cuando el panel escucha únicamente en este equipo")
			return
		}
		if err := s.St.SetSetting(settingNoAuth, "1"); err != nil {
			fail(w, 500, err.Error())
			return
		}
		s.session(w, r)
		return
	}
	in.Username = strings.TrimSpace(in.Username)
	if err := auth.ValidateUsername(in.Username); err != nil {
		fail(w, 400, err.Error())
		return
	}
	if err := auth.ValidatePassword(in.Username, in.Password); err != nil {
		fail(w, 400, err.Error())
		return
	}
	hash, err := auth.HashPassword(in.Password)
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	id, err := s.St.AddUser(in.Username, hash, "admin")
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	s.St.SetSetting(settingNoAuth, "0")
	u, _ := s.St.UserByID(id)
	if err := s.startSession(w, r, u, in.Remember); err != nil {
		fail(w, 500, err.Error())
		return
	}
	s.session(w, r)
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var in creds
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in); err != nil {
		fail(w, 400, "JSON inválido")
		return
	}
	userKey, ipKey := "u:"+strings.ToLower(in.Username), "ip:"+clientIP(r)
	l := s.lim()
	for _, k := range []string{userKey, ipKey} {
		if blocked, wait := l.Blocked(k); blocked {
			w.Header().Set("Retry-After", itoa(int(wait.Seconds())+1))
			fail(w, 429, "demasiados intentos fallidos; espera unos minutos")
			return
		}
	}
	u, err := s.St.UserByName(strings.TrimSpace(in.Username))
	good := false
	if err == nil {
		good = auth.CheckPassword(in.Password, u.PassHash)
	} else {
		auth.DummyCheck(in.Password)
	}
	if !good {
		l.Fail(userKey)
		l.Fail(ipKey)
		fail(w, 401, "usuario o contraseña incorrectos")
		return
	}
	l.Reset(userKey)
	l.Reset(ipKey)
	if err := s.startSession(w, r, u, in.Remember); err != nil {
		fail(w, 500, err.Error())
		return
	}
	s.session(w, r)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(cookieName); err == nil {
		s.St.DeleteSession(auth.HashToken(c.Value))
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteStrictMode})
	ok(w, map[string]bool{"ok": true})
}

func (s *Server) listUsers(w http.ResponseWriter, r *http.Request) {
	us, err := s.St.Users()
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	ok(w, us)
}

func (s *Server) addUser(w http.ResponseWriter, r *http.Request) {
	var in struct{ Username, Password, Role string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in); err != nil {
		fail(w, 400, "JSON inválido")
		return
	}
	in.Username = strings.TrimSpace(in.Username)
	if err := auth.ValidateUsername(in.Username); err != nil {
		fail(w, 400, err.Error())
		return
	}
	if err := auth.ValidatePassword(in.Username, in.Password); err != nil {
		fail(w, 400, err.Error())
		return
	}
	hash, err := auth.HashPassword(in.Password)
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	if _, err := s.St.AddUser(in.Username, hash, in.Role); err != nil {
		fail(w, 400, err.Error())
		return
	}
	s.listUsers(w, r)
}

func (s *Server) deleteUser(w http.ResponseWriter, r *http.Request) {
	id, good := pathID(r)
	if !good {
		fail(w, 400, "id inválido")
		return
	}
	if me := currentUser(r); me != nil && me.ID == id {
		fail(w, 400, "no puedes borrar tu propia cuenta")
		return
	}
	switch err := s.St.DeleteUser(id); {
	case errors.Is(err, sql.ErrNoRows):
		fail(w, 404, "usuario no encontrado")
	case err != nil:
		fail(w, 400, err.Error())
	default:
		s.listUsers(w, r)
	}
}

// resetPassword: un administrador fija la contraseña de otro usuario.
func (s *Server) resetPassword(w http.ResponseWriter, r *http.Request) {
	id, good := pathID(r)
	if !good {
		fail(w, 400, "id inválido")
		return
	}
	var in struct{ Password string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in); err != nil {
		fail(w, 400, "JSON inválido")
		return
	}
	u, err := s.St.UserByID(id)
	if err != nil {
		fail(w, 404, "usuario no encontrado")
		return
	}
	if err := auth.ValidatePassword(u.Username, in.Password); err != nil {
		fail(w, 400, err.Error())
		return
	}
	hash, _ := auth.HashPassword(in.Password)
	keep := ""
	if me := currentUser(r); me != nil && me.ID == id {
		if c, err := r.Cookie(cookieName); err == nil {
			keep = auth.HashToken(c.Value)
		}
	}
	if err := s.St.SetPassword(id, hash, keep); err != nil {
		fail(w, 500, err.Error())
		return
	}
	ok(w, map[string]bool{"ok": true})
}

// changeMyPassword: cualquier usuario cambia la suya con la contraseña actual.
func (s *Server) changeMyPassword(w http.ResponseWriter, r *http.Request) {
	me := currentUser(r)
	if me == nil {
		fail(w, 400, "el panel no tiene contraseña")
		return
	}
	var in struct{ Current, Password string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in); err != nil {
		fail(w, 400, "JSON inválido")
		return
	}
	if !auth.CheckPassword(in.Current, me.PassHash) {
		fail(w, 400, "la contraseña actual no es correcta")
		return
	}
	if err := auth.ValidatePassword(me.Username, in.Password); err != nil {
		fail(w, 400, err.Error())
		return
	}
	hash, _ := auth.HashPassword(in.Password)
	keep := ""
	if c, err := r.Cookie(cookieName); err == nil {
		keep = auth.HashToken(c.Value)
	}
	if err := s.St.SetPassword(me.ID, hash, keep); err != nil {
		fail(w, 500, err.Error())
		return
	}
	ok(w, map[string]bool{"ok": true})
}
