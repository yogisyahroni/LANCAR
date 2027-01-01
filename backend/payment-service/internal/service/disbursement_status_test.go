package service

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"tembus/payment-service/internal/featureflags"
)

func TestCreatePayoutReportsPendingStatus(t *testing.T) {
	svc, _ := newService(t, nil, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"pending","reference_id":"ref-1"}`))
	})
	status, err := svc.CreatePayout(context.Background(), "wd-p1", 1000, map[string]any{
		"account_holder": "Budi", "account_number": "123", "bank_name": "BCA",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if status != PayoutStatusPending {
		t.Fatalf("status = %q, want pending", status)
	}
}

func TestCreatePayoutSelectsDokuAndRequiresExplicitCompleted(t *testing.T) {
	var gotProvider string
	t.Setenv("ACTIVE_PAYMENT_PROVIDER", "doku")
	svc, _ := newService(t, &stubFlagReader{flag: &featureflags.FeatureFlag{IsEnabled: false}},
		func(w http.ResponseWriter, r *http.Request) {
			gotProvider = r.Header.Get("X-Payment-Provider")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"status":"completed"}`))
		})
	status, err := svc.CreatePayout(context.Background(), "wd-p2", 1000, map[string]any{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if status != PayoutStatusCompleted {
		t.Fatalf("status = %q, want completed for explicit DOKU completed", status)
	}
	if gotProvider != "doku" {
		t.Fatalf("provider header = %q, want doku", gotProvider)
	}
}

func TestCreatePayoutDokuAmbiguousTwoHundredIsPending(t *testing.T) {
	t.Setenv("ACTIVE_PAYMENT_PROVIDER", "doku")
	for _, body := range []string{`{"success":true}`, `{}`, ``} {
		svc, _ := newService(t, &stubFlagReader{flag: &featureflags.FeatureFlag{IsEnabled: false}},
			func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(body))
			})
		status, err := svc.CreatePayout(context.Background(), "wd-amb", 1000, map[string]any{})
		if err != nil {
			t.Fatalf("body %q: unexpected error: %v", body, err)
		}
		if status != PayoutStatusPending {
			t.Fatalf("body %q: status = %q, want pending", body, status)
		}
	}
}

func TestCreatePayoutLegacyEmptyStatusStillCompletedForNonDoku(t *testing.T) {
	t.Setenv("ACTIVE_PAYMENT_PROVIDER", "")
	svc, _ := newService(t, &stubFlagReader{flag: &featureflags.FeatureFlag{IsEnabled: false}},
		func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"success":true}`))
		})
	status, err := svc.CreatePayout(context.Background(), "wd-legacy", 1000, map[string]any{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if status != PayoutStatusCompleted {
		t.Fatalf("status = %q, want completed for legacy midtrans body", status)
	}
}

func TestCreatePayoutTruncatedSuccessBodyIsPending(t *testing.T) {
	svc, _ := newService(t, nil, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Length", "100")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"pending"}`))
	})
	status, err := svc.CreatePayout(context.Background(), "wd-cut", 1000, map[string]any{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if status != PayoutStatusPending {
		t.Fatalf("status = %q, want pending on truncated 2xx body", status)
	}
}

func TestResolvePayoutOutcome(t *testing.T) {
	if got := resolvePayoutOutcome(PayoutStatusPending, nil); got != payoutOutcomePending {
		t.Fatalf("pending outcome = %v, want pending", got)
	}
	if got := resolvePayoutOutcome(PayoutStatusCompleted, nil); got != payoutOutcomeCompleted {
		t.Fatalf("completed outcome = %v, want completed", got)
	}
	if got := resolvePayoutOutcome("", nil); got != payoutOutcomeCompleted {
		t.Fatalf("legacy empty status outcome = %v, want completed", got)
	}
	if got := resolvePayoutOutcome("completed", context.DeadlineExceeded); got != payoutOutcomeReversed {
		t.Fatalf("error outcome = %v, want reversed", got)
	}
	if got := resolvePayoutOutcome(PayoutStatusPending, context.DeadlineExceeded); got != payoutOutcomeReversed {
		t.Fatalf("error must win over pending, got %v", got)
	}
}

func TestCreatePayoutPersistsDokuContextFields(t *testing.T) {
	var body map[string]any
	svc, _ := newService(t, nil, func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.WriteHeader(http.StatusOK)
	})
	_, err := svc.CreatePayout(context.Background(), "wd-p3", 1000, map[string]any{
		"account_holder": "Budi", "account_number": "123", "bank_name": "BCA",
		"beneficiary_phone": "081234567890", "channel_code": "11", "currency": "IDR",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if body["BeneficiaryPhone"] != "081234567890" || body["ChannelCode"] != "11" || body["Currency"] != "IDR" {
		t.Fatalf("optional DOKU fields missing: %+v", body)
	}
}
