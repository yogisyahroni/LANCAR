package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func newTestVerihubsFaceMatch(t *testing.T, handler http.Handler) *VerihubsFaceMatch {
	t.Helper()

	srv := httptest.NewTLSServer(handler)
	t.Cleanup(srv.Close)

	t.Setenv("VERIHUBS_FACE_MATCH_URL", srv.URL+"/v1/face/match")

	svc := NewVerihubsFaceMatch("test-app-id", "test-api-key")
	svc.httpClient = srv.Client()
	return svc
}

func TestVerihubsFaceMatchAcceptsScoreAboveThreshold(t *testing.T) {
	svc := newTestVerihubsFaceMatch(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("App-ID"); got != "test-app-id" {
			t.Errorf("App-ID = %q, want test-app-id", got)
		}
		if got := r.Header.Get("API-Key"); got != "test-api-key" {
			t.Errorf("API-Key = %q, want test-api-key", got)
		}
		_, _ = w.Write([]byte(`{"data":{"matched":true,"score":0.93}}`))
	}))

	result, err := svc.Match(context.Background(), "ktp-image", "selfie-image")
	if err != nil {
		t.Fatalf("Match returned error: %v", err)
	}
	if !result.Matched || result.Score != 0.93 {
		t.Fatalf("result = %+v, want matched with score 0.93", result)
	}
}

// A provider that reports matched=true with a low score must not pass: the
// score is the authoritative signal.
func TestVerihubsFaceMatchRejectsLowScoreEvenWhenProviderSaysMatched(t *testing.T) {
	svc := newTestVerihubsFaceMatch(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"data":{"matched":true,"score":0.4}}`))
	}))

	result, err := svc.Match(context.Background(), "ktp-image", "selfie-image")
	if err != nil {
		t.Fatalf("Match returned error: %v", err)
	}
	if result.Matched {
		t.Fatalf("result = %+v, want rejected below threshold", result)
	}
	if result.Reason != "face_mismatch" {
		t.Errorf("Reason = %q, want face_mismatch", result.Reason)
	}
}

func TestVerihubsFaceMatchRequiresCredentials(t *testing.T) {
	svc := NewVerihubsFaceMatch("", "")
	if _, err := svc.Match(context.Background(), "ktp-image", "selfie-image"); err == nil {
		t.Fatal("missing credentials must fail instead of calling the provider")
	}
}

func TestVerihubsFaceMatchRejectsEmptySelfie(t *testing.T) {
	svc := NewVerihubsFaceMatch("test-app-id", "test-api-key")
	if _, err := svc.Match(context.Background(), "ktp-image", "   "); err == nil {
		t.Fatal("empty selfie must be rejected before any provider call")
	}
}

func TestMockFaceMatchRejectsMismatchMarker(t *testing.T) {
	svc := NewFaceMatchService()

	ok, err := svc.Match(context.Background(), "ktp-image", "selfie-image")
	if err != nil || !ok.Matched {
		t.Fatalf("result = %+v, err = %v, want match", ok, err)
	}

	bad, err := svc.Match(context.Background(), "ktp-image", "selfie-mismatch")
	if err != nil {
		t.Fatalf("Match returned error: %v", err)
	}
	if bad.Matched {
		t.Fatalf("result = %+v, want mismatch", bad)
	}
}
