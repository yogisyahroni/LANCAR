package service

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// newTestVerihubsKTP points the adapter at a TLS test server and hands back a
// client that trusts its certificate.
func newTestVerihubsKTP(t *testing.T, handler http.Handler) *VerihubsKTP {
	t.Helper()

	srv := httptest.NewTLSServer(handler)
	t.Cleanup(srv.Close)

	t.Setenv("VERIHUBS_KTP_EXTRACT_URL", srv.URL+"/v2/ktp/extract")
	t.Setenv("VERIHUBS_KTP_VERIFY_URL", srv.URL+"/data-verification/id-verification/verify")

	svc := NewVerihubsKTP("test-app-id", "test-api-key")
	svc.httpClient = srv.Client()
	return svc
}

func TestVerihubsKTPVerifiesMatchingIdentity(t *testing.T) {
	var extractSeen, verifySeen bool

	svc := newTestVerihubsKTP(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("App-ID"); got != "test-app-id" {
			t.Errorf("App-ID = %q, want test-app-id", got)
		}
		if got := r.Header.Get("API-Key"); got != "test-api-key" {
			t.Errorf("API-Key = %q, want test-api-key", got)
		}
		if got := r.Header.Get("Content-Type"); got != "application/json" {
			t.Errorf("Content-Type = %q, want application/json", got)
		}

		switch r.URL.Path {
		case "/v2/ktp/extract":
			extractSeen = true
			var body struct {
				Image           string `json:"image"`
				ValidateQuality bool   `json:"validate_quality"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatalf("extract body: %v", err)
			}
			if body.Image != "base64-image" {
				t.Errorf("image = %q, want base64-image", body.Image)
			}
			if !body.ValidateQuality {
				t.Error("validate_quality must be requested")
			}
			_, _ = w.Write([]byte(`{"data":{"nik":"3173060510760011","full_name":"BUDI SANTOSO","date_of_birth":"05-10-1976"},"message":"success","status_code":200}`))
		case "/data-verification/id-verification/verify":
			verifySeen = true
			var body struct {
				NIK         string `json:"nik"`
				Name        string `json:"name"`
				BirthDate   string `json:"birth_date"`
				ReferenceID string `json:"reference_id"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatalf("verify body: %v", err)
			}
			if body.NIK != "3173060510760011" || body.Name != "BUDI SANTOSO" || body.BirthDate != "05-10-1976" {
				t.Errorf("verify body not mapped from OCR: %+v", body)
			}
			if body.ReferenceID == "" {
				t.Error("reference_id must be sent so a mismatch can be traced")
			}
			_, _ = w.Write([]byte(`{"message":"success","data":{"nik":true,"name":true,"birth_date":true}}`))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))

	result, err := svc.VerifyKTP(context.Background(), "base64-image")
	if err != nil {
		t.Fatalf("VerifyKTP() error = %v", err)
	}
	if !extractSeen || !verifySeen {
		t.Fatalf("both provider calls must run: extract=%v verify=%v", extractSeen, verifySeen)
	}
	if !result.Verified {
		t.Error("matching identity must verify")
	}
	if result.Provider != "verihubs" {
		t.Errorf("provider = %q, want verihubs", result.Provider)
	}
}

func TestVerihubsKTPRejectsDukcapilMismatch(t *testing.T) {
	svc := newTestVerihubsKTP(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v2/ktp/extract" {
			_, _ = w.Write([]byte(`{"data":{"nik":"3173060510760011","full_name":"BUDI SANTOSO","date_of_birth":"05-10-1976"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"message":"mismatch","data":{"nik":true,"name":false,"birth_date":true}}`))
	}))

	result, err := svc.VerifyKTP(context.Background(), "base64-image")
	if err != nil {
		t.Fatalf("VerifyKTP() error = %v", err)
	}
	if result.Verified {
		t.Error("a partial Dukcapil match must not verify")
	}
	if result.Reason != "dukcapil_mismatch" {
		t.Errorf("reason = %q, want dukcapil_mismatch", result.Reason)
	}
}

func TestVerihubsKTPReportsProviderErrorCode(t *testing.T) {
	svc := newTestVerihubsKTP(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error_code":"KTP_NOT_DETECTED","message":"ktp not detected"}`))
	}))

	_, err := svc.VerifyKTP(context.Background(), "base64-image")
	if err == nil {
		t.Fatal("provider rejection must surface as an error")
	}
	if !strings.Contains(err.Error(), "KTP_NOT_DETECTED") {
		t.Errorf("error = %v, want provider error code", err)
	}
}

// Verihubs answers quota exhaustion and some quality rejections with HTTP 200
// plus an error_code, so the body must be inspected even on a success status.
func TestVerihubsKTPClassifiesQuotaExhaustionOnHTTP200(t *testing.T) {
	svc := newTestVerihubsKTP(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"error_code":"INSUFFICIENT_QUOTA","message":"quota exhausted"}`))
	}))

	_, err := svc.VerifyKTP(context.Background(), "base64-image")
	if !errors.Is(err, ErrKTPInsufficientQuota) {
		t.Fatalf("error = %v, want ErrKTPInsufficientQuota", err)
	}
}

func TestVerihubsKTPClassifiesQualityRejectionOnHTTP200(t *testing.T) {
	svc := newTestVerihubsKTP(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"error_code":"FAIL_ON_1","message":"image quality too low"}`))
	}))

	_, err := svc.VerifyKTP(context.Background(), "base64-image")
	if !errors.Is(err, ErrKTPImageQuality) {
		t.Fatalf("error = %v, want ErrKTPImageQuality", err)
	}
}

func TestVerihubsKTPClassifiesQuotaExhaustionOnHTTPError(t *testing.T) {
	svc := newTestVerihubsKTP(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusPaymentRequired)
		_, _ = w.Write([]byte(`{"error_code":"INSUFFICIENT_QUOTA"}`))
	}))

	_, err := svc.VerifyKTP(context.Background(), "base64-image")
	if !errors.Is(err, ErrKTPInsufficientQuota) {
		t.Fatalf("error = %v, want ErrKTPInsufficientQuota", err)
	}
}

func TestVerihubsKTPRequiresCredentials(t *testing.T) {
	svc := NewVerihubsKTP("", "")
	if _, err := svc.VerifyKTP(context.Background(), "base64-image"); err == nil {
		t.Fatal("missing credentials must fail instead of calling the provider")
	}
}

func TestVerihubsKTPRejectsEmptyImage(t *testing.T) {
	svc := NewVerihubsKTP("test-app-id", "test-api-key")
	if _, err := svc.VerifyKTP(context.Background(), "  "); err == nil {
		t.Fatal("empty image must be rejected before any provider call")
	}
}

func TestMockKTPRequiresImage(t *testing.T) {
	if _, err := NewKTPVerificationService().VerifyKTP(context.Background(), ""); err == nil {
		t.Fatal("empty image must be rejected")
	}
}

func TestMaskNIK(t *testing.T) {
	cases := map[string]string{
		"3173060510760011": "3173********0011",
		"12345678":         "********",
		"123":              "***",
	}
	for in, want := range cases {
		if got := maskNIK(in); got != want {
			t.Errorf("maskNIK(%q) = %q, want %q", in, got, want)
		}
	}
}
