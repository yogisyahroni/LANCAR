package service

import (
	"context"
	"log"
	"strconv"
	"time"

	"tembus/order-service/internal/domain"
)

// LEG-2026-001 decision 4.2: the nightly leg reconciliation. The service
// decides what a report means — clean is silence, findings are an ops alert —
// and the worker only supplies the clock.
type LegReconciliationRepo interface {
	Reconcile(ctx context.Context) (domain.LegReconciliationReport, error)
}

type LegAlertSender interface {
	Send(ctx context.Context, req domain.NotificationRequest) error
}

// LegReconciliationService depends only on the one notification method it
// needs; the full NotificationService satisfies this, and tests get an honest
// one-method fake instead of a stub of six.
type LegReconciliationService struct {
	repo            LegReconciliationRepo
	notificationSvc LegAlertSender
	alertUserID     string // admin user id from env; empty means log-only
}

func NewLegReconciliationService(repo LegReconciliationRepo, notificationSvc LegAlertSender, alertUserID string) *LegReconciliationService {
	return &LegReconciliationService{repo: repo, notificationSvc: notificationSvc, alertUserID: alertUserID}
}

// Run sweeps once, logs the result at the severity the findings deserve, and
// (when an alert user is configured) pushes one notification per dirty sweep.
// It never fails the caller on a notification error: alerting is best-effort,
// the log line is the durable record.
func (s *LegReconciliationService) Run(ctx context.Context) (domain.LegReconciliationReport, error) {
	report, err := s.repo.Reconcile(ctx)
	if err != nil {
		log.Printf("[LEG-RECON] ERROR sweep failed: %v", err)
		return domain.LegReconciliationReport{}, err
	}

	if report.IsClean() {
		log.Printf("[LEG-RECON] clean: all invariants hold outside the trigger window (checked %s)",
			report.CheckedAt.Format(time.RFC3339))
		return report, nil
	}

	log.Printf("[LEG-RECON] ERROR dirty: orders_without_leg=%d assigned_legs_without_courier=%d status_drift=%d samples=%v %v %v (checked %s)",
		report.ActiveOrdersWithoutLeg.Count,
		report.AssignedLegsWithoutCourier.Count,
		report.StatusDrift.Count,
		report.ActiveOrdersWithoutLeg.SampleIDs,
		report.AssignedLegsWithoutCourier.SampleIDs,
		report.StatusDrift.SampleIDs,
		report.CheckedAt.Format(time.RFC3339))

	if s.alertUserID == "" || s.notificationSvc == nil {
		return report, nil
	}
	if err := s.notificationSvc.Send(ctx, domain.NotificationRequest{
		UserID:  s.alertUserID,
		Title:   "LEG-2026-001 reconciliation findings",
		Message: "Nightly leg sweep found dirty rows the lifecycle triggers cannot see; see the [LEG-RECON] log lines for samples.",
		Channel: domain.ChannelWebSocket,
		Data: map[string]string{
			"orders_without_leg":            strconv.Itoa(report.ActiveOrdersWithoutLeg.Count),
			"assigned_legs_without_courier": strconv.Itoa(report.AssignedLegsWithoutCourier.Count),
			"status_drift":                  strconv.Itoa(report.StatusDrift.Count),
		},
	}); err != nil {
		log.Printf("[LEG-RECON] ERROR alert notification failed: %v", err)
	}
	return report, nil
}
