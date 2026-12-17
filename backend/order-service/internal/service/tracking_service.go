package service

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"tembus/order-service/internal/domain"

	"os"
	"strings"
)

type TrackingServiceImpl struct {
	repo              domain.TrackingRepository
	orderRepo         domain.OrderRepository
	eventRepo         domain.OrderEventRepository
	eventBus          domain.EventBus
	datalakePub       domain.GPSDatalakePublisher
	antiFake          domain.AntiFakeGPSService
	liveIndex         domain.LiveCourierIndex
	rideSafetyEnabled bool
}

// NewTrackingService wires the ingest pipeline. liveIndex may be nil; that
// disables only the Redis proximity index, not ingest itself.
func NewTrackingService(repo domain.TrackingRepository, orderRepo domain.OrderRepository, eventRepo domain.OrderEventRepository, eventBus domain.EventBus, datalakePub domain.GPSDatalakePublisher, antiFake domain.AntiFakeGPSService, liveIndex domain.LiveCourierIndex) domain.TrackingService {
	// RH-011: the ride safety monitor is on by default and can be disabled
	// with RIDE_SAFETY_MONITOR=off for incident rollback.
	rideSafetyEnabled := strings.ToLower(strings.TrimSpace(os.Getenv("RIDE_SAFETY_MONITOR"))) != "off"
	return &TrackingServiceImpl{
		repo:              repo,
		orderRepo:         orderRepo,
		eventRepo:         eventRepo,
		eventBus:          eventBus,
		datalakePub:       datalakePub,
		antiFake:          antiFake,
		liveIndex:         liveIndex,
		rideSafetyEnabled: rideSafetyEnabled,
	}
}

// indexLivePosition writes the accepted fix into the proximity index that
// dispatch reads through FindNearbyCouriers (RH-007 §5).
//
// Best-effort by contract: a Redis outage must not drop a fix that already
// reached the database, the event bus and the datalake. The next sample rewrites
// the entry anyway, so losing one write is recoverable while losing the fix is
// not.
//
// courierProfileID is courier_profiles.id, not the users.id the mobile session
// carries: dispatch resolves candidates from that id space
// (FindCouriersByCapability selects `cp.id as courier_id` and
// GetAvailabilityState is keyed by it).
// persistGPSLogs writes a buffered sync batch through the fastest path the
// repository offers.
//
// ADR 0004 D2: the batched writer is one statement per chunk, the fallback is
// one statement per point. The fallback is not dead code — it is what keeps any
// repository that only implements TrackingRepository working, and it is what the
// existing unit stubs exercise.
//
// Failure is returned rather than logged-and-skipped. The loop this replaced
// swallowed per-point errors and lost fixes silently; at 10.000 fixes/s that is
// an audit trail with holes nobody notices.
func (s *TrackingServiceImpl) persistGPSLogs(ctx context.Context, courierID uuid.UUID, entries []domain.GPSLogEntry) error {
	if len(entries) == 0 {
		return nil
	}

	if batch, ok := s.repo.(domain.GPSLogBatchWriter); ok {
		return batch.SaveGPSLogBatch(ctx, courierID, entries)
	}

	for _, e := range entries {
		if err := s.repo.SaveGPSLog(ctx, courierID, e.OrderID, e.Location, e.IsSpoofed, e.Telemetry); err != nil {
			return fmt.Errorf("failed to save gps log: %w", err)
		}
	}
	return nil
}

func (s *TrackingServiceImpl) indexLivePosition(ctx context.Context, courierProfileID string, loc domain.GPSLocation) {
	if s.liveIndex == nil || courierProfileID == "" {
		return
	}
	if err := s.liveIndex.UpdateCourierLocation(ctx, courierProfileID, loc.Latitude, loc.Longitude); err != nil {
		fmt.Printf("[TrackingService] WARN: live position index failed for courier %s: %v\n", courierProfileID, err)
	}
}

