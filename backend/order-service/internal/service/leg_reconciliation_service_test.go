package service

import (
	"context"
	"errors"
	"testing"

	"tembus/order-service/internal/domain"
)

type fakeLegReconRepo struct {
	report domain.LegReconciliationReport
	err    error
}

func (f *fakeLegReconRepo) Reconcile(ctx context.Context) (domain.LegReconciliationReport, error) {
	return f.report, f.err
}

type fakeLegReconNotifier struct {
	requests []domain.NotificationRequest
	fail     bool
}

func (f *fakeLegReconNotifier) Send(ctx context.Context, req domain.NotificationRequest) error {
	if f.fail {
		return errors.New("provider down")
	}
	f.requests = append(f.requests, req)
	return nil
}

func finding(count int, ids ...string) domain.LegReconciliationFinding {
	return domain.LegReconciliationFinding{Count: count, SampleIDs: ids}
}

func TestLegReconciliationCleanSweepIsSilent(t *testing.T) {
	repo := &fakeLegReconRepo{report: domain.LegReconciliationReport{
		ActiveOrdersWithoutLeg:     finding(0),
		AssignedLegsWithoutCourier: finding(0),
		StatusDrift:                finding(0),
	}}
	notifier := &fakeLegReconNotifier{}
	svc := NewLegReconciliationService(repo, notifier, "admin-user")

	report, err := svc.Run(context.Background())
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if !report.IsClean() {
		t.Fatal("expected clean report")
	}
	if len(notifier.requests) != 0 {
		t.Fatalf("clean sweep must not alert, got %d notifications", len(notifier.requests))
	}
}

func TestLegReconciliationDirtySweepAlertsConfiguredAdmin(t *testing.T) {
	repo := &fakeLegReconRepo{report: domain.LegReconciliationReport{
		ActiveOrdersWithoutLeg:     finding(3, "o1", "o2", "o3"),
		AssignedLegsWithoutCourier: finding(0),
		StatusDrift:                finding(1, "o4"),
	}}
	notifier := &fakeLegReconNotifier{}
	svc := NewLegReconciliationService(repo, notifier, "admin-user")

	report, err := svc.Run(context.Background())
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if report.IsClean() {
		t.Fatal("expected dirty report")
	}
	if len(notifier.requests) != 1 {
		t.Fatalf("dirty sweep must alert exactly once, got %d", len(notifier.requests))
	}
	req := notifier.requests[0]
	if req.UserID != "admin-user" {
		t.Fatalf("alert went to %q, want admin-user", req.UserID)
	}
	if req.Data["orders_without_leg"] != "3" || req.Data["status_drift"] != "1" {
		t.Fatalf("alert payload wrong: %v", req.Data)
	}
}

func TestLegReconciliationWithoutAlertUserStaysLogOnly(t *testing.T) {
	repo := &fakeLegReconRepo{report: domain.LegReconciliationReport{
		ActiveOrdersWithoutLeg: finding(2, "o1", "o2"),
	}}
	notifier := &fakeLegReconNotifier{}
	svc := NewLegReconciliationService(repo, notifier, "")

	if _, err := svc.Run(context.Background()); err != nil {
		t.Fatalf("run: %v", err)
	}
	if len(notifier.requests) != 0 {
		t.Fatalf("no alert user configured; must not send, got %d", len(notifier.requests))
	}
}

func TestLegReconciliationNotificationFailureDoesNotFailSweep(t *testing.T) {
	repo := &fakeLegReconRepo{report: domain.LegReconciliationReport{
		StatusDrift: finding(1, "o1"),
	}}
	notifier := &fakeLegReconNotifier{fail: true}
	svc := NewLegReconciliationService(repo, notifier, "admin-user")

	report, err := svc.Run(context.Background())
	if err != nil {
		t.Fatalf("notification failure must not fail the sweep, got: %v", err)
	}
	if report.StatusDrift.Count != 1 {
		t.Fatalf("report lost its findings: %+v", report)
	}
}

func TestLegReconciliationRepoErrorPropagates(t *testing.T) {
	repo := &fakeLegReconRepo{err: errors.New("replica down")}
	svc := NewLegReconciliationService(repo, nil, "admin-user")

	if _, err := svc.Run(context.Background()); err == nil {
		t.Fatal("repo error must propagate to the worker")
	}
}
