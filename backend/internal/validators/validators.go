// Package validators contains pure input validation used by the service layer.
package validators

import (
	"errors"
	"net"
	"net/mail"
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// URLPolicy configures destination URL validation.
type URLPolicy struct {
	MaxLength int
	// SelfHost is the shortener's own host; links to it are rejected to
	// prevent redirect loops and chaining.
	SelfHost            string
	BlockedDomains      []string
	AllowPrivateTargets bool
}

// Destination URL validation errors (messages are user facing).
var (
	ErrURLRequired     = errors.New("URL is required")
	ErrURLTooLong      = errors.New("URL is too long")
	ErrURLInvalid      = errors.New("URL is not valid")
	ErrURLScheme       = errors.New("only http and https URLs are allowed")
	ErrURLCredentials  = errors.New("URLs containing credentials are not allowed")
	ErrURLHost         = errors.New("URL must contain a valid host name")
	ErrURLSelf         = errors.New("URLs pointing to this shortener are not allowed")
	ErrURLBlocked      = errors.New("this domain is not allowed")
	ErrURLPrivateRange = errors.New("URLs pointing to private or local addresses are not allowed")
)

var hostLabel = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

// NormalizeURL validates a destination URL and returns its normalised form.
// Only absolute http(s) URLs with a real host are accepted; dangerous schemes
// such as javascript:, data:, file: and vbscript: are rejected.
func NormalizeURL(raw string, p URLPolicy) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", ErrURLRequired
	}
	max := p.MaxLength
	if max <= 0 {
		max = 2048
	}
	if len(raw) > max {
		return "", ErrURLTooLong
	}
	// Reject control characters and whitespace that could enable header injection.
	for _, r := range raw {
		if unicode.IsControl(r) || unicode.IsSpace(r) {
			return "", ErrURLInvalid
		}
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", ErrURLInvalid
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", ErrURLScheme
	}
	if u.User != nil {
		return "", ErrURLCredentials
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if host == "" || u.Opaque != "" {
		return "", ErrURLHost
	}
	if port := u.Port(); port != "" {
		for _, c := range port {
			if c < '0' || c > '9' {
				return "", ErrURLInvalid
			}
		}
	}

	if ip := net.ParseIP(host); ip != nil {
		if !p.AllowPrivateTargets && isPrivateIP(ip) {
			return "", ErrURLPrivateRange
		}
	} else {
		if !validHostname(host) {
			return "", ErrURLHost
		}
		if !p.AllowPrivateTargets && (host == "localhost" || strings.HasSuffix(host, ".localhost") ||
			strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") || !strings.Contains(host, ".")) {
			return "", ErrURLPrivateRange
		}
	}
	if p.SelfHost != "" && host == strings.ToLower(p.SelfHost) {
		return "", ErrURLSelf
	}
	for _, d := range p.BlockedDomains {
		d = strings.ToLower(strings.TrimSpace(d))
		if d != "" && (host == d || strings.HasSuffix(host, "."+d)) {
			return "", ErrURLBlocked
		}
	}

	u.Scheme = scheme
	u.Host = strings.ToLower(u.Host)
	return u.String(), nil
}

func validHostname(host string) bool {
	if len(host) > 253 {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		// Allow punycode (xn--) labels; reject anything else non-ASCII.
		if !hostLabel.MatchString(label) {
			return false
		}
	}
	return true
}

func isPrivateIP(ip net.IP) bool {
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsInterfaceLocalMulticast()
}

// ---- Aliases ----

var aliasPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{3,32}$`)

// reservedAliases may not be used because they collide with application routes
// or could be used to impersonate the service.
var reservedAliases = map[string]bool{
	"api": true, "health": true, "ready": true, "docs": true, "swagger": true, "openapi": true,
	"admin": true, "administrator": true, "root": true, "login": true, "logout": true, "register": true,
	"signup": true, "signin": true, "auth": true, "dashboard": true, "settings": true, "profile": true,
	"account": true, "static": true, "assets": true, "public": true, "favicon": true, "robots": true,
	"sitemap": true, "stats": true, "analytics": true, "links": true, "urls": true, "help": true,
	"support": true, "about": true, "terms": true, "privacy": true, "security": true, "status": true,
	"www": true, "mail": true, "null": true, "undefined": true, "unavailable": true, "qr": true,
}

// Alias validation errors.
var (
	ErrAliasFormat   = errors.New("alias must be 3-32 characters: letters, numbers, '-' or '_'")
	ErrAliasReserved = errors.New("this alias is reserved")
)

// ValidateAlias checks a custom alias for format and reserved words.
func ValidateAlias(alias string) error {
	if !aliasPattern.MatchString(alias) {
		return ErrAliasFormat
	}
	if reservedAliases[strings.ToLower(alias)] {
		return ErrAliasReserved
	}
	return nil
}

// IsValidShortCode reports whether s could be a short code (cheap pre-check before lookups).
func IsValidShortCode(s string) bool { return aliasPattern.MatchString(s) }

// ---- Accounts ----

// Account validation errors.
var (
	ErrEmailInvalid     = errors.New("enter a valid email address")
	ErrPasswordLength   = errors.New("password must be 8-72 characters")
	ErrPasswordStrength = errors.New("password must contain at least one letter and one number")
	ErrNameLength       = errors.New("name must be 1-100 characters")
)

// NormalizeEmail validates an email and returns it trimmed and lower-cased.
func NormalizeEmail(email string) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if len(email) < 3 || len(email) > 254 {
		return "", ErrEmailInvalid
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email || !strings.Contains(email[strings.LastIndex(email, "@"):], ".") {
		return "", ErrEmailInvalid
	}
	return email, nil
}

// ValidatePassword enforces length (bcrypt's 72-byte limit) and basic strength.
func ValidatePassword(pw string) error {
	if utf8.RuneCountInString(pw) < 8 || len(pw) > 72 {
		return ErrPasswordLength
	}
	var letter, digit bool
	for _, r := range pw {
		switch {
		case unicode.IsLetter(r):
			letter = true
		case unicode.IsDigit(r):
			digit = true
		}
	}
	if !letter || !digit {
		return ErrPasswordStrength
	}
	return nil
}

// NormalizeName trims a display name and validates its length.
func NormalizeName(name string) (string, error) {
	name = strings.TrimSpace(name)
	n := utf8.RuneCountInString(name)
	if n < 1 || n > 100 {
		return "", ErrNameLength
	}
	return name, nil
}