// assessIntegrity merges device-reported telemetry with server-side anomaly
// rules against the previously accepted sample. Telemetry is nil when the
// device sent no integrity signals and no rule fired, so a clean sample costs
// no extra writes.
func (s *TrackingServiceImpl) assessIntegrity(previous *domain.GPSLocation, loc domain.GPSLocation) (*domain.GPSIntegrityTelemetry, bool) {
	base, reported := loc.Integrity()
	anomalies := domain.DetectGPSAnomalies(previous, loc)
	if !reported && len(anomalies) == 0 {
		return nil, false
	}
	merged := domain.MergeIntegrity(base, anomalies)
	return &merged, merged.RiskLevel != string(domain.RiskLevelValid)
}

// enforceIntegrity records a violation and applies the graduated response. It
// never fails the location ingestion: losing a fix is worse than losing an
// enforcement event, which the next sample will re-detect anyway.
func (s *TrackingServiceImpl) enforceIntegrity(ctx context.Context, courierID uuid.UUID, telemetry *domain.GPSIntegrityTelemetry, loc domain.GPSLocation, deviceID string) {
	if s.antiFake == nil || telemetry == nil || telemetry.RiskLevel == string(domain.RiskLevelValid) {
		return
	}
	if _, err := s.antiFake.EvaluateAndRespond(ctx, courierID, *telemetry, loc.Latitude, loc.Longitude, deviceID); err != nil {
		fmt.Printf("[TrackingService] WARN: anti-fake GPS enforcement failed for courier %s: %v\n", courierID, err)
	}
}

func (s *TrackingServiceImpl) UpdateLocation(ctx context.Context, req domain.CourierLocationUpdate) error {
	// Reject a fix that cannot be placed on a timeline or a map before it touches
	// the audit trail. Same policy object as the buffered sync path, so the two
	// ingest routes cannot disagree about what a usable fix is.
	if quality := domain.ClassifyGPSLocation(req.Location, time.Now()); quality.State == domain.GPSQualityInvalid {
		return &domain.InvalidGPSFixError{Reason: quality.Reason, Index: -1}
	}

	// Integrity is judged against the last accepted fix, which is what makes a
	// teleport or an impossible speed detectable at all. This reads the
	// single-row profile, not the partitioned GPS log: the log lookup planned
	// across every partition and cost more in planning than the whole insert.
	previous, _ := s.repo.GetPreviousFix(ctx, req.CourierID)
	telemetry, isSpoofed := s.assessIntegrity(previous, req.Location)

	// 1. Save to GPS Log (Partitioned table)
	if err := s.repo.SaveGPSLog(ctx, req.CourierID, req.OrderID, req.Location, isSpoofed, telemetry); err != nil {
		return fmt.Errorf("failed to save gps log: %w", err)
	}

	s.enforceIntegrity(ctx, req.CourierID, telemetry, req.Location, "")

	// 2. Update current location in profile, then publish it to the proximity
	// index that dispatch reads. The index write cannot fail this call.
	profileID, err := s.repo.UpdateCourierLocation(ctx, req.CourierID, req.Location)
	if err != nil {
		return fmt.Errorf("failed to update courier location: %w", err)
	}
	s.indexLivePosition(ctx, profileID, req.Location)

	// 3. Real PostGIS Geofencing Check via ST_Contains
	// Queries whether the courier's lat/lng point falls within their assigned zone polygon.
	geofenceResult, geoErr := s.repo.CheckGeofence(ctx, req.CourierID, req.Location.Latitude, req.Location.Longitude)
	if geoErr != nil {
		// Non-fatal: log and continue. Don't block location updates on geofence check failures.
		// In production this should be sent to a structured logger (e.g. pino/zap).
		fmt.Printf("[TrackingService] WARN: geofence check failed for courier %s: %v\n", req.CourierID, geoErr)
	} else if !geofenceResult.IsInsideZone && geofenceResult.OutOfZoneMinutes > 5 {
		// Courier has been out of their assigned zone for more than 5 minutes — alert
		topic := fmt.Sprintf("alert:geofence:%s", req.CourierID.String())
		_ = s.eventBus.Publish(ctx, topic, map[string]interface{}{
			"courier_id":          req.CourierID.String(),
			"alert":               "Courier has been out of assigned zone for >5 minutes",
			"out_of_zone_minutes": geofenceResult.OutOfZoneMinutes,
			"zone_id":             geofenceResult.AssignedZoneID,
			"location":            req.Location,
		})
	}

	// 4. Publish to Redis Pub/Sub for real-time tracking
	topic := fmt.Sprintf("tracking:courier:%s", req.CourierID.String())
	payload := map[string]interface{}{
		"courier_id": req.CourierID.String(),
		"location":   req.Location,
	}
	_ = s.eventBus.Publish(ctx, topic, payload)

	if req.OrderID != nil {
		orderTopic := fmt.Sprintf("tracking:order:%s", req.OrderID.String())
		_ = s.eventBus.Publish(ctx, orderTopic, payload)
	}

	// 5. Fire and forget to AI Datalake Publisher
	if s.datalakePub != nil {
		go func() {
			// Using a background context because we don't want to cancel the datalake upload
			// if the HTTP request ctx cancels early.
			bgCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()

			var orderID string
			if req.OrderID != nil {
				orderID = req.OrderID.String()
			}

			// We use a map to represent the payload, similar to JSON representation
			msg := map[string]interface{}{
				"courier_id": req.CourierID.String(),
				"order_id":   orderID,
				"latitude":   req.Location.Latitude,
				"longitude":  req.Location.Longitude,
				"timestamp":  req.Location.Timestamp.UnixMilli(),
			}

			if err := s.datalakePub.Publish(bgCtx, msg); err != nil {
				fmt.Printf("[TrackingService] WARN: Failed to publish GPS to datalake: %v\n", err)
			}
		}()
	}

	// RH-011: passenger-safety monitoring for ride trips. Evaluated
	// asynchronously so the hot location path never waits on it; a nil
	// order id means the courier is not on a trip and there is nothing to
	// monitor.
	if req.OrderID != nil && s.rideSafetyEnabled {
		orderID := *req.OrderID
		courierID := req.CourierID
		lastFix := req.Location
		go func() {
			bgCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			s.evaluateRideSafety(bgCtx, orderID, courierID, lastFix)
		}()
	}
	return nil
}

