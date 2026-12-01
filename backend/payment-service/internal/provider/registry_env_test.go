package provider

import "testing"

// A deploy that holds all three credential sets must end up with three routable
// acquirers; a half-configured Doku must fail closed instead of registering a
// provider that cannot sign its own requests.
func TestNewEnvRegistryRegistersOnlyConfiguredProviders(t *testing.T) {
	t.Setenv("MIDTRANS_SERVER_KEY", "midtrans-key")
	t.Setenv("XENDIT_SECRET_KEY", "xendit-key")
	t.Setenv("XENDIT_CALLBACK_TOKEN", "xendit-callback")
	t.Setenv("DOKU_CLIENT_ID", "doku-client")
	t.Setenv("DOKU_SECRET_KEY", "doku-secret")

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
}
