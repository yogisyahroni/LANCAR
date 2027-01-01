package provider

import "testing"

func TestDokuProviderSeparatesSandboxAndProductionConfig(t *testing.T) {
	t.Setenv("DOKU_CLIENT_ID", "prod-client")
	t.Setenv("DOKU_SECRET_KEY", "prod-secret")
	t.Setenv("DOKU_ENV", "production")
	t.Setenv("DOKU_BASE_URL", "https://api.doku.com")
	t.Setenv("DOKU_SANDBOX_CLIENT_ID", "")
	t.Setenv("DOKU_SANDBOX_SECRET_KEY", "")
	if err := NewDokuProvider().configured(); err != nil {
		t.Fatalf("valid production config rejected: %v", err)
	}

	t.Setenv("DOKU_BASE_URL", "https://api-sandbox.doku.com")
	if err := NewDokuProvider().configured(); err == nil {
		t.Fatal("production env with sandbox base URL must fail")
	}

	t.Setenv("DOKU_BASE_URL", "https://api.doku.com")
	t.Setenv("DOKU_SANDBOX_SECRET_KEY", "prod-secret")
	if err := NewDokuProvider().configured(); err == nil {
		t.Fatal("production reusing sandbox secret must fail")
	}

	t.Setenv("DOKU_ENV", "sandbox")
	t.Setenv("DOKU_BASE_URL", "https://api-sandbox.doku.com")
	if err := NewDokuProvider().configured(); err != nil {
		t.Fatalf("valid sandbox config rejected: %v", err)
	}

	t.Setenv("DOKU_ENV", "production")
	t.Setenv("DOKU_BASE_URL", "https://api-sandbox.doku.com")
	t.Setenv("DOKU_SANDBOX_SECRET_KEY", "")
	if err := NewDokuProvider().configured(); err == nil {
		t.Fatal("mismatched DOKU_ENV and DOKU_BASE_URL must fail")
	}
}