func (s *TrackingServiceImpl) SyncLocations(ctx context.Context, req domain.CourierLocationSyncRequest) (domain.SyncLocationsResult, error) {
	if len(req.Locations) == 0 {
		return domain.SyncLocationsResult{}, nil
	}

	// Drop fixes that can never become valid, keep the rest.
	//
	// Offline phones legitimately upload buffered batches, so age is not a
	// rejection reason here (domain.ClassifyGPSLocation reports old fixes as
	// stale, not invalid). What is rejected is data that has no place on a
	// timeline or a map: a missing/zero timestamp, a timestamp beyond the clock
	// skew allowance, or impossible coordinates. Rejecting the whole batch over
	// one bad point would throw away fixes that are already correct, so the bad
	// ones are counted and the good ones persist.
	//
	// This guard is also the application half of migration
	// 20261213000002_courier_gps_logs_timestamp_guard.sql: undated rows used to
	// reach courier_gps_logs_default, and a non-empty DEFAULT partition blocks
	// every future ATTACH PARTITION.
	received := len(req.Locations)
	valid := make([]domain.GPSLocation, 0, received)
	var firstReject *domain.InvalidGPSFixError
	now := time.Now()
	for i, loc := range req.Locations {
		if quality := domain.ClassifyGPSLocation(loc, now); quality.State == domain.GPSQualityInvalid {
			if firstReject == nil {
				firstReject = &domain.InvalidGPSFixError{Reason: quality.Reason, Index: i}
			}
			continue
		}
		valid = append(valid, loc)
	}
	rejected := received - len(valid)
	if len(valid) == 0 {
		// Nothing usable: tell the client, do not answer 200 over an empty write.
		return domain.SyncLocationsResult{Rejected: rejected}, firstReject
	}
	req.Locations = valid

	var latestLoc *domain.GPSLocation

	// Previous accepted fix, used to judge the first sample of the batch. It is
	// then advanced through the batch so buffered points are evaluated in order.
	// Read from the single-row profile for the same reason as the single-fix path.
	previous, _ := s.repo.GetPreviousFix(ctx, req.CourierID)

	// 1. Evaluate integrity for every buffered point, then write the trail.
	//
	// ADR 0004 D2: integrity assessment is per point (it depends on the previous
	// fix), but the write is not. The entries are collected here and flushed in
	// one batched statement below, so a sync of N points costs one round trip
	// per chunk instead of N. Every point is still persisted.
	entries := make([]domain.GPSLogEntry, 0, len(req.Locations))
	for i := range req.Locations {
		loc := req.Locations[i]

		// Track the physically most recent point by timestamp
		if latestLoc == nil || loc.Timestamp.After(latestLoc.Timestamp) {
			latestLoc = &req.Locations[i]
		}

		telemetry, isSpoofed := s.assessIntegrity(previous, loc)
		previous = &req.Locations[i]

		entries = append(entries, domain.GPSLogEntry{
			OrderID:   loc.OrderID,
			Location:  loc,
			IsSpoofed: isSpoofed,
			Telemetry: telemetry,
		})

		s.enforceIntegrity(ctx, req.CourierID, telemetry, loc, req.DeviceID)

		// Fire and forget to AI Datalake Publisher
		if s.datalakePub != nil {
			go func(l domain.GPSLocation) {
				bgCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()

				var oID string
				if l.OrderID != nil {
					oID = l.OrderID.String()
				}

				msg := map[string]interface{}{
					"courier_id": req.CourierID.String(),
					"order_id":   oID,
					"latitude":   l.Latitude,
					"longitude":  l.Longitude,
					"timestamp":  l.Timestamp.UnixMilli(),
				}
				if err := s.datalakePub.Publish(bgCtx, msg); err != nil {
					fmt.Printf("[TrackingService] WARN: Failed to publish GPS to datalake (Sync): %v\n", err)
				}
			}(loc)
		}
	}

	// Flush the whole buffered trail in one batched statement. Repositories that
	// do not implement GPSLogBatchWriter (mocks, alternative backends) keep the
	// original per-point behaviour.
	if err := s.persistGPSLogs(ctx, req.CourierID, entries); err != nil {
		return domain.SyncLocationsResult{Rejected: rejected}, fmt.Errorf("failed to save gps log batch: %w", err)
	}

	// If all saves somehow failed and no location data surfaced (should not happen)
	if latestLoc == nil {
		latestLoc = &req.Locations[len(req.Locations)-1] // fallback
	}

	// 2. Perform heavy state updates ONLY for the single latest point

	// A. Update current location in primary courier profile
	profileID, profileErr := s.repo.UpdateCourierLocation(ctx, req.CourierID, *latestLoc)
	if profileErr != nil {
		fmt.Printf("[TrackingService] Sync WARN: failed updating courier profile map: %v\n", profileErr)

	}
	// A2. Index the same fix for proximity search. Same best-effort contract as
	// the single-fix path.
	s.indexLivePosition(ctx, profileID, *latestLoc)

	// B. Run spatial analysis geofencing check for latest position
	geofenceResult, geoErr := s.repo.CheckGeofence(ctx, req.CourierID, latestLoc.Latitude, latestLoc.Longitude)
	if geoErr == nil && !geofenceResult.IsInsideZone && geofenceResult.OutOfZoneMinutes > 5 {
		topic := fmt.Sprintf("alert:geofence:%s", req.CourierID.String())
		_ = s.eventBus.Publish(ctx, topic, map[string]interface{}{
			"courier_id":          req.CourierID.String(),
			"alert":               "Courier has been out of assigned zone for >5 minutes",
			"out_of_zone_minutes": geofenceResult.OutOfZoneMinutes,
			"zone_id":             geofenceResult.AssignedZoneID,
			"location":            *latestLoc,
		})
	}

	// C. Announce new coordinate via live streaming pubsub layer
	topic := fmt.Sprintf("tracking:courier:%s", req.CourierID.String())
	payload := map[string]interface{}{
		"courier_id": req.CourierID.String(),
		"location":   *latestLoc,
	}
	_ = s.eventBus.Publish(ctx, topic, payload)

	// If we have a bound order, announce to order channel as well
	if latestLoc.OrderID != nil {
		orderTopic := fmt.Sprintf("tracking:order:%s", latestLoc.OrderID.String())
		_ = s.eventBus.Publish(ctx, orderTopic, payload)
	}

	return domain.SyncLocationsResult{Accepted: len(req.Locations), Rejected: rejected}, nil
}

