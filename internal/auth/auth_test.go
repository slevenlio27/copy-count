package auth

import (
	"strings"
	"testing"
	"time"
)

func TestHashAndCheck(t *testing.T) {
	h, err := HashPassword("correcta-123")
	if err != nil || !strings.HasPrefix(h, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Fatalf("%q %v", h, err)
	}
	h2, _ := HashPassword("correcta-123")
	if h == h2 {
		t.Fatal("la sal debe ser distinta en cada hash")
	}
	if !CheckPassword("correcta-123", h) || CheckPassword("incorrecta", h) || CheckPassword("", h) {
		t.Fatal("comprobación de contraseña")
	}
	for _, bad := range []string{"", "texto", "$argon2id$v=19$m=1,t=1,p=1$xx", "$bcrypt$v=19$m=1,t=1,p=1$AAAA$AAAA", "$argon2id$v=19$m=99999999,t=1,p=1$AAAA$AAAA"} {
		if CheckPassword("x", bad) {
			t.Errorf("hash inválido aceptado: %q", bad)
		}
	}
}

func TestPolicies(t *testing.T) {
	if ValidatePassword("ana", "corta") == nil || ValidatePassword("ana", strings.Repeat("a", 129)) == nil || ValidatePassword("anaana12", "AnaAna12") == nil {
		t.Error("contraseñas inválidas aceptadas")
	}
	if err := ValidatePassword("ana", "una-buena-clave"); err != nil {
		t.Error(err)
	}
	for _, bad := range []string{"ab", "con espacio", "ñandú", "a;b", strings.Repeat("x", 41)} {
		if ValidateUsername(bad) == nil {
			t.Errorf("usuario %q debía rechazarse", bad)
		}
	}
	if ValidateUsername("ana.perez-1_x") != nil {
		t.Error("usuario válido rechazado")
	}
}

func TestTokens(t *testing.T) {
	a, ha, _ := NewToken()
	b, hb, _ := NewToken()
	if a == b || ha == hb || len(a) < 40 || HashToken(a) != ha || ha == a {
		t.Fatal("tokens")
	}
}

func TestLimiter(t *testing.T) {
	now := time.Now()
	l := &Limiter{Max: 3, Window: 5 * time.Minute, Now: func() time.Time { return now }}
	for i := 0; i < 2; i++ {
		l.Fail("u")
	}
	if b, _ := l.Blocked("u"); b {
		t.Fatal("bloqueó antes de tiempo")
	}
	l.Fail("u")
	if b, w := l.Blocked("u"); !b || w <= 0 {
		t.Fatal("debía bloquear")
	}
	if b, _ := l.Blocked("otro"); b {
		t.Fatal("otra clave no debe bloquearse")
	}
	now = now.Add(6 * time.Minute)
	if b, _ := l.Blocked("u"); b {
		t.Fatal("el bloqueo debe vencer")
	}
	l.Fail("v")
	l.Reset("v")
	l.Fail("v")
	l.Fail("v")
	if b, _ := l.Blocked("v"); b {
		t.Fatal("Reset debe borrar los fallos")
	}
}
