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

// ADR 0004 D2: a buffered sync batch must reach the audit trail as one batched
// write per chunk, and every point must survive it.
//
// These tests pin three contracts that make the batching safe:
//   - the batched writer receives every point, in the order the phone sent them;
//   - a repository without the batched capability still persists every point
//     through the per-point fallback;
//   - a failed batch write surfaces as an error instead of silently losing fixes
//     (the loop this replaced logged and continued, which produced audit trails
//     with invisible holes).

// batchTrackingRepoStub records batched writes and implements GPSLogBatchWriter.
type batchTrackingRepoStub struct {
	*trackingRepoStub
	batches  [][]domain.GPSLogEntry
	batchErr error
	// singleSaves counts any per-point write that leaked through the fallback.
	singleSaves int
}

func (s *batchTrackingRepoStub) SaveGPSLogBatch(_ context.Context, _ uuid.UUID, entries []domain.GPSLogEntry) error {
	if s.batchErr != nil {
		return s.batchErr
	}
	// Copy: callers must not be able to mutate what was written.
	batch := make([]domain.GPSLogEntry, len(entries))
	copy(batch, entries)
	s.batches = append(s.batches, batch)
	return nil
}

func (s *batchTrackingRepoStub) SaveGPSLog(context.Context, uuid.UUID, *uuid.UUID, domain.GPSLocation, bool, *domain.GPSIntegrityTelemetry) error {
	s.singleSaves++
	return nil
}

// perPointTrackingRepoStub implements only TrackingRepository (no batch writer),
// which is what a mock or an alternative backend looks like.
type perPointTrackingRepoStub struct {
	*trackingRepoStub
	saves []domain.GPSLocation
}

func (s *perPointTrackingRepoStub) SaveGPSLog(_ context.Context, _ uuid.UUID, _ *uuid.UUID, loc domain.GPSLocation, _ bool, _ *domain.GPSIntegrityTelemetry) error {
	s.saves = append(s.saves, loc)
	return nil
}

func newTrackingServiceFor(repo domain.TrackingRepository) domain.TrackingService {
	return service.NewTrackingService(repo, nil, nil, noopEventBus{}, nil, nil, nil)
}

func syncRequestOf(courierID uuid.UUID, points ...domain.GPSLocation) domain.CourierLocationSyncRequest {
	return domain.CourierLocationSyncRequest{
		CourierID: courierID,
		DeviceID:  "device-batch",
		Locations: points,
	}
}

func TestSyncLocationsWritesOneBatchForAllPoints(t *testing.T) {
	courierID := uuid.New()
	base := time.Now().Add(-time.Minute)
	points := []domain.GPSLocation{
		{Latitude: -6.200000, Longitude: 106.800000, Timestamp: base},
		{Latitude: -6.205000, Longitude: 106.810000, Timestamp: base.Add(10 * time.Second)},
		{Latitude: -6.209030, Longitude: 106.820430, Timestamp: base.Add(20 * time.Second)},
	}

	repo := &batchTrackingRepoStub{trackingRepoStub: &trackingRepoStub{profileID: "profile-from-db"}}
	svc := newTrackingServiceFor(repo)

	if _, err := svc.SyncLocations(context.Background(), syncRequestOf(courierID, points...)); err != nil {
		t.Fatalf("SyncLocations() error = %v", err)
	}

	if len(repo.batches) != 1 {
		t.Fatalf("batch writes = %d, want exactly 1 for %d points", len(repo.batches), len(points))
	}
	if repo.singleSaves != 0 {
		t.Fatalf("per-point writes = %d, want 0 when the batched writer is available", repo.singleSaves)
	}
	if got := len(repo.batches[0]); got != len(points) {
		t.Fatalf("points in batch = %d, want %d (batching must not drop a fix)", got, len(points))
	}
	for i, want := range points {
		got := repo.batches[0][i].Location
		if got.Latitude != want.Latitude || got.Longitude != want.Longitude {
			t.Fatalf("point %d = %.6f/%.6f, want %.6f/%.6f in arrival order",
				i, got.Latitude, got.Longitude, want.Latitude, want.Longitude)
		}
	}
}

func TestSyncLocationsFallsBackToPerPointWrites(t *testing.T) {
	courierID := uuid.New()
	points := []domain.GPSLocation{
		{Latitude: -6.200000, Longitude: 106.800000, Timestamp: time.Now().Add(-20 * time.Second)},
		{Latitude: -6.209030, Longitude: 106.820430, Timestamp: time.Now()},
	}

	repo := &perPointTrackingRepoStub{trackingRepoStub: &trackingRepoStub{profileID: "profile-from-db"}}
	svc := newTrackingServiceFor(repo)

	if _, err := svc.SyncLocations(context.Background(), syncRequestOf(courierID, points...)); err != nil {
		t.Fatalf("SyncLocations() error = %v", err)
	}
	if got := len(repo.saves); got != len(points) {
		t.Fatalf("per-point writes = %d, want %d", got, len(points))
	}
}

func TestSyncLocationsSurfacesBatchFailure(t *testing.T) {
	repo := &batchTrackingRepoStub{
		trackingRepoStub: &trackingRepoStub{profileID: "profile-from-db"},
		batchErr:         errors.New("insert failed"),
	}
	svc := newTrackingServiceFor(repo)

	_, err := svc.SyncLocations(context.Background(), syncRequestOf(uuid.New(),
		domain.GPSLocation{Latitude: -6.2, Longitude: 106.8, Timestamp: time.Now()}))
	if err == nil {
		t.Fatal("SyncLocations() error = nil, want the batch failure surfaced instead of a silently dropped fix")
	}
	if !errors.Is(err, repo.batchErr) {
		t.Fatalf("SyncLocations() error = %v, want it to wrap %v", err, repo.batchErr)
	}
	// The heavy state update must not run on top of a trail that failed to land.
	if repo.updateCalls != 0 {
		t.Fatalf("profile updates = %d, want 0 after a failed trail write", repo.updateCalls)
	}
}