func (s *TrackingServiceImpl) GetTrackingByOrder(ctx context.Context, orderID uuid.UUID) (*domain.TrackingResponse, error) {
	// 1. Get active courier for this order
	courierID, err := s.repo.GetActiveCourierForOrder(ctx, orderID)
	if err != nil {
		return nil, fmt.Errorf("no active courier found for order: %w", err)
	}

	// 2. Get latest location of that courier
	loc, err := s.repo.GetLatestLocation(ctx, *courierID)
	if err != nil {
		return nil, fmt.Errorf("failed to get latest location: %w", err)
	}
	derived, err := domain.DeriveGPSLocation(*loc, nil, nil, time.Now())
	if err != nil {
		return nil, fmt.Errorf("latest location is invalid: %w", err)
	}

	// RH-011: surface recent passenger-safety alerts (last hour) so the ride
	// customer app can show the deviation/no-movement banner even when the
	// socket event was missed. Empty slice for orders without alerts.
	safetyAlerts, alertErr := s.repo.GetRecentRideSafetyAlerts(ctx, orderID, time.Now().Add(-time.Hour), 5)
	if alertErr != nil {
		// Alerts are additive surface area: a read failure must not break
		// tracking.
		safetyAlerts = nil
	}

	return &domain.TrackingResponse{
		CourierID:       *courierID,
		Location:        *loc,
		DerivedLocation: &derived,
		SafetyAlerts:    safetyAlerts,
	}, nil
}

