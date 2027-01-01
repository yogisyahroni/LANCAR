package provider

import (
	"strings"
	"testing"
	"time"
)

// A deploy that holds all three credential sets must end up with three routable
// acquirers; a half-configured Doku must fail closed instead of registering a
// provider that cannot sign its own requests.
func TestNewEnvRegistryRegistersOnlyConfiguredProviders(t *testing.T) {
	t.Setenv("DOKU_ENV", "")
	t.Setenv("DOKU_BASE_URL", "")
	t.Setenv("DOKU_REQUEST_TARGET", "")
	t.Setenv("DOKU_SANDBOX_CLIENT_ID", "")
	t.Setenv("DOKU_SANDBOX_SECRET_KEY", "")
	t.Setenv("DOKU_WEBHOOK_REPLAY_WINDOW_SECONDS", "")
	t.Setenv("MIDTRANS_SERVER_KEY", "midtrans-key")
	t.Setenv("XENDIT_SECRET_KEY", "xendit-key")
	t.Setenv("XENDIT_CALLBACK_TOKEN", "xendit-callback")
	t.Setenv("DOKU_CLIENT_ID", "doku-client")
	t.Setenv("DOKU_SECRET_KEY", "doku-secret")
	t.Setenv("DOKU_NOTIFICATION_URL", "https://api.example.test/api/v1/payments/doku")

	registry, err := NewEnvRegistry()
	if err != nil {
		t.Fatalf("three configured acquirers must register: %v", err)
	}
	for _, name := range []string{"midtrans", "xendit", "doku"} {
		if _, ok := registry.Get(name); !ok {
			t.Fatalf("%s must be routable when its credentials exist", name)
		}
	}

	t.Setenv("DOKU_CLIENT_ID", "")
	t.Setenv("MIDTRANS_SERVER_KEY", "")
	t.Setenv("XENDIT_SECRET_KEY", "")
	if _, err := NewEnvRegistry(); err == nil {
		t.Fatal("an environment with no acquirer credentials must not silently produce an empty registry")
	}

	t.Setenv("DOKU_CLIENT_ID", "doku-client")
	t.Setenv("DOKU_SECRET_KEY", "")
	if _, err := NewEnvRegistry(); err == nil {
		t.Fatal("DOKU_CLIENT_ID without DOKU_SECRET_KEY must be rejected")
	}
	t.Setenv("DOKU_SECRET_KEY", "doku-secret")
	t.Setenv("DOKU_NOTIFICATION_URL", "")
	t.Setenv("DOKU_REQUEST_TARGET", "")
	if _, err := NewEnvRegistry(); err == nil {
		t.Fatal("DOKU credentials without a notification target must fail closed")
	}
}

func TestDokuConfigFromEnvSeparatesSandboxAndProduction(t *testing.T) {
	t.Setenv("DOKU_ENV", "production")
	t.Setenv("DOKU_BASE_URL", "https://api.doku.com")
	t.Setenv("DOKU_NOTIFICATION_URL", "https://merchant.example.test/api/v1/payments/doku")
	t.Setenv("DOKU_WEBHOOK_REPLAY_WINDOW_SECONDS", "120")
	t.Setenv("DOKU_SANDBOX_CLIENT_ID", "")
	t.Setenv("DOKU_SANDBOX_SECRET_KEY", "")

	config, err := dokuConfigFromEnv("prod-client", "prod-secret")
	if err != nil {
		t.Fatalf("valid production doku config rejected: %v", err)
	}
	if config.RequestTarget != "/api/v1/payments/doku" || config.ReplayWindow != 120*time.Second {
		t.Fatalf("unexpected doku config: target=%q window=%s", config.RequestTarget, config.ReplayWindow)
	}

	t.Setenv("DOKU_BASE_URL", "https://api-sandbox.doku.com")
	if _, err := dokuConfigFromEnv("prod-client", "prod-secret"); err == nil || !strings.Contains(err.Error(), "sandbox") {
		t.Fatalf("production config with sandbox URL must fail, got %v", err)
	}

	t.Setenv("DOKU_BASE_URL", "https://api.doku.com")
	t.Setenv("DOKU_SANDBOX_SECRET_KEY", "prod-secret")
	if _, err := dokuConfigFromEnv("prod-client", "prod-secret"); err == nil || !strings.Contains(err.Error(), "sandbox secret") {
		t.Fatalf("production reusing sandbox secret must fail, got %v", err)
	}
	t.Setenv("DOKU_SANDBOX_SECRET_KEY", "other-secret")
	t.Setenv("DOKU_WEBHOOK_REPLAY_WINDOW_SECONDS", "not-a-number")
	if _, err := dokuConfigFromEnv("prod-client", "prod-secret"); err == nil {
		t.Fatal("invalid replay window must fail closed")
	}
}

func TestDokuConfigFromEnvAcceptsExplicitRequestTarget(t *testing.T) {
	t.Setenv("DOKU_ENV", "sandbox")
	t.Setenv("DOKU_BASE_URL", "https://api-sandbox.doku.com")
	t.Setenv("DOKU_NOTIFICATION_URL", "")
	t.Setenv("DOKU_REQUEST_TARGET", "/api/v1/payments/doku")
	t.Setenv("DOKU_SANDBOX_SECRET_KEY", "")
	t.Setenv("DOKU_WEBHOOK_REPLAY_WINDOW_SECONDS", "")

	config, err := dokuConfigFromEnv("sandbox-client", "sandbox-secret")
	if err != nil {
		t.Fatalf("sandbox config with explicit target rejected: %v", err)
	}
	if config.RequestTarget != "/api/v1/payments/doku" || config.ReplayWindow != 0 {
		t.Fatalf("unexpected sandbox config: %+v", config)
	}
}
