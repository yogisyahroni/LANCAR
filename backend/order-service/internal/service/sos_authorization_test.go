package service

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"tembus/order-service/internal/domain"
)

// sosOwnershipRepo is a minimal SOS repository: just enough to drive the
// ownership checks, with the incident's helper roster under the test's control.
type sosOwnershipRepo struct {
	domain.SosRepository

	incident      *domain.SosIncident
	helpers       []domain.SosHelper
	statusUpdates []string
	resolved      bool
	reported      []string
	tamperMarked  bool
	suspended     int
}

func (r *sosOwnershipRepo) GetIncidentByID(context.Context, uuid.UUID) (*domain.SosIncident, error) {
	cp := *r.incident
	return &cp, nil
}

func (r *sosOwnershipRepo) GetHelpersByIncident(context.Context, uuid.UUID) ([]domain.SosHelper, error) {
	return r.helpers, nil
}

func (r *sosOwnershipRepo) UpdateIncident(context.Context, *domain.SosIncident) error {
	r.resolved = true
	return nil
}

func (r *sosOwnershipRepo) UpdateHelperStatus(_ context.Context, _, _ uuid.UUID, status string) error {
	r.statusUpdates = append(r.statusUpdates, status)
	return nil
}

func (r *sosOwnershipRepo) GetUserIDByCourierProfileID(context.Context, uuid.UUID) (uuid.UUID, error) {
	return uuid.Nil, errNoRecipient
}

func (r *sosOwnershipRepo) UpdateHelperReport(_ context.Context, _, _ uuid.UUID, verdict, _ string) error {
	r.reported = append(r.reported, verdict)
	return nil
}

func (r *sosOwnershipRepo) MarkAsTampered(context.Context, uuid.UUID) error {
	r.tamperMarked = true
	return nil
}

func (r *sosOwnershipRepo) SuspendCourier(context.Context, uuid.UUID, time.Duration) error {
	r.suspended++
	return nil
}

type recipientError struct{}

func (recipientError) Error() string { return "no recipient" }

var errNoRecipient = recipientError{}

// TestArriveAtSOSRejectsANonHelper pins the rule that only a courier who actually
// took the incident can resolve it.
//
// ArriveAtSOS used to fetch the incident by ID, check that it was not already
// resolved, and then set it to resolved - without ever asking whether the caller
// was one of that incident's helpers (sos_service.go:494-517). Any authenticated
// courier who knew or guessed an incident UUID could close someone else's SOS:
// the victim's emergency ends silently, other responding couriers are told by push
// that help arrived, and the resolution is attributed to a stranger. On a safety
// feature that is the whole value of the feature gone.
func TestArriveAtSOSRejectsANonHelper(t *testing.T) {
	incidentID := uuid.New()
	victim := uuid.New()
	actualHelper := uuid.New()
	stranger := uuid.New()

	repo := &sosOwnershipRepo{
		incident: &domain.SosIncident{
			ID:              incidentID,
			VictimCourierID: victim,
			Status:          domain.SosStatusAccepted,
		},
		helpers: []domain.SosHelper{
			{IncidentID: incidentID, HelperCourierID: actualHelper, Status: "ACCEPTED"},
		},
	}
	svc := NewSosService(repo, nil, nil)

	err := svc.ArriveAtSOS(context.Background(), domain.SosArriveRequest{
		IncidentID: incidentID,
		HelperID:   stranger,
	})

	if err == nil {
		t.Fatal("a courier who never accepted this incident resolved it")
	}
	if repo.resolved {
		t.Fatalf("incident was marked resolved by a stranger (status updates: %v)", repo.statusUpdates)
	}
}

// TestArriveAtSOSAcceptsTheActualHelper is the other half: the guard must not be
// so broad that it blocks the courier who is genuinely on the incident. Without
// this, a fix that simply rejected everyone would pass the test above.
func TestArriveAtSOSAcceptsTheActualHelper(t *testing.T) {
	incidentID := uuid.New()
	victim := uuid.New()
	actualHelper := uuid.New()

	repo := &sosOwnershipRepo{
		incident: &domain.SosIncident{
			ID:              incidentID,
			VictimCourierID: victim,
			Status:          domain.SosStatusAccepted,
		},
		helpers: []domain.SosHelper{
			{IncidentID: incidentID, HelperCourierID: actualHelper, Status: "ACCEPTED"},
		},
	}
	svc := NewSosService(repo, nil, nil)

	if err := svc.ArriveAtSOS(context.Background(), domain.SosArriveRequest{
		IncidentID: incidentID,
		HelperID:   actualHelper,
	}); err != nil {
		t.Fatalf("the actual helper was refused: %v", err)
	}
	if !repo.resolved {
		t.Fatal("incident was not resolved by its actual helper")
	}
}

// TestSubmitHelperReportRejectsANonHelper: the consensus that decides whether an
// SOS was a prank is built from helper reports. If a stranger can file one, they
// can push the vote towards whichever outcome they want on an incident they have
// nothing to do with - and the report is attributed to a courier who never went.
func TestSubmitHelperReportRejectsANonHelper(t *testing.T) {
	incidentID := uuid.New()
	victim := uuid.New()
	actualHelper := uuid.New()

	repo := &sosOwnershipRepo{
		incident: &domain.SosIncident{
			ID:              incidentID,
			VictimCourierID: victim,
			Status:          domain.SosStatusAccepted,
		},
		helpers: []domain.SosHelper{
			{IncidentID: incidentID, HelperCourierID: actualHelper, Status: "ACCEPTED"},
		},
	}
	svc := NewSosService(repo, nil, nil)

	err := svc.SubmitHelperReport(context.Background(), domain.SosSubmitReportRequest{
		IncidentID: incidentID,
		HelperID:   uuid.New(), // not on this incident
		Verdict:    "REAL",
		PhotoURL:   "https://example.test/photo.jpg",
	})

	if err == nil {
		t.Fatal("a stranger filed a helper report on someone else's incident")
	}
	if len(repo.reported) != 0 {
		t.Fatalf("report was stored for a non-helper: %v", repo.reported)
	}
}

// TestMarkAsTamperedRejectsANonVictim: tamper marking suspends the caller's own
// account for three days and flags the incident. Without a victim check, any
// courier could mark someone else's incident as GPS tampering - and the target
// incident is left flagged while an uninvolved account is what actually gets
// suspended.
func TestMarkAsTamperedRejectsANonVictim(t *testing.T) {
	incidentID := uuid.New()
	victim := uuid.New()

	repo := &sosOwnershipRepo{
		incident: &domain.SosIncident{
			ID:              incidentID,
			VictimCourierID: victim,
			Status:          domain.SosStatusAccepted,
		},
	}
	svc := NewSosService(repo, nil, nil)

	err := svc.MarkAsTampered(context.Background(), domain.SosTamperRequest{
		IncidentID: incidentID,
		VictimID:   uuid.New(), // not the victim of this incident
	})

	if err == nil {
		t.Fatal("a non-victim marked someone else's incident as tampered")
	}
	if repo.tamperMarked {
		t.Fatal("incident was flagged as tampered by a non-victim")
	}
	if repo.suspended != 0 {
		t.Fatalf("courier was suspended for tampering without being the victim (%d times)", repo.suspended)
	}
}
