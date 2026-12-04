package config

import (
	"strings"
	"testing"
)

func TestDatabaseURLFromEnvPrefersDatabaseURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://a:b@db:5432/app")
	t.Setenv("DB_HOST", "ignored")
	if got := DatabaseURLFromEnv(); got != "postgres://a:b@db:5432/app" {
		t.Fatalf("got %q", got)
	}
}

func TestDatabaseURLFromEnvAssemblesAndEscapesParts(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	t.Setenv("DB_HOST", "db.example.internal")
	t.Setenv("DB_PORT", "5433")
	t.Setenv("DB_USER", "app")
	t.Setenv("DB_PASSWORD", "p@ss:w/rd?#%")
	t.Setenv("DB_NAME", "urlshortener")
	t.Setenv("DB_SSLMODE", "")

	got := DatabaseURLFromEnv()
	want := "postgres://app:p%40ss%3Aw%2Frd%3F%23%25@db.example.internal:5433/urlshortener?sslmode=require"
	if got != want {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
}

func TestDatabaseURLFromEnvEmptyWhenUnset(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	t.Setenv("DB_HOST", "")
	if got := DatabaseURLFromEnv(); got != "" {
		t.Fatalf("got %q", got)
	}
}

func TestLoadRequiresDatabase(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	t.Setenv("DB_HOST", "")
	t.Setenv("JWT_SECRET", strings.Repeat("x", 32))
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "DB_HOST") {
		t.Fatalf("expected database error, got %v", err)
	}
}
