package service

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestDisburseToMerchantPendingDoesNotCompleteOrFail(t *testing.T) {
	var completed, failed atomic.Int32
	repo := &countSettlementRepo{stubSettlementRepo: stubSettlementRepo{bankInfo: verifiedBankInfo()},
		completed: &completed, failed: &failed}
	notif := &stubSettlementNotif{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"pending","reference_id":"ref-1"}`))
	}))
	defer server.Close()

	svc := &merchantSettlementService{
		repo:            repo,
		configRepo:      &stubSettlementConfig{},
		notificationSvc: notif,
		gatewayURL:      server.URL,
		httpClient:      &http.Client{Timeout: 5 * time.Second},
	}
	if err := svc.disburseToMerchant(context.Background(), settlementFor(uuid.New()), 3, 1); err != nil {
		t.Fatalf("pending payout must not return an error: %v", err)
	}
	if completed.Load() != 0 {
		t.Fatal("pending payout must not mark settlement COMPLETED")
	}
	if failed.Load() != 0 || repo.requeue != 0 {
		t.Fatal("pending payout must not mark failed or requeue (double-pay risk)")
	}
	if notif.sent != 0 {
		t.Fatal("pending payout must not notify merchant that funds arrived")
	}
}

type failingReadCloser struct{}

func (failingReadCloser) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }
func (failingReadCloser) Close() error             { return nil }

func TestSettlementPayoutPendingReadsStatus(t *testing.T) {
	body := func(raw string) *http.Response {
		return &http.Response{Body: io.NopCloser(strings.NewReader(raw))}
	}
	cases := []struct {
		name string
		resp *http.Response
		want bool
	}{
		{"explicit pending", body(`{"status":"pending"}`), true},
		{"uppercase pending", body(`{"status":" PENDING "}`), true},
		{"completed", body(`{"status":"completed"}`), false},
		{"legacy success", body(`{"success":true}`), false},
		{"empty body", body(""), false},
		{"malformed body", body("{"), false},
		{"nil response", nil, false},
		{"read error", &http.Response{Body: failingReadCloser{}}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := settlementPayoutPending(tc.resp); got != tc.want {
				t.Fatalf("settlementPayoutPending = %v, want %v", got, tc.want)
			}
		})
	}
}

// countSettlementRepo wraps the shared stub to observe failure paths too.
type countSettlementRepo struct {
	stubSettlementRepo
	completed *atomic.Int32
	failed    *atomic.Int32
}

func (c *countSettlementRepo) UpdateCompleted(ctx context.Context, id uuid.UUID, ref string) error {
	c.completed.Add(1)
	return c.stubSettlementRepo.UpdateCompleted(ctx, id, ref)
}

func (c *countSettlementRepo) UpdateFailed(ctx context.Context, id uuid.UUID, reason string) error {
	c.failed.Add(1)
	return c.stubSettlementRepo.UpdateFailed(ctx, id, reason)
}

func (c *countSettlementRepo) RequeueForRetry(ctx context.Context, id uuid.UUID, at time.Time) error {
	return c.stubSettlementRepo.RequeueForRetry(ctx, id, at)
}
