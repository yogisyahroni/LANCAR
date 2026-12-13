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

// RH-007 §5: ingest must publish the accepted fix into the Redis proximity index
// that dispatch reads through FindNearbyCouriers.
//
// These tests pin the two contracts that make that safe:
//   - the indexed id is the courier profile id resolved by the database, never
//     the mobile session's users.id, because dispatch resolves candidates from
//     courier_profiles.id;
//   - a Redis failure never costs a GPS fix that already reached the database.

type indexedFix struct {
	courierID string
	lat       float64
	lng       float64
}

type liveIndexRecorder struct {
	calls []indexedFix
	err   error
}

func (s *liveIndexRecorder) UpdateCourierLocation(_ context.Context, courierID string, lat, lng float64) error {
	s.calls = append(s.calls, indexedFix{courierID: courierID, lat: lat, lng: lng})
	return s.err
}

// trackingRepoStub implements only the methods UpdateLocation and SyncLocations
// reach; the rest of the interface stays nil via embedding.
type trackingRepoStub struct {
	domain.TrackingRepository
	profileID     string
	updateErr     error
	updateCalls   int
	lastLocation  domain.GPSLocation
	geofenceCalls int
}

func (s *trackingRepoStub) SaveGPSLog(context.Context, uuid.UUID, *uuid.UUID, domain.GPSLocation, bool, *domain.GPSIntegrityTelemetry) error {
	return nil
}

func (s *trackingRepoStub) UpdateCourierLocation(_ context.Context, _ uuid.UUID, loc domain.GPSLocation) (string, error) {
	s.updateCalls++
	s.lastLocation = loc
	return s.profileID, s.updateErr
}

func (s *trackingRepoStub) GetPreviousFix(context.Context, uuid.UUID) (*domain.GPSLocation, error) {
	return nil, nil
}

func (s *trackingRepoStub) GetLatestLocation(context.Context, uuid.UUID) (*domain.GPSLocation, error) {
	return nil, nil
}

func (s *trackingRepoStub) CheckGeofence(context.Context, uuid.UUID, float64, float64) (*domain.GeofenceCheckResult, error) {
	s.geofenceCalls++
	return &domain.GeofenceCheckResult{IsInsideZone: true}, nil
}

type noopEventBus struct{}

func (noopEventBus) Publish(context.Context, string, interface{}) error { return nil }

func (noopEventBus) Subscribe(context.Context, string) (<-chan string, error) {
	ch := make(chan string)
	return ch, nil
}

func newIndexingTrackingService(repo *trackingRepoStub, index domain.LiveCourierIndex) domain.TrackingService {
	// orderRepo, datalakePub and antiFake stay nil: with no order id the ride
	// safety path is skipped, and the datalake publish is guarded.
	return service.NewTrackingService(repo, nil, nil, noopEventBus{}, nil, nil, index)
}

func sampleFix() domain.CourierLocationUpdate {
	return domain.CourierLocationUpdate{
		CourierID: uuid.New(),
		Location: domain.GPSLocation{
			Latitude:  -6.20903,
			Longitude: 106.82043,
			Accuracy:  8,
			Timestamp: time.Now(),
		},
	}
}

// The index member must be the courier_profiles.id the database resolved, not
// the users.id that arrived with the mobile session.
func TestUpdateLocationIndexesResolvedCourierProfileID(t *testing.T) {
	repo := &trackingRepoStub{profileID: "profile-from-db"}
	index := &liveIndexRecorder{}
	svc := newIndexingTrackingService(repo, index)

	req := sampleFix()
	if err := svc.UpdateLocation(context.Background(), req); err != nil {
		t.Fatalf("UpdateLocation() error = %v", err)
	}

	if repo.updateCalls != 1 {
		t.Fatalf("profile update calls = %d, want 1", repo.updateCalls)
	}
	if len(index.calls) != 1 {
		t.Fatalf("live index writes = %d, want 1", len(index.calls))
	}
	got := index.calls[0]
	if got.courierID != "profile-from-db" {
		t.Fatalf("indexed member = %q, want the resolved profile id %q (a users.id here would make dispatch find nobody)",
			got.courierID, "profile-from-db")
	}
	if got.courierID == req.CourierID.String() {
		t.Fatal("indexed member is the session user id; dispatch searches by courier_profiles.id")
	}
	if got.lat != req.Location.Latitude || got.lng != req.Location.Longitude {
		t.Fatalf("indexed coords = %.5f/%.5f, want %.5f/%.5f",
			got.lat, got.lng, req.Location.Latitude, req.Location.Longitude)
	}
}

