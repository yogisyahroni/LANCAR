package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/service"
)

// ADR 0004: the graduated response ladder runs inside the GPS ping hot path.
//
// The 2026-12-13 load test found the ladder issuing three separate COUNT(*)
// statements per violation (top statement in pg_stat_statements: 36.480 calls,
// 15,83 ms mean, 577 s of database time). These tests pin the two properties
// that make the single-query replacement safe:
//   - one violation costs exactly one window query, not three;
//   - the ladder arithmetic and thresholds are unchanged.

type antiFakeRepoStub struct {
	counts     domain.ViolationWindowCounts
	countErr   error
	countCalls int
	inserted   []domain.GPSViolationEvent
	insertErr  error
}

func (s *antiFakeRepoStub) InsertViolation(_ context.Context, event domain.GPSViolationEvent) error {
	if s.insertErr != nil {
		return s.insertErr
	}
	s.inserted = append(s.inserted, event)
	return nil
}

func (s *antiFakeRepoStub) CountViolationsInWindows(context.Context, uuid.UUID, time.Time) (domain.ViolationWindowCounts, error) {
	s.countCalls++
	return s.counts, s.countErr
}

func (s *antiFakeRepoStub) GetRecentViolations(context.Context, uuid.UUID, int) ([]domain.GPSViolationEvent, error) {
	return nil, nil
}

func suspiciousTelemetry() domain.GPSIntegrityTelemetry {
	return domain.GPSIntegrityTelemetry{RiskScore: 0.82, RiskLevel: string(domain.RiskLevelSuspicious)}
}

func newAntiFakeService(repo domain.AntiFakeGPSRepository) domain.AntiFakeGPSService {
	return service.NewAntiFakeGPSService(repo, noopEventBus{})
}

// One violation must cost one window query. Three was the previous shape and it
// is what made the ladder the most expensive statement during the load test.
func TestEvaluateAndRespondCountsWindowsOncePerViolation(t *testing.T) {
	repo := &antiFakeRepoStub{counts: domain.ViolationWindowCounts{Last24H: 0, Last7D: 0, Last30D: 0}}
	svc := newAntiFakeService(repo)

	if _, err := svc.EvaluateAndRespond(context.Background(), uuid.New(), suspiciousTelemetry(), -6.2, 106.8, "device-1"); err != nil {
		t.Fatalf("EvaluateAndRespond() error = %v", err)
	}

	if repo.countCalls != 1 {
		t.Fatalf("window count queries = %d, want 1 (three separate COUNT(*) calls were the defect)", repo.countCalls)
	}
	if len(repo.inserted) != 1 {
		t.Fatalf("inserted violations = %d, want 1", len(repo.inserted))
	}
}

// The current violation is counted before it is inserted, so it must be added
// exactly once. Adding zero understates the ladder; adding it twice suspends
// couriers a violation early.
func TestEvaluateAndRespondAddsCurrentViolationExactlyOnce(t *testing.T) {
	repo := &antiFakeRepoStub{counts: domain.ViolationWindowCounts{Last24H: 2, Last7D: 4, Last30D: 9}}
	svc := newAntiFakeService(repo)

	result, err := svc.EvaluateAndRespond(context.Background(), uuid.New(), suspiciousTelemetry(), -6.2, 106.8, "device-1")
	if err != nil {
		t.Fatalf("EvaluateAndRespond() error = %v", err)
	}

	if result.ViolationCount24H != 3 || result.ViolationCount7D != 5 || result.ViolationCount30D != 10 {
		t.Fatalf("counts = %d/%d/%d, want 3/5/10 (stored counts plus the current violation, once)",
			result.ViolationCount24H, result.ViolationCount7D, result.ViolationCount30D)
	}
	if result.Action != domain.ActionManualReview {
		t.Fatalf("action = %s, want MANUAL_REVIEW at 10 in 30 days", result.Action)
	}
}

// The thresholds are the contract with ops: 3/24h, 5/7d, 10/30d. The query
// change must not move them.
func TestEvaluateAndRespondKeepsGraduatedLadder(t *testing.T) {
	cases := []struct {
		name   string
		counts domain.ViolationWindowCounts
		want   domain.GraduatedAction
	}{
		{
			name:   "first violation is a warning",
			counts: domain.ViolationWindowCounts{},
			want:   domain.ActionWarning,
		},
		{
			name:   "third in 24h suspends one hour",
			counts: domain.ViolationWindowCounts{Last24H: 2},
			want:   domain.ActionTempSuspend1H,
		},
		{
			name:   "fifth in 7d suspends 24 hours",
			counts: domain.ViolationWindowCounts{Last24H: 0, Last7D: 4},
			want:   domain.ActionTempSuspend24H,
		},
		{
			name:   "tenth in 30d escalates to review",
			counts: domain.ViolationWindowCounts{Last30D: 9},
			want:   domain.ActionManualReview,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &antiFakeRepoStub{counts: tc.counts}
			svc := newAntiFakeService(repo)

			result, err := svc.EvaluateAndRespond(context.Background(), uuid.New(), suspiciousTelemetry(), -6.2, 106.8, "device-1")
			if err != nil {
				t.Fatalf("EvaluateAndRespond() error = %v", err)
			}
			if result.Action != tc.want {
				t.Fatalf("action = %s, want %s", result.Action, tc.want)
			}
		})
	}
}

// A clean fix must not touch the database at all: this is the common path at
// scale, and it is the one that must stay free.
func TestEvaluateAndRespondSkipsValidTelemetry(t *testing.T) {
	repo := &antiFakeRepoStub{}
	svc := newAntiFakeService(repo)

	result, err := svc.EvaluateAndRespond(context.Background(), uuid.New(),
		domain.GPSIntegrityTelemetry{RiskLevel: string(domain.RiskLevelValid)}, -6.2, 106.8, "device-1")
	if err != nil {
		t.Fatalf("EvaluateAndRespond() error = %v", err)
	}
	if result.Action != domain.ActionNone {
		t.Fatalf("action = %s, want NONE", result.Action)
	}
	if repo.countCalls != 0 || len(repo.inserted) != 0 {
		t.Fatalf("valid telemetry touched the database: counts=%d inserts=%d, want 0/0",
			repo.countCalls, len(repo.inserted))
	}
}

func TestEvaluateAndRespondSurfacesCountFailure(t *testing.T) {
	repo := &antiFakeRepoStub{countErr: errors.New("count failed")}
	svc := newAntiFakeService(repo)

	if _, err := svc.EvaluateAndRespond(context.Background(), uuid.New(), suspiciousTelemetry(), -6.2, 106.8, "device-1"); err == nil {
		t.Fatal("EvaluateAndRespond() error = nil, want the count failure surfaced")
	}
	if len(repo.inserted) != 0 {
		t.Fatalf("inserted %d violations after a failed count, want 0 (the ladder would have no basis)", len(repo.inserted))
	}
}
