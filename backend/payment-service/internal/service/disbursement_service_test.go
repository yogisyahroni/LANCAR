package service

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"tembus/payment-service/internal/featureflags"
)

// Payout dispatch, tested as behaviour.
//
// The invariants that matter for money:
//   - a gateway rejection must surface as an error, never as a silent success
//     (a swallowed rejection means the payout is recorded as paid while the
//     money never left);
//   - provider selection follows the feature flag and falls back to midtrans
//     when the flag is off or unreadable, so a flag outage cannot strand payouts;
//   - the internal API key is only sent when configured.

// stubFlagReader lets the provider-selection paths be exercised without Redis.
type stubFlagReader struct {
	flag *featureflags.FeatureFlag
	err  error
}

func (s *stubFlagReader) GetFlag(_ context.Context, _ string) (*featureflags.FeatureFlag, error) {
	return s.flag, s.err
}

func (s *stubFlagReader) GetFlags(_ context.Context, _ []string) (map[string]*featureflags.FeatureFlag, error) {
	return map[string]*featureflags.FeatureFlag{}, s.err
}

func (s *stubFlagReader) Close() error { return nil }

// newService wires a DisbursementService to a test server, capturing the
// request so assertions can inspect headers and the payload.
//
// The parameter is the INTERFACE, not *stubFlagReader: passing a typed nil
// pointer would satisfy `flagReader != nil` while its methods still dereference
// nil, so the "no flag reader" path could not be tested honestly. A plain nil
// interface is what production sees when flags are disabled.
func newService(t *testing.T, flags featureflags.FlagReader, handler http.HandlerFunc) (*DisbursementService, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return &DisbursementService{
		gatewayUrl:     srv.URL,
		internalAPIKey: "",
		httpClient:     srv.Client(),
		flagReader:     flags,
	}, srv
}

func TestCreatePayoutSendsMidtransWhenFlagDisabled(t *testing.T) {
	var got http.Header
	var body string

	svc, _ := newService(t, &stubFlagReader{flag: &featureflags.FeatureFlag{IsEnabled: false}},
		func(w http.ResponseWriter, r *http.Request) {
			got = r.Header.Clone()
			b, _ := io.ReadAll(r.Body)
			body = string(b)
			w.WriteHeader(http.StatusOK)
		})

	if _, err := svc.CreatePayout(context.Background(), "wd-1", 50000, map[string]any{
		"account_holder": "Budi", "account_number": "123", "bank_name": "BCA",
	}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if got.Get("X-Payment-Provider") != "midtrans" {
		t.Errorf("disabled flag must select midtrans, got %q", got.Get("X-Payment-Provider"))
	}
	// The payload must carry the amount and the beneficiary verbatim: a payout
	// sent with the wrong amount or the wrong account is money to the wrong place.
	for _, want := range []string{`"Amount":50000`, `"ReferenceID":"wd-1"`, `"BeneficiaryName":"Budi"`, `"BeneficiaryAccount":"123"`, `"BeneficiaryBank":"BCA"`} {
		if !strings.Contains(body, want) {
			t.Errorf("payload missing %s; got %s", want, body)
		}
	}
}

func TestCreatePayoutSendsXenditWhenFlagEnabled(t *testing.T) {
	var got http.Header
	svc, _ := newService(t, &stubFlagReader{flag: &featureflags.FeatureFlag{IsEnabled: true}},
		func(w http.ResponseWriter, r *http.Request) {
			got = r.Header.Clone()
			w.WriteHeader(http.StatusOK)
		})

	if _, err := svc.CreatePayout(context.Background(), "wd-2", 1000, map[string]any{}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Get("X-Payment-Provider") != "xendit" {
		t.Errorf("enabled flag must select xendit, got %q", got.Get("X-Payment-Provider"))
	}
}

func TestCreatePayoutFallsBackWhenFlagReadFails(t *testing.T) {
	// A flag outage must not strand payouts: fall back, do not fail.
	var got http.Header
	svc, _ := newService(t, &stubFlagReader{err: errors.New("redis down")},
		func(w http.ResponseWriter, r *http.Request) {
			got = r.Header.Clone()
			w.WriteHeader(http.StatusOK)
		})

	if _, err := svc.CreatePayout(context.Background(), "wd-3", 1000, map[string]any{}); err != nil {
		t.Fatalf("a flag read failure must not fail the payout: %v", err)
	}
	if got.Get("X-Payment-Provider") != "midtrans" {
		t.Errorf("flag read failure must fall back to midtrans, got %q", got.Get("X-Payment-Provider"))
	}
}

func TestCreatePayoutFallsBackWithNilFlagReader(t *testing.T) {
	var got http.Header
	svc, _ := newService(t, nil, func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Clone()
		w.WriteHeader(http.StatusOK)
	})

	if _, err := svc.CreatePayout(context.Background(), "wd-4", 1000, map[string]any{}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Get("X-Payment-Provider") != "midtrans" {
		t.Errorf("nil flag reader must select midtrans, got %q", got.Get("X-Payment-Provider"))
	}
}

func TestCreatePayoutFailsOnGatewayRejection(t *testing.T) {
	// The money invariant: a rejected payout must be reported. Swallowing it
	// would mark the withdrawal paid while no money left.
	svc, _ := newService(t, nil, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"error":"insufficient balance"}`))
	})

	_, err := svc.CreatePayout(context.Background(), "wd-5", 9000, map[string]any{})
	if err == nil {
		t.Fatal("a 4xx from the gateway must be returned as an error, got nil")
	}
	if !strings.Contains(err.Error(), "insufficient balance") {
		t.Errorf("error should carry the gateway reason, got: %v", err)
	}
}

func TestCreatePayoutFailsOnTransportError(t *testing.T) {
	// Unreachable gateway is an error, not a silent success.
	svc := &DisbursementService{
		gatewayUrl: "http://127.0.0.1:1", // nothing listens here
		httpClient: &http.Client{},
	}
	if _, err := svc.CreatePayout(context.Background(), "wd-6", 1000, map[string]any{}); err == nil {
		t.Fatal("transport failure must be reported, got nil")
	}
}

func TestCreatePayoutSendsInternalKeyOnlyWhenConfigured(t *testing.T) {
	var got http.Header
	svc, _ := newService(t, nil, func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Clone()
		w.WriteHeader(http.StatusOK)
	})
	svc.internalAPIKey = "secret-key"

	if _, err := svc.CreatePayout(context.Background(), "wd-7", 1000, map[string]any{}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Get("X-Internal-Api-Key") != "secret-key" {
		t.Errorf("configured internal key must be sent, got %q", got.Get("X-Internal-Api-Key"))
	}
}

func TestCreatePayoutOmitsInternalKeyWhenEmpty(t *testing.T) {
	var got http.Header
	svc, _ := newService(t, nil, func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Clone()
		w.WriteHeader(http.StatusOK)
	})
	// internalAPIKey is empty by construction in newService.
	if _, err := svc.CreatePayout(context.Background(), "wd-8", 1000, map[string]any{}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if v, ok := got["X-Internal-Api-Key"]; ok {
		t.Errorf("empty internal key must not be sent, got %v", v)
	}
}
