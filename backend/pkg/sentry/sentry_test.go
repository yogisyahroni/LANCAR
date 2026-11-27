package sentry

import (
	"errors"
	"os"
	"testing"

	sentrygo "github.com/getsentry/sentry-go"
)

func TestGetEnvFallsBackWhenUnset(t *testing.T) {
	os.Unsetenv("SENTRY_TEST_KEY")
	if got := getEnv("SENTRY_TEST_KEY", "fallback"); got != "fallback" {
		t.Fatalf("expected fallback, got %q", got)
	}
}

func TestGetEnvTrimsWhitespace(t *testing.T) {
	t.Setenv("SENTRY_TEST_KEY", "  production  ")
	if got := getEnv("SENTRY_TEST_KEY", "fallback"); got != "production" {
		t.Fatalf("expected trimmed value, got %q", got)
	}
}

func TestGetEnvBlankValueFallsBack(t *testing.T) {
	t.Setenv("SENTRY_TEST_KEY", "   ")
	if got := getEnv("SENTRY_TEST_KEY", "fallback"); got != "fallback" {
		t.Fatalf("expected fallback for blank value, got %q", got)
	}
}

func TestRedactEventScrubsSensitiveContextKeys(t *testing.T) {
	event := &sentrygo.Event{
		Contexts: map[string]sentrygo.Context{
			"request": {
				"password":     "hunter2",
				"api_key":      "sk-live",
				"user_email":   "rider@example.com",
				"latitude":     -6.2,
				"safe_key":     "keep-me",
				"Authorization": "Bearer x",
			},
		},
	}

	redactEvent(event)

	ctx := event.Contexts["request"]
	for _, key := range []string{"password", "api_key", "user_email", "latitude", "Authorization"} {
		if ctx[key] != "[REDACTED]" {
			t.Errorf("expected %q redacted, got %v", key, ctx[key])
		}
	}
	if ctx["safe_key"] != "keep-me" {
		t.Errorf("non-sensitive key was redacted: %v", ctx["safe_key"])
	}
}

func TestRedactEventScrubsUserIPAndCookies(t *testing.T) {
	event := &sentrygo.Event{
		User:    sentrygo.User{IPAddress: "203.0.113.7"},
		Request: &sentrygo.Request{Cookies: "admin_session=abc"},
	}

	redactEvent(event)

	if event.User.IPAddress != "[REDACTED]" {
		t.Errorf("expected IP redacted, got %q", event.User.IPAddress)
	}
	if event.Request.Cookies != "[REDACTED]" {
		t.Errorf("expected cookies redacted, got %q", event.Request.Cookies)
	}
}

func TestRedactEventToleratesEmptyEvent(t *testing.T) {
	redactEvent(&sentrygo.Event{})
}

func TestCaptureErrorIsNoOpWhenDisabled(t *testing.T) {
	// enabled is package state; a fresh test binary starts with Sentry off.
	if enabled {
		t.Skip("Sentry already initialised in this binary")
	}
	CaptureError(errors.New("boom"), map[string]interface{}{"order_id": "abc"})
	CaptureError(nil, nil)
}

func TestFlushIsNoOpWhenDisabled(t *testing.T) {
	if enabled {
		t.Skip("Sentry already initialised in this binary")
	}
	Flush()
}