func (s *TrackingServiceImpl) ProcessIdleCouriers(ctx context.Context) error {
	// 15 minutes threshold for auto-offline
	idleCouriers, err := s.repo.GetIdleCouriers(ctx, 15)
	if err != nil {
		return err
	}

	for _, id := range idleCouriers {
		// Kurir yang gagal ditandai offline tetap tampak online: ia terus menerima
		// penawaran walau sudah 15 menit tidak bergerak, dan pengguna menunggu
		// kurir yang tidak akan merespons.
		if err := s.repo.SetCourierOffline(ctx, id); err != nil {
			slog.ErrorContext(ctx, "courier NOT set offline despite idle timeout — may still receive offers",
				"courier_id", id, "error", err)
		}
		// Optionally publish an event
		topic := fmt.Sprintf("courier:status:%s", id.String())
		_ = s.eventBus.Publish(ctx, topic, map[string]interface{}{
			"status": "offline",
			"reason": "idle_timeout",
		})
	}
	return nil
}

func (s *TrackingServiceImpl) GetPublicTracking(ctx context.Context, resi string) (*domain.PublicTrackingResponse, error) {
	// 1. Get order by resi
	order, err := s.orderRepo.GetByOrderNumber(ctx, resi)
	if err != nil {
		return nil, fmt.Errorf("failed to get order: %w", err)
	}
	if order == nil {
		return nil, fmt.Errorf("order not found for resi: %s", resi)
	}

	resp := &domain.PublicTrackingResponse{
		ResiNumber:  order.OrderNumber,
		Status:      order.Status,
		Model:       order.Model,
		Origin:      order.PickupAddress, // Will mask or just use city in frontend if needed, backend can send full if not PII
		Destination: order.DropoffAddress,
		Timeline:    []domain.PublicTrackingEvent{},
	}

	// 2. Map Events
	events, err := s.eventRepo.ListEventsByOrderID(ctx, order.ID)
	if err == nil {
		for _, e := range events {
			desc := e.Message
			if desc == "" {
				desc = string(e.Status)
			}
			resp.Timeline = append(resp.Timeline, domain.PublicTrackingEvent{
				Status:      e.Status,
				Description: desc,
				Timestamp:   e.CreatedAt,
			})
		}
	}

	// 3. Map Scans
	scans, err := s.orderRepo.GetScansForOrder(ctx, order.ID)
	if err == nil {
		for _, sc := range scans {
			desc := fmt.Sprintf("Scan %s", sc.ScanType)
			if sc.WarehouseID != nil {
				desc += fmt.Sprintf(" at Warehouse %s", *sc.WarehouseID)
			}
			resp.Timeline = append(resp.Timeline, domain.PublicTrackingEvent{
				Status:      domain.OrderStatus(sc.ScanType),
				Description: desc,
				Timestamp:   sc.RecordedAt,
			})
		}
	}

	// Note: We could sort the timeline by Timestamp ascending here.

	// 4. Live Map for ondemand
	if order.Model == "instant" || order.Model == "same-day" {
		courierID, err := s.repo.GetActiveCourierForOrder(ctx, uuid.MustParse(order.ID))
		if err == nil && courierID != nil {
			loc, err := s.repo.GetLatestLocation(ctx, *courierID)
			if err == nil && loc != nil {
				resp.LiveMap = loc
				quality := domain.ClassifyGPSLocation(*loc, time.Now())
				resp.LiveMapQuality = &quality
			}
		}
	}

	return resp, nil
}

