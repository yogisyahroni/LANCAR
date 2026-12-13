package service_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"tembus/order-service/internal/domain"
)

// GPS ingest must refuse a fix that can never become valid.
//
// Before this guard, a payload with no timestamp became time.Time{} (Go's zero
// value) and was written as recorded_at = 0001-01-01. three such rows landed in
// courier_gps_logs_default, and a non-empty DEFAULT partition refuses every
// future ATTACH PARTITION - so ingest would have died at a month boundary.
//
// The policy itself is not new: domain.ClassifyGPSLocation already defined it.
// These tests pin that ingest actually applies it, and that the buffered sync
// path degrades gracefully instead of discarding a whole batch over one bad fix.

func fixWithTimestamp(ts time.Time) domain.GPSLocation {
	return domain.GPSLocation{Latitude: -6.20903, Longitude: 106.82043, Accuracy: 8, Timestamp: ts}
}

func TestUpdateLocationRejectsMissingTimestamp(t *testing.T) {
	repo := &trackingRepoStub{profileID: "profile-from-db"}
	svc := newTrackingServiceFor(repo)

	err := svc.UpdateLocation(context.Background(), domain.CourierLocationUpdate{
		CourierID: uuid.New(),
		Location:  fixWithTimestamp(time.Time{}),
	})

	if err == nil {
		t.Fatal("UpdateLocation() error = nil, want an undated fix rejected")
	}
	if !domain.IsInvalidGPSFix(err) {
		t.Fatalf("UpdateLocation() error = %v, want it to be an InvalidGPSFixError so the handler answers 400", err)
	}
	if repo.updateCalls != 0 || repo.geofenceCalls != 0 {
		t.Fatalf("rejected fix still reached the database: profile updates=%d geofence=%d", repo.updateCalls, repo.geofenceCalls)
	}
}

func TestUpdateLocationRejectsFutureTimestampBeyondSkew(t *testing.T) {
	repo := &trackingRepoStub{profileID: "profile-from-db"}
	svc := newTrackingServiceFor(repo)

	err := svc.UpdateLocation(context.Background(), domain.CourierLocationUpdate{
		CourierID: uuid.New(),
		Location:  fixWithTimestamp(time.Now().Add(2 * time.Hour)),
	})

	if !domain.IsInvalidGPSFix(err) {
		t.Fatalf("UpdateLocation() error = %v, want a fix 2h in the future rejected", err)
	}
	if repo.updateCalls != 0 {
		t.Fatalf("profile updates = %d, want 0", repo.updateCalls)
	}
}

// A phone that was offline uploads old fixes. Age is not a rejection reason:
// ClassifyGPSLocation reports those as stale, and the whole point of the sync
// endpoint is to accept them.
func TestUpdateLocationAcceptsStaleFix(t *testing.T) {
	repo := &trackingRepoStub{profileID: "profile-from-db"}
	svc := newTrackingServiceFor(repo)

	if err := svc.UpdateLocation(context.Background(), domain.CourierLocationUpdate{
		CourierID: uuid.New(),
		Location:  fixWithTimestamp(time.Now().Add(-6 * time.Hour)),
	}); err != nil {
		t.Fatalf("UpdateLocation() error = %v, want an offline-buffered fix accepted", err)
	}
	if repo.updateCalls != 1 {
		t.Fatalf("profile updates = %d, want 1", repo.updateCalls)
	}
}

// One unusable fix must not cost the rest of the batch. Dropping 19 good fixes to
// reject 1 bad one is worse than reporting the drop, which is why the response
// carries accepted and rejected counts.
func TestSyncLocationsKeepsValidFixesAndCountsRejected(t *testing.T) {
	courierID := uuid.New()
	now := time.Now()

	repo := &batchTrackingRepoStub{trackingRepoStub: &trackingRepoStub{profileID: "profile-from-db"}}
	svc := newTrackingServiceFor(repo)

	req := syncRequestOf(courierID,
		fixWithTimestamp(now.Add(-30*time.Second)),
		fixWithTimestamp(time.Time{}), // undated: unusable
		fixWithTimestamp(now.Add(-20*time.Second)),
	)

	result, err := svc.SyncLocations(context.Background(), req)
	if err != nil {
		t.Fatalf("SyncLocations() error = %v, want the batch accepted minus the bad fix", err)
	}
	if result.Accepted != 2 || result.Rejected != 1 {
		t.Fatalf("result = %d accepted / %d rejected, want 2/1", result.Accepted, result.Rejected)
	}
	if len(repo.batches) != 1 || len(repo.batches[0]) != 2 {
		t.Fatalf("persisted batches = %v, want one batch holding the 2 valid fixes", repo.batches)
	}
}

// A batch with nothing usable is a client error, not an empty 200. Answering 200
// would tell the phone its history was stored when nothing was.
func TestSyncLocationsRejectsBatchWhenEveryFixIsInvalid(t *testing.T) {
	repo := &batchTrackingRepoStub{trackingRepoStub: &trackingRepoStub{profileID: "profile-from-db"}}
	svc := newTrackingServiceFor(repo)

	result, err := svc.SyncLocations(context.Background(), syncRequestOf(uuid.New(),
		fixWithTimestamp(time.Time{}),
		fixWithTimestamp(time.Time{}),
	))

	if !domain.IsInvalidGPSFix(err) {
		t.Fatalf("SyncLocations() error = %v, want an InvalidGPSFixError", err)
	}
	if result.Accepted != 0 || result.Rejected != 2 {
		t.Fatalf("result = %d accepted / %d rejected, want 0/2", result.Accepted, result.Rejected)
	}
	if len(repo.batches) != 0 {
		t.Fatalf("persisted %d batches, want 0", len(repo.batches))
	}
}
