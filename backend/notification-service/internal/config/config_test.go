package config

import (
	"strings"
	"testing"
)

func TestLoadRequiresEnvironmentAndDatabaseURL(t *testing.T) {
	t.Setenv("ENVIRONMENT", "")
	t.Setenv("DATABASE_URL", "")
	t.Setenv("INTERNAL_API_KEY", "")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "ENVIRONMENT") {
		t.Fatalf("missing ENVIRONMENT must fail: %v", err)
	}
	t.Setenv("ENVIRONMENT", "development")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "DATABASE_URL") {
		t.Fatalf("missing DATABASE_URL must fail: %v", err)
	}
}

func TestLoadRequiresInternalKeyInProduction(t *testing.T) {
	t.Setenv("ENVIRONMENT", "production")
	t.Setenv("DATABASE_URL", "postgres://localhost/tembus")
	t.Setenv("INTERNAL_API_KEY", "")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "INTERNAL_API_KEY") {
		t.Fatalf("production without internal key must fail: %v", err)
	}
	t.Setenv("INTERNAL_API_KEY", "k")
	if _, err := Load(); err != nil {
		t.Fatalf("production with internal key must pass: %v", err)
	}
}

func TestLoadRejectsUnknownEnvironment(t *testing.T) {
	t.Setenv("ENVIRONMENT", "chaos")
	t.Setenv("DATABASE_URL", "postgres://localhost/tembus")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "ENVIRONMENT must be") {
		t.Fatalf("unknown environment must fail: %v", err)
	}
}

func TestPortDefaultAndOverride(t *testing.T) {
	t.Setenv("NOTIFICATION_PORT", "")
	if Port() != "8110" {
		t.Fatalf("default port must be 8110, got %q", Port())
	}
	t.Setenv("NOTIFICATION_PORT", "9999")
	if Port() != "9999" {
		t.Fatalf("override port must win, got %q", Port())
	}
}
