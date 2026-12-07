package domain

import (
	"errors"
	"strings"
	"testing"
)

// RISK-REM-R2 contract tests: the enqueue request must enforce the bounds
// declared in internal/api/contract.yaml. Fail-closed on every violation.

func validEnqueueRequest() EnqueueRequest {
	return EnqueueRequest{
		IdempotencyKey: "idem-1234567890",
		UserID:         "11111111-1111-4111-8111-111111111111",
		Channel:        "push",
		Purpose:        "order",
		Title:          "Order diterima kurir",
		Body:           "Kurir sedang menuju lokasi pickup",
	}
}

func TestEnqueueRequestAcceptsValidInput(t *testing.T) {
	if err := validEnqueueRequest().Validate(); err != nil {
		t.Fatalf("valid request must pass: %v", err)
	}
}

func TestEnqueueRequestRejectsContractViolations(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(r *EnqueueRequest)
	}{
		{"short_idempotency_key", func(r *EnqueueRequest) { r.IdempotencyKey = "short" }},
		{"empty_user_id", func(r *EnqueueRequest) { r.UserID = " " }},
		{"long_user_id", func(r *EnqueueRequest) { r.UserID = strings.Repeat("u", 65) }},
		{"bad_channel", func(r *EnqueueRequest) { r.Channel = "sms" }},
		{"bad_purpose", func(r *EnqueueRequest) { r.Purpose = "marketing" }},
		{"empty_title", func(r *EnqueueRequest) { r.Title = " " }},
		{"long_title", func(r *EnqueueRequest) { r.Title = strings.Repeat("t", 201) }},
		{"html_in_title", func(r *EnqueueRequest) { r.Title = "<script>alert(1)</script>" }},
		{"long_body", func(r *EnqueueRequest) { r.Body = strings.Repeat("b", 1001) }},
		{"html_in_body", func(r *EnqueueRequest) { r.Body = "line <b>bold</b>" }},
		{"long_correlation_id", func(r *EnqueueRequest) { r.CorrelationID = strings.Repeat("c", 65) }},
		{"long_deep_link", func(r *EnqueueRequest) { r.DeepLink = strings.Repeat("d", 513) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := validEnqueueRequest()
			tc.mutate(&r)
			if err := r.Validate(); !errors.Is(err, ErrInvalidRequest) {
				t.Fatalf("%s must fail closed with ErrInvalidRequest, got %v", tc.name, err)
			}
		})
	}
}

func TestIsValidStatus(t *testing.T) {
	for _, s := range []string{"pending", "sent", "read", "failed"} {
		if !IsValidStatus(s) {
			t.Fatalf("status %q must be valid", s)
		}
	}
	if IsValidStatus("queued") {
		t.Fatal("unknown status must be invalid")
	}
}
