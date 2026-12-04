package validators

import (
	"errors"
	"strings"
	"testing"
)

func TestNormalizeURL(t *testing.T) {
	p := URLPolicy{MaxLength: 2048, SelfHost: "sho.rt", BlockedDomains: []string{"evil.com"}}
	tests := []struct {
		name    string
		in      string
		want    string
		wantErr error
	}{
		{"valid https", "https://example.com/path?q=1#frag", "https://example.com/path?q=1#frag", nil},
		{"trims and lowercases scheme/host", "  HTTPS://Example.COM/Path ", "https://example.com/Path", nil},
		{"with port", "http://example.com:8080/x", "http://example.com:8080/x", nil},
		{"empty", "  ", "", ErrURLRequired},
		{"javascript scheme", "javascript:alert(1)", "", ErrURLScheme},
		{"data scheme", "data:text/html,<script>", "", ErrURLScheme},
		{"file scheme", "file:///etc/passwd", "", ErrURLScheme},
		{"ftp scheme", "ftp://example.com", "", ErrURLScheme},
		{"no scheme", "example.com", "", ErrURLScheme},
		{"credentials", "https://user:pass@example.com", "", ErrURLCredentials},
		{"missing host", "https:///path", "", ErrURLHost},
		{"bad host chars", "https://exa_mple.com", "", ErrURLHost},
		{"whitespace inside", "https://example.com/a b", "", ErrURLInvalid},
		{"newline injection", "https://example.com/\r\nSet-Cookie:x", "", ErrURLInvalid},
		{"localhost", "http://localhost:3000", "", ErrURLPrivateRange},
		{"loopback ip", "http://127.0.0.1/", "", ErrURLPrivateRange},
		{"private ip", "http://10.0.0.5/", "", ErrURLPrivateRange},
		{"ipv6 loopback", "http://[::1]/", "", ErrURLPrivateRange},
		{"single label host", "http://intranet/", "", ErrURLPrivateRange},
		{"self host", "https://sho.rt/abc", "", ErrURLSelf},
		{"blocked domain", "https://evil.com/", "", ErrURLBlocked},
		{"blocked subdomain", "https://a.b.evil.com/", "", ErrURLBlocked},
		{"public ip allowed", "http://93.184.216.34/", "http://93.184.216.34/", nil},
		{"too long", "https://example.com/" + strings.Repeat("a", 3000), "", ErrURLTooLong},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NormalizeURL(tt.in, p)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestNormalizeURLAllowPrivate(t *testing.T) {
	if _, err := NormalizeURL("http://localhost:3000", URLPolicy{AllowPrivateTargets: true}); err != nil {
		t.Fatalf("expected private target allowed, got %v", err)
	}
}

func TestValidateAlias(t *testing.T) {
	ok := []string{"abc", "my-link", "Promo_2026", strings.Repeat("a", 32)}
	for _, a := range ok {
		if err := ValidateAlias(a); err != nil {
			t.Errorf("ValidateAlias(%q) = %v, want nil", a, err)
		}
	}
	bad := map[string]error{
		"ab":                    ErrAliasFormat,
		strings.Repeat("a", 33): ErrAliasFormat,
		"has space":             ErrAliasFormat,
		"slash/path":            ErrAliasFormat,
		"émoji":                 ErrAliasFormat,
		"api":                   ErrAliasReserved,
		"Dashboard":             ErrAliasReserved,
		"health":                ErrAliasReserved,
	}
	for a, want := range bad {
		if err := ValidateAlias(a); !errors.Is(err, want) {
			t.Errorf("ValidateAlias(%q) = %v, want %v", a, err, want)
		}
	}
}

func TestAccountValidation(t *testing.T) {
	if e, err := NormalizeEmail("  Jane.Doe@Example.com "); err != nil || e != "jane.doe@example.com" {
		t.Fatalf("NormalizeEmail = %q, %v", e, err)
	}
	for _, e := range []string{"", "nope", "a@b", "Jane <jane@example.com>", "jane@@example.com"} {
		if _, err := NormalizeEmail(e); err == nil {
			t.Errorf("NormalizeEmail(%q) expected error", e)
		}
	}
	if err := ValidatePassword("correcthorse1"); err != nil {
		t.Errorf("valid password rejected: %v", err)
	}
	cases := map[string]error{
		"short1":                 ErrPasswordLength,
		strings.Repeat("a1", 40): ErrPasswordLength,
		"onlyletters":            ErrPasswordStrength,
		"1234567890":             ErrPasswordStrength,
	}
	for pw, want := range cases {
		if err := ValidatePassword(pw); !errors.Is(err, want) {
			t.Errorf("ValidatePassword(%q) = %v, want %v", pw, err, want)
		}
	}
	if _, err := NormalizeName("   "); !errors.Is(err, ErrNameLength) {
		t.Errorf("blank name accepted")
	}
}
