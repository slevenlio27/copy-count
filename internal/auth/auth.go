// Package auth reúne lo necesario para proteger el panel: contraseñas con
// Argon2id, tokens de sesión, política de contraseñas y limitador de intentos.
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/argon2"
)

// Parámetros de Argon2id (recomendación OWASP: 19 MiB, 2 iteraciones, 1 hilo).
const (
	argonMem     = 19 * 1024
	argonTime    = 2
	argonThreads = 1
	argonKeyLen  = 32
	saltLen      = 16
)

// HashPassword devuelve la contraseña en formato PHC: $argon2id$v=19$m=..,t=..,p=..$sal$hash.
func HashPassword(pw string) (string, error) {
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	h := argon2.IDKey([]byte(pw), salt, argonTime, argonMem, argonThreads, argonKeyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, argonMem, argonTime, argonThreads,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(h)), nil
}

// CheckPassword compara una contraseña con su hash en tiempo constante.
func CheckPassword(pw, encoded string) bool {
	p := strings.Split(encoded, "$")
	if len(p) != 6 || p[1] != "argon2id" {
		return false
	}
	var v int
	var m, t uint32
	var th uint8
	if _, err := fmt.Sscanf(p[2], "v=%d", &v); err != nil || v != argon2.Version {
		return false
	}
	if _, err := fmt.Sscanf(p[3], "m=%d,t=%d,p=%d", &m, &t, &th); err != nil || m > 1<<20 || t > 20 || th == 0 {
		return false
	}
	salt, err1 := base64.RawStdEncoding.DecodeString(p[4])
	want, err2 := base64.RawStdEncoding.DecodeString(p[5])
	if err1 != nil || err2 != nil || len(want) == 0 {
		return false
	}
	got := argon2.IDKey([]byte(pw), salt, t, m, th, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1
}

// DummyCheck gasta el mismo tiempo que una comprobación real (para no revelar
// qué usuarios existen por el tiempo de respuesta).
func DummyCheck(pw string) {
	salt := make([]byte, saltLen)
	argon2.IDKey([]byte(pw), salt, argonTime, argonMem, argonThreads, argonKeyLen)
}

// ValidatePassword aplica la política: 8 a 128 caracteres y distinta del usuario.
func ValidatePassword(user, pw string) error {
	n := len([]rune(pw))
	switch {
	case n < 8:
		return errors.New("la contraseña debe tener al menos 8 caracteres")
	case n > 128:
		return errors.New("la contraseña es demasiado larga (máximo 128 caracteres)")
	case strings.EqualFold(strings.TrimSpace(pw), strings.TrimSpace(user)):
		return errors.New("la contraseña no puede ser igual al usuario")
	}
	return nil
}

// ValidateUsername acepta 3 a 40 caracteres: letras, números, punto, guion y guion bajo.
func ValidateUsername(u string) error {
	if n := len(u); n < 3 || n > 40 {
		return errors.New("el usuario debe tener entre 3 y 40 caracteres")
	}
	for _, c := range u {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.' || c == '-' || c == '_') {
			return errors.New("el usuario solo puede tener letras, números, punto, guion y guion bajo")
		}
	}
	return nil
}

// NewToken crea un token de sesión aleatorio (256 bits) y devuelve el token
// para la cookie y su huella SHA-256, que es lo único que se guarda.
func NewToken() (token, hash string, err error) {
	b := make([]byte, 32)
	if _, err = rand.Read(b); err != nil {
		return
	}
	token = base64.RawURLEncoding.EncodeToString(b)
	return token, HashToken(token), nil
}

// HashToken es la huella con la que se guarda un token.
func HashToken(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

// Limiter bloquea temporalmente una clave (usuario o IP) tras demasiados fallos seguidos.
type Limiter struct {
	Max    int           // fallos permitidos (5)
	Window time.Duration // ventana de conteo y duración del bloqueo (5 min)
	Now    func() time.Time

	mu sync.Mutex
	m  map[string]*entry
}

type entry struct {
	fails int
	until time.Time // bloqueado hasta
	first time.Time
}

func (l *Limiter) now() time.Time {
	if l.Now != nil {
		return l.Now()
	}
	return time.Now()
}

// Blocked indica si la clave está bloqueada y cuánto falta.
func (l *Limiter) Blocked(key string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	e := l.m[key]
	if e == nil {
		return false, 0
	}
	if now := l.now(); now.Before(e.until) {
		return true, e.until.Sub(now)
	}
	return false, 0
}

// Fail registra un fallo; al llegar a Max bloquea durante Window.
func (l *Limiter) Fail(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.m == nil {
		l.m = map[string]*entry{}
	}
	now := l.now()
	if len(l.m) > 10000 { // evita crecer sin límite
		for k, e := range l.m {
			if now.After(e.until) && now.Sub(e.first) > l.Window {
				delete(l.m, k)
			}
		}
	}
	e := l.m[key]
	if e == nil || now.Sub(e.first) > l.Window && now.After(e.until) {
		e = &entry{first: now}
		l.m[key] = e
	}
	e.fails++
	if e.fails >= l.Max {
		e.until = now.Add(l.Window)
		e.fails, e.first = 0, now
	}
}

// Reset borra los fallos de una clave (tras un acceso correcto).
func (l *Limiter) Reset(key string) {
	l.mu.Lock()
	delete(l.m, key)
	l.mu.Unlock()
}
