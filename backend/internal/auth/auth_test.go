package auth

import (
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

const secret = "test-secret-test-secret-test-secret-1234"

func TestPasswordHasher(t *testing.T) {
	h := NewPasswordHasher(bcrypt.MinCost)
	hash, err := h.Hash("s3cret-password")
	if err != nil {
		t.Fatal(err)
	}
	if hash == "s3cret-password" || !strings.HasPrefix(hash, "$2") {
		t.Fatalf("hash does not look like bcrypt: %q", hash)
	}
	if !h.Verify(hash, "s3cret-password") {
		t.Fatal("correct password rejected")
	}
	if h.Verify(hash, "wrong-password") {
		t.Fatal("wrong password accepted")
	}
	other, _ := h.Hash("s3cret-password")
	if other == hash {
		t.Fatal("hashes must be salted")
	}
	h.VerifyDummy("anything") // must not panic
}

func TestTokenManagerRoundTrip(t *testing.T) {
	m := NewTokenManager(secret, "test", 15*time.Minute)
	uid, sid := uuid.New(), uuid.New()
	tok, claims, err := m.Issue(uid, sid)
	if err != nil {
		t.Fatal(err)
	}
	if claims.ID == "" {
		t.Fatal("expected jti")
	}
	parsed, err := m.Parse(tok)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	got, _ := parsed.UserID()
	if got != uid || parsed.SessionID != sid.String() {
		t.Fatalf("claims mismatch: %+v", parsed)
	}
}

func TestTokenManagerRejects(t *testing.T) {
	m := NewTokenManager(secret, "test", time.Minute)
	tok, _, _ := m.Issue(uuid.New(), uuid.New())

	t.Run("expired", func(t *testing.T) {
		m2 := NewTokenManager(secret, "test", time.Minute)
		m2.now = func() time.Time { return time.Now().Add(2 * time.Minute) }
		if _, err := m2.Parse(tok); err == nil {
			t.Fatal("expired token accepted")
		}
	})
	t.Run("wrong secret", func(t *testing.T) {
		m2 := NewTokenManager(strings.Repeat("x", 40), "test", time.Minute)
		if _, err := m2.Parse(tok); err == nil {
			t.Fatal("token with wrong secret accepted")
		}
	})
	t.Run("wrong issuer", func(t *testing.T) {
		m2 := NewTokenManager(secret, "other", time.Minute)
		if _, err := m2.Parse(tok); err == nil {
			t.Fatal("token with wrong issuer accepted")
		}
	})
	t.Run("tampered", func(t *testing.T) {
		parts := strings.Split(tok, ".")
		parts[1] = parts[1][:len(parts[1])-2] + "AA"
		if _, err := m.Parse(strings.Join(parts, ".")); err == nil {
			t.Fatal("tampered token accepted")
		}
	})
	t.Run("alg none", func(t *testing.T) {
		claims := jwt.MapClaims{"sub": uuid.NewString(), "iss": "test", "aud": "test-api", "exp": time.Now().Add(time.Hour).Unix()}
		none, _ := jwt.NewWithClaims(jwt.SigningMethodNone, claims).SignedString(jwt.UnsafeAllowNoneSignatureType)
		if _, err := m.Parse(none); err == nil {
			t.Fatal("alg=none token accepted")
		}
	})
	t.Run("garbage", func(t *testing.T) {
		if _, err := m.Parse("not.a.jwt"); err == nil {
			t.Fatal("garbage accepted")
		}
	})
}

func TestOpaqueTokens(t *testing.T) {
	a, err := NewOpaqueToken()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := NewOpaqueToken()
	if a == b || len(a) < 40 {
		t.Fatalf("tokens should be unique and long: %q %q", a, b)
	}
	if HashToken(a) != HashToken(a) || HashToken(a) == HashToken(b) || len(HashToken(a)) != 64 {
		t.Fatal("HashToken must be deterministic hex SHA-256")
	}
}
