package web

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/slevenlio27/copy-count/internal/store"
)

type client struct {
	t      *testing.T
	h      http.Handler
	cookie *http.Cookie
	host   string
}

func newClient(t *testing.T, loopback bool) (*client, *store.Store) {
	st, _ := store.Open(":memory:")
	t.Cleanup(func() { st.Close() })
	host := "192.168.1.5:8080"
	if loopback {
		host = "127.0.0.1:8080"
	}
	return &client{t: t, h: (&Server{St: st, Auth: true, Loopback: loopback}).Handler(), host: host}, st
}

func (c *client) do(method, url string, body any, hdr ...string) *httptest.ResponseRecorder {
	var rd *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, "http://"+c.host+url, rd)
	req.Host = c.host
	req.RemoteAddr = "10.0.0.7:5555"
	req.Header.Set("Content-Type", "application/json")
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	if c.cookie != nil {
		req.AddCookie(c.cookie)
	}
	w := httptest.NewRecorder()
	c.h.ServeHTTP(w, req)
	for _, ck := range w.Result().Cookies() {
		if ck.Name == cookieName {
			if ck.MaxAge < 0 || ck.Value == "" {
				c.cookie = nil
			} else {
				c.cookie = ck
			}
		}
	}
	return w
}

func TestFirstRunSetupLoginAndRoles(t *testing.T) {
	c, _ := newClient(t, false)
	// Sin usuarios: la API pide crear el administrador.
	if w := c.do("GET", "/api/printers", nil); w.Code != 401 || !strings.Contains(w.Body.String(), `"setup":true`) {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if w := c.do("GET", "/api/session", nil); !strings.Contains(w.Body.String(), `"setup":true`) {
		t.Fatalf("%s", w.Body)
	}
	if w := c.do("GET", "/", nil); w.Code != 200 {
		t.Fatalf("la página debe ser pública: %d", w.Code)
	}
	// No se puede quitar la contraseña si el panel escucha en la red.
	if w := c.do("POST", "/api/setup", map[string]any{"disableAuth": true}); w.Code != 400 {
		t.Fatalf("disableAuth fuera de loopback: %d", w.Code)
	}
	if w := c.do("POST", "/api/setup", map[string]any{"username": "admin", "password": "corta"}); w.Code != 400 {
		t.Fatalf("contraseña corta: %d", w.Code)
	}
	w := c.do("POST", "/api/setup", map[string]any{"username": "admin", "password": "clave-segura-1"})
	if w.Code != 200 || c.cookie == nil || !c.cookie.HttpOnly || c.cookie.SameSite != http.SameSiteStrictMode {
		t.Fatalf("setup: %d %s %+v", w.Code, w.Body, c.cookie)
	}
	if w := c.do("POST", "/api/setup", map[string]any{"username": "otro", "password": "clave-segura-2"}); w.Code != 409 {
		t.Fatalf("segundo setup: %d", w.Code)
	}
	if w := c.do("GET", "/api/printers", nil); w.Code != 200 {
		t.Fatalf("con sesión: %d", w.Code)
	}
	// Usuario de solo consulta.
	if w := c.do("POST", "/api/users", map[string]any{"username": "vera", "password": "otra-clave-22", "role": "viewer"}); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if w := c.do("POST", "/api/users", map[string]any{"username": "VERA", "password": "otra-clave-22", "role": "viewer"}); w.Code != 400 {
		t.Fatalf("duplicado sin distinguir mayúsculas: %d", w.Code)
	}
	admin := c.cookie
	if w := c.do("POST", "/api/logout", map[string]any{}); w.Code != 200 || c.cookie != nil {
		t.Fatal("logout")
	}
	if w := c.do("GET", "/api/printers", nil, "Cookie", cookieName+"="+admin.Value); w.Code != 401 {
		t.Fatalf("la sesión cerrada no debe servir: %d", w.Code)
	}
	if w := c.do("POST", "/api/login", map[string]any{"username": "vera", "password": "otra-clave-22"}); w.Code != 200 {
		t.Fatalf("login: %d %s", w.Code, w.Body)
	}
	if w := c.do("GET", "/api/printers", nil); w.Code != 200 {
		t.Fatal(w.Code)
	}
	for _, tc := range [][]string{{"POST", "/api/printers"}, {"DELETE", "/api/printers/1"}, {"PUT", "/api/settings"}, {"GET", "/api/users"}, {"GET", "/api/notifications"}, {"POST", "/api/update/apply"}, {"PUT", "/api/update"}} {
		if w := c.do(tc[0], tc[1], map[string]any{}); w.Code != 403 {
			t.Errorf("%s %s: un viewer debe recibir 403, recibió %d", tc[0], tc[1], w.Code)
		}
	}
	if w := c.do("GET", "/api/update", nil); w.Code != 200 {
		t.Errorf("un viewer sí puede ver si hay versión nueva: %d", w.Code)
	}
}

func TestLoginErrorsLockoutAndOrigin(t *testing.T) {
	c, st := newClient(t, false)
	c.do("POST", "/api/setup", map[string]any{"username": "admin", "password": "clave-segura-1"})
	c.do("POST", "/api/logout", map[string]any{})
	bad := map[string]any{"username": "admin", "password": "mala"}
	w1 := c.do("POST", "/api/login", bad)
	w2 := c.do("POST", "/api/login", map[string]any{"username": "noexiste", "password": "mala"})
	if w1.Code != 401 || w2.Code != 401 || w1.Body.String() != w2.Body.String() {
		t.Fatalf("el mensaje no debe revelar si el usuario existe: %s / %s", w1.Body, w2.Body)
	}
	for i := 0; i < 4; i++ {
		c.do("POST", "/api/login", bad)
	}
	if w := c.do("POST", "/api/login", map[string]any{"username": "admin", "password": "clave-segura-1"}); w.Code != 429 || w.Header().Get("Retry-After") == "" {
		t.Fatalf("tras 5 fallos debe bloquear incluso con la clave correcta: %d", w.Code)
	}
	_ = st
	// Origen distinto en una escritura: rechazado.
	if w := c.do("POST", "/api/login", bad, "Origin", "http://malo.example.com"); w.Code != 403 {
		t.Fatalf("origen ajeno: %d", w.Code)
	}
}

func TestLoopbackNoPasswordModeAndHostCheck(t *testing.T) {
	c, st := newClient(t, true)
	// DNS rebinding: Host que no es de este equipo.
	c.host = "evil.example.com:8080"
	if w := c.do("GET", "/api/session", nil); w.Code != 403 {
		t.Fatalf("host ajeno: %d", w.Code)
	}
	c.host = "localhost:8080"
	if w := c.do("GET", "/api/printers", nil); w.Code != 401 {
		t.Fatalf("antes de elegir: %d", w.Code)
	}
	if w := c.do("POST", "/api/setup", map[string]any{"disableAuth": true}); w.Code != 200 || !strings.Contains(w.Body.String(), `"authDisabled":true`) {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if w := c.do("GET", "/api/printers", nil); w.Code != 200 {
		t.Fatalf("sin contraseña en loopback: %d", w.Code)
	}
	// Después puede activarse la contraseña creando el administrador.
	if w := c.do("POST", "/api/setup", map[string]any{"username": "admin", "password": "clave-segura-1"}); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	c.cookie = nil
	if w := c.do("GET", "/api/printers", nil); w.Code != 401 {
		t.Fatalf("con usuarios ya no hay modo abierto: %d", w.Code)
	}
	if v, _ := st.Setting(settingNoAuth); v != "0" {
		t.Fatalf("auth_disabled debe quedar en 0: %q", v)
	}
	// Un panel expuesto a la red ignora un auth_disabled guardado.
	c2, st2 := newClient(t, false)
	st2.SetSetting(settingNoAuth, "1")
	if w := c2.do("GET", "/api/printers", nil); w.Code != 401 {
		t.Fatalf("fuera de loopback no hay modo abierto: %d", w.Code)
	}
}

func TestPasswordChangesAndUserRules(t *testing.T) {
	c, _ := newClient(t, false)
	c.do("POST", "/api/setup", map[string]any{"username": "admin", "password": "clave-segura-1"})
	c.do("POST", "/api/users", map[string]any{"username": "vera", "password": "otra-clave-22", "role": "viewer"})
	first := c.cookie
	// Segunda sesión del mismo usuario.
	c2 := &client{t: t, h: c.h, host: c.host}
	c2.do("POST", "/api/login", map[string]any{"username": "admin", "password": "clave-segura-1"})
	if w := c.do("PUT", "/api/me/password", map[string]any{"current": "equivocada", "password": "nueva-clave-33"}); w.Code != 400 {
		t.Fatalf("contraseña actual incorrecta: %d", w.Code)
	}
	if w := c.do("PUT", "/api/me/password", map[string]any{"current": "clave-segura-1", "password": "nueva-clave-33"}); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if w := c.do("GET", "/api/printers", nil); w.Code != 200 || c.cookie.Value != first.Value {
		t.Fatalf("la sesión actual debe seguir: %d", w.Code)
	}
	if w := c2.do("GET", "/api/printers", nil); w.Code != 401 {
		t.Fatalf("las demás sesiones deben cerrarse: %d", w.Code)
	}
	if w := c2.do("POST", "/api/login", map[string]any{"username": "admin", "password": "clave-segura-1"}); w.Code != 401 {
		t.Fatal("la contraseña vieja ya no sirve")
	}
	// No se puede borrar la propia cuenta ni dejar el sistema sin administrador.
	var us []store.User
	json.Unmarshal(c.do("GET", "/api/users", nil).Body.Bytes(), &us)
	var adminID, veraID int64
	for _, u := range us {
		if u.Username == "admin" {
			adminID = u.ID
		} else {
			veraID = u.ID
		}
	}
	if w := c.do("DELETE", "/api/users/"+itoa(int(adminID)), nil); w.Code != 400 {
		t.Fatalf("borrarse a sí mismo: %d", w.Code)
	}
	if w := c.do("PUT", "/api/users/"+itoa(int(veraID))+"/password", map[string]any{"password": "reset-clave-44"}); w.Code != 200 {
		t.Fatalf("reset: %d", w.Code)
	}
	if w := c.do("DELETE", "/api/users/"+itoa(int(veraID)), nil); w.Code != 200 {
		t.Fatalf("borrar viewer: %d", w.Code)
	}
	if strings.Contains(c.do("GET", "/api/users", nil).Body.String(), "pass") {
		t.Fatal("el hash no debe salir por la API")
	}
}

func TestStoreLastAdminProtected(t *testing.T) {
	st, _ := store.Open(":memory:")
	defer st.Close()
	id, _ := st.AddUser("admin", "h", "admin")
	if err := st.DeleteUser(id); err != store.ErrLastAdmin {
		t.Fatalf("%v", err)
	}
}