// evaluateRideSafety runs the pure RH-011 evaluator against the recent GPS
// trace of an on_trip ride order and persists/debounces any fired alert.
func (s *TrackingServiceImpl) evaluateRideSafety(ctx context.Context, orderID, courierID uuid.UUID, lastFix domain.GPSLocation) {
	pickupLat, pickupLng, dropoffLat, dropoffLng, status, err := s.repo.GetRideOrderRoute(ctx, orderID)
	if err != nil || status != "on_trip" {
		return // non-ride or not on a trip: nothing to monitor
	}
	trace, err := s.repo.GetRecentRideTrace(ctx, courierID, lastFix.Timestamp.Add(-30*time.Minute))
	if err != nil || len(trace) == 0 {
		return
	}
	// Ensure the freshest fix is part of the trace.
	trace = append(trace, domain.RideSafetyFix{Latitude: lastFix.Latitude, Longitude: lastFix.Longitude, At: lastFix.Timestamp})
	lastAlertAt, err := s.repo.GetLastRideSafetyAlertTimes(ctx, orderID)
	if err != nil {
		lastAlertAt = nil
	}
	verdict, err := domain.EvaluateRideSafetyTrace(
		orderID.String(),
		domain.RideSafetyFix{Latitude: pickupLat, Longitude: pickupLng},
		domain.RideSafetyFix{Latitude: dropoffLat, Longitude: dropoffLng},
		trace, time.Now().UTC(), domain.DefaultRideSafetyThresholds(), lastAlertAt,
	)
	if err != nil || verdict.Alert == "" {
		return
	}
	if err := s.repo.SaveRideSafetyAlert(ctx, orderID, &courierID, verdict); err != nil {
		fmt.Printf("[TrackingService] WARN: failed to persist ride safety alert: %v\n", err)
		return
	}
	_ = s.eventBus.Publish(ctx, fmt.Sprintf("safety:ride:%s", orderID.String()), map[string]interface{}{
		"order_id":   orderID.String(),
		"courier_id": courierID.String(),
		"alert_kind": string(verdict.Alert),
		"detail_km":  verdict.DetailKM,
		"detail_min": verdict.DetailMin,
		"reason":     verdict.FireReason,
	})
}
