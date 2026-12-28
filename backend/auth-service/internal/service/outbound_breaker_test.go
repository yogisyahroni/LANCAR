package service

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"tembus/pkg/resilience"
)

func TestS3BreakerOpensAndSkipsOutboundCalls(t *testing.T) {
	prev := s3Breaker
	s3Breaker = resilience.NewCircuitBreaker(resilience.BreakerOptions{
		Name: "s3_storage", FailureThreshold: 2, SuccessThreshold: 2, OpenTimeout: 20 * time.Millisecond,
	})
	t.Cleanup(func() { s3Breaker = prev })

	client := s3.New(s3.Options{Region: "us-east-1", Credentials: aws.AnonymousCredentials{}})
	storage := &S3Storage{client: client, bucket: "test-bucket", region: "us-east-1"}

	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	for i := 0; i < 2; i++ {
		if _, err := storage.Save(cancelled, "a.jpg", strings.NewReader("x")); err == nil {
			t.Fatalf("call %d: expected upload failure", i)
		}
	}
	if s3Breaker.State() != "open" {
		t.Fatalf("expected breaker open after 2 failures, got %s", s3Breaker.State())
	}
	_, err := storage.Save(context.Background(), "a.jpg", strings.NewReader("x"))
	if err == nil || !strings.Contains(err.Error(), "circuit open") {
		t.Fatalf("expected circuit-open error before any S3 call, got %v", err)
	}

	time.Sleep(30 * time.Millisecond)
	for i := 0; i < 2; i++ {
		if allowErr := s3Breaker.Allow(); allowErr != nil {
			t.Fatalf("expected recovery probe %d allowed, got %v", i, allowErr)
		}
		recordS3Outcome(nil)
	}
	if s3Breaker.State() != "closed" {
		t.Fatalf("expected breaker closed after successful probes, got %s", s3Breaker.State())
	}
}

func TestSMTPBreakerOpensAndSkipsOutboundCalls(t *testing.T) {
	prev := smtpBreaker
	smtpBreaker = resilience.NewCircuitBreaker(resilience.BreakerOptions{
		Name: "smtp_email", FailureThreshold: 2, SuccessThreshold: 2, OpenTimeout: 20 * time.Millisecond,
	})
	t.Cleanup(func() { smtpBreaker = prev })

	var calls atomic.Int32
	var fail atomic.Bool
	fail.Store(true)
	svc := &smtpEmailService{
		host: "smtp.test", port: "25", fromAddr: "noreply@tembus.id",
		send: func(_, _, _, _, _ string, _ []string, _ []byte) error {
			calls.Add(1)
			if fail.Load() {
				return errors.New("smtp unavailable")
			}
			return nil
		},
	}

	for i := 0; i < 2; i++ {
		if err := svc.SendPasswordResetOTP("user@example.com", "123456"); err == nil {
			t.Fatalf("call %d: expected send failure", i)
		}
	}
	if smtpBreaker.State() != "open" {
		t.Fatalf("expected breaker open after 2 failures, got %s", smtpBreaker.State())
	}
	before := calls.Load()
	if err := svc.SendPasswordResetOTP("user@example.com", "123456"); err == nil {
		t.Fatal("expected circuit-open error")
	}
	if got := calls.Load(); got != before {
		t.Fatalf("expected no outbound SMTP while open, calls %d -> %d", before, got)
	}

	fail.Store(false)
	time.Sleep(30 * time.Millisecond)
	for i := 0; i < 2; i++ {
		if err := svc.SendPasswordResetOTP("user@example.com", "123456"); err != nil {
			t.Fatalf("recovery call %d failed: %v", i, err)
		}
	}
	if smtpBreaker.State() != "closed" {
		t.Fatalf("expected breaker closed after successful probes, got %s", smtpBreaker.State())
	}
}