// A Redis outage must not turn into a lost fix: the row is already written and
// the next sample rewrites the index entry anyway.
func TestUpdateLocationSucceedsWhenLiveIndexFails(t *testing.T) {
	repo := &trackingRepoStub{profileID: "profile-from-db"}
	index := &liveIndexRecorder{err: errors.New("redis unavailable")}
	svc := newIndexingTrackingService(repo, index)

	if err := svc.UpdateLocation(context.Background(), sampleFix()); err != nil {
		t.Fatalf("UpdateLocation() error = %v, want nil when only the index write fails", err)
	}
	if len(index.calls) != 1 {
		t.Fatalf("live index attempts = %d, want 1", len(index.calls))
	}
	// The rest of the pipeline still ran.
	if repo.geofenceCalls != 1 {
		t.Fatalf("geofence checks = %d, want 1 (index failure must not abort ingest)", repo.geofenceCalls)
	}
}

// A session with no courier profile has no id to index. That is not an error and
// must not write an empty member, which would corrupt the geo set.
func TestUpdateLocationSkipsIndexWithoutProfileID(t *testing.T) {
	repo := &trackingRepoStub{profileID: ""}
	index := &liveIndexRecorder{}
	svc := newIndexingTrackingService(repo, index)

	if err := svc.UpdateLocation(context.Background(), sampleFix()); err != nil {
		t.Fatalf("UpdateLocation() error = %v", err)
	}
	if len(index.calls) != 0 {
		t.Fatalf("live index writes = %d, want 0 when the profile id is empty", len(index.calls))
	}
}

// The batched path must index too; a reconnecting phone uses it after an offline
// stretch and would otherwise stay invisible to dispatch.
func TestSyncLocationsIndexesLatestFix(t *testing.T) {
	repo := &trackingRepoStub{profileID: "profile-from-db"}
	index := &liveIndexRecorder{}
	svc := newIndexingTrackingService(repo, index)

	older := domain.GPSLocation{Latitude: -6.20000, Longitude: 106.80000, Timestamp: time.Now().Add(-2 * time.Minute)}
	newer := domain.GPSLocation{Latitude: -6.20903, Longitude: 106.82043, Timestamp: time.Now()}

	req := domain.CourierLocationSyncRequest{
		CourierID: uuid.New(),
		DeviceID:  "device-1",
		Locations: []domain.GPSLocation{older, newer},
	}
	if _, err := svc.SyncLocations(context.Background(), req); err != nil {
		t.Fatalf("SyncLocations() error = %v", err)
	}

	if len(index.calls) != 1 {
		t.Fatalf("live index writes = %d, want 1 (only the latest fix)", len(index.calls))
	}
	got := index.calls[0]
	if got.courierID != "profile-from-db" {
		t.Fatalf("indexed member = %q, want %q", got.courierID, "profile-from-db")
	}
	if got.lat != newer.Latitude || got.lng != newer.Longitude {
		t.Fatalf("indexed coords = %.5f/%.5f, want the newest fix %.5f/%.5f",
			got.lat, got.lng, newer.Latitude, newer.Longitude)
	}
}

// A nil index is the rollback path: ingest must behave exactly as before.
func TestUpdateLocationWorksWithoutLiveIndex(t *testing.T) {
	repo := &trackingRepoStub{profileID: "profile-from-db"}
	svc := newIndexingTrackingService(repo, nil)

	if err := svc.UpdateLocation(context.Background(), sampleFix()); err != nil {
		t.Fatalf("UpdateLocation() error = %v with a nil index", err)
	}
	if repo.updateCalls != 1 {
		t.Fatalf("profile update calls = %d, want 1", repo.updateCalls)
	}
}
