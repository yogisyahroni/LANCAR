package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"

	"tembus/order-service/internal/domain"

	"time"
)

type PostgresTrackingRepo struct {
	db *sqlx.DB
}

func NewPostgresTrackingRepo(db *sqlx.DB) *PostgresTrackingRepo {
	return &PostgresTrackingRepo{db: db}
}

func (r *PostgresTrackingRepo) SaveGPSLog(ctx context.Context, courierID uuid.UUID, orderID *uuid.UUID, loc domain.GPSLocation, isSpoofed bool, telemetry *domain.GPSIntegrityTelemetry) error {
	query := `
		INSERT INTO courier_gps_logs (
			courier_id, order_leg_id, location, accuracy_m, speed_kmh, heading_deg, is_spoofed, recorded_at,
			risk_score, risk_level, mock_setting_enabled, developer_options, usb_debugging,
			fake_gps_apps, accelerometer_ok, gyroscope_ok, barometer_ok, step_counter_ok,
			sensor_available, sensor_integrity
		) VALUES (
			$1, 
			(SELECT id FROM order_legs WHERE order_id = $2 AND ` + legActivePredicate("") + ` LIMIT 1), 
			ST_SetSRID(ST_MakePoint($3, $4), 4326), 
			$5, $6, $7, $8, $9,
			$10, $11, $12, $13, $14,
			$15, $16, $17, $18, $19,
			$20, $21
		)
	`
	// If orderID is nil, we just pass nil to $2 which makes the subquery return NULL.
	var oID interface{}
	if orderID != nil {
		oID = *orderID
	} else {
		oID = nil
	}

	// Extract telemetry values with safe defaults
	var riskScore float64
	var riskLevel string = "VALID"
	var mockSettingEnabled, developerOptions, usbDebugging bool
	var fakeGpsApps []string
	var accelOk, gyroOk, baroOk, stepOk, sensorAvail, sensorInteg bool = true, true, true, true, true, true

	if telemetry != nil {
		riskScore = telemetry.RiskScore
		riskLevel = telemetry.RiskLevel
		mockSettingEnabled = telemetry.MockSettingEnabled
		developerOptions = telemetry.DeveloperOptions
		usbDebugging = telemetry.UsbDebugging
		fakeGpsApps = telemetry.FakeGpsApps
		accelOk = telemetry.AccelerometerOk
		gyroOk = telemetry.GyroscopeOk
		baroOk = telemetry.BarometerOk
		stepOk = telemetry.StepCounterOk
		sensorAvail = telemetry.SensorAvailable
		sensorInteg = telemetry.SensorIntegrity
	}

	// Convert fakeGpsApps slice to PostgreSQL text array format
	appsArray := pq.Array(fakeGpsApps)

	_, err := r.db.ExecContext(ctx, query,
		courierID, oID, loc.Longitude, loc.Latitude, loc.Accuracy, loc.Speed, loc.Heading, isSpoofed, loc.Timestamp,
		riskScore, riskLevel, mockSettingEnabled, developerOptions, usbDebugging,
		appsArray, accelOk, gyroOk, baroOk, stepOk,
		sensorAvail, sensorInteg,
	)
	return err
}

// gpsLogBatchChunkRows bounds how many fixes share one INSERT statement.
//
// Each row binds 20 parameters, so a chunk of 500 stays far below the protocol
// limit (65535 bind parameters) while keeping peak memory per statement small.
// A sync batch larger than this is written as several statements inside one
// call; that is still one round trip per chunk instead of one per fix.
const gpsLogBatchChunkRows = 500

// SaveGPSLogBatch writes a buffered sync batch as multi-row INSERT statements.
//
// ADR 0004 D2: this is the same data as N calls to SaveGPSLog. It exists because
// the ingest target is 10.000 fixes/s and a per-fix INSERT costs one round trip
// plus one parse/plan per fix, which is what makes the write side the bottleneck
// long before CPU is.
//
// Semantics are kept identical to SaveGPSLog:
//   - every point is persisted, in the order received;
//   - order_leg_id is resolved from order_id with the same active-status set, so
//     a batch never changes which leg a fix attaches to;
//   - a nil order id stores NULL order_leg_id.
//
// ADR 0004 D3: the leg is resolved once for the whole batch instead of once per
// row. The per-row form was a correlated subquery on every value, and measured
// against the real table it cost 33% of the insert (39,8 ms vs 26,7 ms for 20
// rows). Resolving once is safe because order_legs is single-leg by constraint:
// CHECK (leg_number = 1) plus UNIQUE (order_id, leg_number) admits at most one
// leg per order, so there is no "which leg did the old LIMIT 1 pick" question to
// preserve.
//
// Failure behaviour is stricter than the loop it replaces: a chunk is atomic, so
// a failure returns an error instead of silently dropping individual points.
// Callers must surface it, because losing fixes is worse than a retry.
func (r *PostgresTrackingRepo) SaveGPSLogBatch(ctx context.Context, courierID uuid.UUID, entries []domain.GPSLogEntry) error {
	if len(entries) == 0 {
		return nil
	}

	legIDs, err := r.resolveOrderLegIDs(ctx, entries)
	if err != nil {
		return err
	}

	for start := 0; start < len(entries); start += gpsLogBatchChunkRows {
		end := start + gpsLogBatchChunkRows
		if end > len(entries) {
			end = len(entries)
		}
		if err := r.saveGPSLogChunk(ctx, courierID, entries[start:end], legIDs); err != nil {
			return err
		}
	}
	return nil
}

// legTerminalStatuses is the set of leg statuses that mean a leg no longer holds
// work. Everything else is active.
//
// This is deliberately a deny-list. order_legs.status has no CHECK constraint
// (verified against pg_constraint), so its vocabulary is defined by whoever
// writes the transition, and an allow-list is complete only by accident. The
// allow-list this replaces listed pending/assigned/accepted/picked_up/
// in_progress/in_transit and omitted delivering and handed_over - the two
// statuses that cover the handover itself. 93 legs were sitting in 'delivering'
// when this was measured, and the ride vocabulary (accepted, driver_arrived,
// on_trip) was only partly covered. The same list is used by five queries, so
// the omission had five separate symptoms: GPS fixes stored with order_leg_id
// NULL during delivery, customer tracking losing the courier mid-delivery,
// geofencing falling back to its safe default, zone history going blank, and SOS
// telling a delivering courier they had no active job.
//
// The terminal set matches the lifecycle writers (UpdateLegsStatus and migration
// 20261211000003). A status added later is active until proven otherwise, so new
// work keeps its trail instead of silently losing it.
const legTerminalStatuses = "'delivered', 'completed', 'cancelled', 'failed', 'rejected'"

// legActivePredicate renders "this leg still holds work" for the given table
// alias (empty for an unqualified column). One definition keeps all call sites
// from drifting apart again.
func legActivePredicate(alias string) string {
	column := "status"
	if alias != "" {
		column = alias + ".status"
	}
	return column + " NOT IN (" + legTerminalStatuses + ")"
}

// resolveOrderLegIDs maps each distinct order in the batch to its execution leg
// in one round trip. Orders with no active leg are absent from the map, which
// stores NULL order_leg_id for them exactly as before.
//
// DISTINCT ON keeps the choice deterministic if a future migration ever allows
// more than one active leg per order. Today the CHECK and UNIQUE constraints make
// that impossible, so the clause costs nothing and removes a class of bug.
func (r *PostgresTrackingRepo) resolveOrderLegIDs(ctx context.Context, entries []domain.GPSLogEntry) (map[uuid.UUID]uuid.UUID, error) {
	seen := make(map[uuid.UUID]struct{}, 4)
	orderIDs := make([]uuid.UUID, 0, 4)
	for _, e := range entries {
		if e.OrderID == nil {
			continue
		}
		if _, ok := seen[*e.OrderID]; ok {
			continue
		}
		seen[*e.OrderID] = struct{}{}
		orderIDs = append(orderIDs, *e.OrderID)
	}
	if len(orderIDs) == 0 {
		return nil, nil
	}

	query := `
		SELECT DISTINCT ON (order_id) order_id, id
		FROM order_legs
		WHERE order_id = ANY($1)
		  AND ` + legActivePredicate("") + `
		ORDER BY order_id, id
	`

	type legRow struct {
		OrderID uuid.UUID `db:"order_id"`
		ID      uuid.UUID `db:"id"`
	}
	var rows []legRow
	if err := r.db.SelectContext(ctx, &rows, query, pq.Array(orderIDs)); err != nil {
		return nil, fmt.Errorf("resolve order legs for gps batch: %w", err)
	}

	legIDs := make(map[uuid.UUID]uuid.UUID, len(rows))
	for _, row := range rows {
		legIDs[row.OrderID] = row.ID
	}
	return legIDs, nil
}

func (r *PostgresTrackingRepo) saveGPSLogChunk(ctx context.Context, courierID uuid.UUID, entries []domain.GPSLogEntry, legIDs map[uuid.UUID]uuid.UUID) error {
	if len(entries) == 0 {
		return nil
	}
	query, args := buildGPSLogBatchQuery(courierID, entries, legIDs)
	_, err := r.db.ExecContext(ctx, query, args...)
	return err
}

// buildGPSLogBatchQuery assembles the multi-row INSERT and its bind arguments.
//
// It is pure on purpose: the only realistic defect in a hand-built batch
// statement is a placeholder that does not line up with its argument, and that
// is checkable without a database. See tracking_batch_query_test.go.
func buildGPSLogBatchQuery(courierID uuid.UUID, entries []domain.GPSLogEntry, legIDs map[uuid.UUID]uuid.UUID) (string, []interface{}) {
	var sb strings.Builder
	sb.WriteString(`
		INSERT INTO courier_gps_logs (
			courier_id, order_leg_id, location, accuracy_m, speed_kmh, heading_deg, is_spoofed, recorded_at,
			risk_score, risk_level, mock_setting_enabled, developer_options, usb_debugging,
			fake_gps_apps, accelerometer_ok, gyroscope_ok, barometer_ok, step_counter_ok,
			sensor_available, sensor_integrity
		) VALUES `)

	args := make([]interface{}, 0, 1+len(entries)*20)
	// $1 is the courier id shared by every row in the chunk.
	args = append(args, courierID)

	for i, e := range entries {
		if i > 0 {
			sb.WriteString(",")
		}
		// Parameter numbers are 1-based; row 0 starts at $2.
		p := 2 + i*20
		sb.WriteString(fmt.Sprintf(`(
			$1,
			$%d,
			ST_SetSRID(ST_MakePoint($%d, $%d), 4326),
			$%d, $%d, $%d, $%d, $%d,
			$%d, $%d, $%d, $%d, $%d,
			$%d, $%d, $%d, $%d, $%d,
			$%d, $%d
		)`,
			p,                       // order_leg_id, resolved once per batch
			p+1,                     // longitude
			p+2,                     // latitude
			p+3, p+4, p+5, p+6, p+7, // accuracy, speed, heading, is_spoofed, recorded_at
			p+8, p+9, p+10, p+11, p+12, // risk_score, risk_level, mock, dev options, usb debugging
			p+13, p+14, p+15, p+16, p+17, // fake apps, accel, gyro, baro, step
			p+18, p+19, // sensor available, sensor integrity
		))

		var legID interface{}
		if e.OrderID != nil {
			if id, ok := legIDs[*e.OrderID]; ok {
				legID = id
			}
		}

		riskScore := 0.0
		riskLevel := "VALID"
		mockSettingEnabled, developerOptions, usbDebugging := false, false, false
		var fakeGpsApps []string
		accelOk, gyroOk, baroOk, stepOk := true, true, true, true
		sensorAvail, sensorInteg := true, true

		if t := e.Telemetry; t != nil {
			riskScore = t.RiskScore
			riskLevel = t.RiskLevel
			mockSettingEnabled = t.MockSettingEnabled
			developerOptions = t.DeveloperOptions
			usbDebugging = t.UsbDebugging
			fakeGpsApps = t.FakeGpsApps
			accelOk = t.AccelerometerOk
			gyroOk = t.GyroscopeOk
			baroOk = t.BarometerOk
			stepOk = t.StepCounterOk
			sensorAvail = t.SensorAvailable
			sensorInteg = t.SensorIntegrity
		}

		args = append(args,
			legID,
			e.Location.Longitude,
			e.Location.Latitude,
			e.Location.Accuracy,
			e.Location.Speed,
			e.Location.Heading,
			e.IsSpoofed,
			e.Location.Timestamp,
			riskScore,
			riskLevel,
			mockSettingEnabled,
			developerOptions,
			usbDebugging,
			pq.Array(fakeGpsApps),
			accelOk,
			gyroOk,
			baroOk,
			stepOk,
			sensorAvail,
			sensorInteg,
		)
	}

	return sb.String(), args
}

// UpdateCourierLocation refreshes the live position and presence heartbeat, and
// returns the courier_profiles.id it resolved so the caller can write the same
// id into the Redis proximity index that dispatch reads. Ingest arrives with
// users.id, dispatch is keyed by courier_profiles.id, and this is the only place
// that knows both.
func (r *PostgresTrackingRepo) UpdateCourierLocation(ctx context.Context, courierID uuid.UUID, loc domain.GPSLocation) (string, error) {
	// Mobile sessions carry users.id as courierID; courier_profiles is keyed by
	// user_id in this platform. The accepted location is also the courier
	// presence heartbeat. Without refreshing courier_availability_state here,
	// an on-duty courier can become unavailable after the 120s stale window even
	// though the mobile app is still sending valid GPS samples.
	// The heartbeat is a separate data-modifying CTE so the final SELECT can
	// return the profile id even when the courier has no availability row yet.
	// Reading RETURNING off the heartbeat UPDATE would silently yield no id in
	// that case, and the live index would stay empty for exactly the drivers who
	// are newly online. PostgreSQL always executes a data-modifying CTE once,
	// referenced or not.
	query := `
		WITH updated_profile AS (
			UPDATE courier_profiles
			SET current_location = ST_SetSRID(ST_MakePoint($2, $3), 4326),
			    current_zone_id = (
			        SELECT id FROM zones z
			        WHERE is_active = TRUE
			          AND ST_Covers(z.polygon, ST_SetSRID(ST_MakePoint($2, $3), 4326))
			        LIMIT 1
			    ),
			    last_location_at = NOW(),
			    last_active_at = NOW(),
			    updated_at = NOW()
			WHERE user_id = $1
			RETURNING id
		),
		heartbeat AS (
		UPDATE courier_availability_state cas
		SET heartbeat_at = NOW(),
		    latitude = $3,
		    longitude = $2,
		    last_location_update = NOW(),
		    presence_state = CASE
		        WHEN cas.presence_state = 'unavailable'
		         AND cas.presence_reason = 'heartbeat_or_location_stale'
		        THEN 'online'
		        ELSE cas.presence_state
		    END,
		    presence_reason = CASE
		        WHEN cas.presence_state = 'unavailable'
		         AND cas.presence_reason = 'heartbeat_or_location_stale'
		        THEN 'courier_location_heartbeat'
		        ELSE cas.presence_reason
		    END,
		    last_transition_at = CASE
		        WHEN cas.presence_state = 'unavailable'
		         AND cas.presence_reason = 'heartbeat_or_location_stale'
		        THEN NOW()
		        ELSE cas.last_transition_at
		    END,
		    updated_at = NOW()
		FROM updated_profile
		WHERE cas.courier_id = updated_profile.id
	)
	SELECT id FROM updated_profile
	`
	var profileID string
	err := r.db.QueryRowContext(ctx, query, courierID, loc.Longitude, loc.Latitude).Scan(&profileID)
	if errors.Is(err, sql.ErrNoRows) {
		// This session has no courier profile row. The fix is still valid; there
		// is simply no courier id to put in the index.
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return profileID, nil
}

// GetLatestLocation returns the courier's most recent fix.
//
// The recorded_at bound is not a freshness policy, it is what lets the planner
// prune partitions. courier_gps_logs is PARTITION BY RANGE (recorded_at) with a
// monthly partition, so a query without a recorded_at predicate cannot prune and
// has to plan against every partition (20 of them plus DEFAULT at the time of
// writing). That showed up as 8.39 ms of planning against 1.14 ms of execution -
// 24.7 seconds of pure planner CPU over a 60 second load test, the single largest
// database cost of any statement, for the cheapest query in the service.
//
// Both bounds are needed. With only a lower bound the planner still keeps every
// FUTURE partition, because they all satisfy recorded_at >= NOW() - 30 days; the
// plan removed just 6 of 20 subplans. Adding the upper bound removes 18, leaving
// the current and previous monthly partition.
//
// 30 days / 1 hour stay far beyond any plausible staleness and clock skew, so
// behaviour is unchanged for every realistic caller: integrity checks treat a
// >30 day old fix as "no previous fix", which is the safer reading, and the
// customer tracking surface still returns the pin it returned before. A fix more
// than an hour in the future cannot arrive anyway - ingest rejects it as
// timestamp_in_future.
//
// NOW() is STABLE, so it is evaluated at plan time and pruning still happens.
func (r *PostgresTrackingRepo) GetLatestLocation(ctx context.Context, courierID uuid.UUID) (*domain.GPSLocation, error) {
	query := `
		SELECT 
			ST_Y(location::geometry) as latitude,
			ST_X(location::geometry) as longitude,
			COALESCE(accuracy_m, 0) as accuracy,
			COALESCE(speed_kmh, 0) as speed,
			COALESCE(heading_deg, 0) as heading,
			recorded_at as timestamp
		FROM courier_gps_logs 
		WHERE courier_id = $1 
		  AND recorded_at >= NOW() - INTERVAL '30 days'
		  AND recorded_at <  NOW() + INTERVAL '1 hour'
		ORDER BY recorded_at DESC 
		LIMIT 1
	`
	var loc domain.GPSLocation
	err := r.db.GetContext(ctx, &loc, query, courierID)
	if err != nil {
		return nil, err
	}
	return &loc, nil
}

// GetPreviousFix returns the courier's last accepted position for the ingest
// integrity check, read from courier_profiles instead of the GPS log.
//
// The only consumer (domain.DetectGPSAnomalies) uses latitude, longitude and
// timestamp - it never touches accuracy, speed or heading. UpdateCourierLocation
// already writes those three onto the profile on every accepted fix, so the
// profile holds exactly what the check needs, in a single-row table.
//
// Reading courier_gps_logs instead meant a plan across every partition of a
// partitioned table: plan-time pruning still expands all of them, so the query
// cost 15.7 ms to plan against 1.1 ms to execute on a 20-partition table. That
// was 20% of all database CPU during a saturation run, for work that never
// reached the executor. A single-table lookup plans in about 1.2 ms.
//
// GetLatestLocation is deliberately kept for the tracking surfaces: those show
// accuracy to the customer, which the profile does not store.
//
// A nil result with a nil error means "no previous fix", which is what the
// anomaly detector expects for a courier's first sample after going online.
func (r *PostgresTrackingRepo) GetPreviousFix(ctx context.Context, courierID uuid.UUID) (*domain.GPSLocation, error) {
	const query = `
		SELECT
			ST_Y(current_location::geometry) AS latitude,
			ST_X(current_location::geometry) AS longitude,
			last_location_at AS timestamp
		FROM courier_profiles
		WHERE user_id = $1
		  AND current_location IS NOT NULL
	`
	var loc domain.GPSLocation
	err := r.db.GetContext(ctx, &loc, query, courierID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	// Timestamp is nullable in practice for a profile that has a location but no
	// recorded fix time; treat that as no previous fix rather than year zero.
	if loc.Timestamp.IsZero() {
		return nil, nil
	}
	return &loc, nil
}

func (r *PostgresTrackingRepo) GetIdleCouriers(ctx context.Context, thresholdMinutes int) ([]uuid.UUID, error) {
	query := `
		SELECT id 
		FROM courier_profiles 
		WHERE is_online = TRUE
		  AND onboarding_status = 'ACTIVE'
		  AND courier_profile_documents_eligible(id)
		  AND last_active_at < NOW() - INTERVAL '1 minute' * $1
	`
	var ids []uuid.UUID
	err := r.db.SelectContext(ctx, &ids, query, thresholdMinutes)
	return ids, err
}

func (r *PostgresTrackingRepo) SetCourierOffline(ctx context.Context, courierID uuid.UUID) error {
	query := `UPDATE courier_profiles SET is_online = FALSE, updated_at = NOW() WHERE id = $1`
	_, err := r.db.ExecContext(ctx, query, courierID)
	return err
}

func (r *PostgresTrackingRepo) GetActiveCourierForOrder(ctx context.Context, orderID uuid.UUID) (*uuid.UUID, error) {
	query := `
		SELECT courier_id
		FROM order_legs
		WHERE order_id = $1 AND ` + legActivePredicate("") + `
		  AND courier_id IS NOT NULL
		LIMIT 1
	`
	var courierID uuid.UUID
	err := r.db.GetContext(ctx, &courierID, query, orderID)
	if err != nil {
		return nil, err
	}
	return &courierID, nil
}

// CheckGeofence performs a PostGIS ST_Contains spatial query to determine whether
// the courier's current position falls within their assigned zone polygon.
//
// Algorithm:
//  1. Find the active order leg for this courier and its assigned zone.
//  2. Use ST_Contains(zone.boundary, ST_SetSRID(ST_MakePoint(lng, lat), 4326)) to check.
//  3. If outside, calculate how many minutes ago the courier first left the zone by
//     scanning the recent GPS log for the earliest consecutive out-of-zone reading.
func (r *PostgresTrackingRepo) CheckGeofence(ctx context.Context, courierID uuid.UUID, lat, lng float64) (*domain.GeofenceCheckResult, error) {
	// Find the active order leg and its zone boundary for this courier
	type geofenceRow struct {
		IsInside bool    `db:"is_inside"`
		ZoneID   *string `db:"zone_id"`
	}

	var row geofenceRow
	checkQuery := `
		SELECT 
			ST_Contains(
				z.boundary::geometry,
				ST_SetSRID(ST_MakePoint($2, $1), 4326)
			) AS is_inside,
			z.id::text AS zone_id
		FROM order_legs ol
		JOIN zones z ON z.id = ol.zone_id
		WHERE ol.courier_id = $3
		  AND ` + legActivePredicate("ol") + `
		ORDER BY ol.created_at DESC
		LIMIT 1
	`

	err := r.db.GetContext(ctx, &row, checkQuery, lat, lng, courierID)
	if err != nil {
		// No active leg or zone found — treat as inside zone to avoid false alerts
		return &domain.GeofenceCheckResult{IsInsideZone: true}, nil
	}

	if row.IsInside {
		return &domain.GeofenceCheckResult{
			IsInsideZone:     true,
			OutOfZoneMinutes: 0,
			AssignedZoneID:   row.ZoneID,
		}, nil
	}

	// Courier is outside the zone — calculate how long they've been out
	// Find the earliest consecutive GPS log reading that was also outside the zone
	outDurationQuery := `
		WITH ranked_logs AS (
			SELECT
				recorded_at,
				ST_Contains(
					z.boundary::geometry,
					location::geometry
				) AS was_inside,
				ROW_NUMBER() OVER (ORDER BY recorded_at DESC) AS rn
			FROM courier_gps_logs gl
			JOIN order_legs ol ON ol.courier_id = gl.courier_id
				AND ` + legActivePredicate("ol") + `
			JOIN zones z ON z.id = ol.zone_id
			WHERE gl.courier_id = $1
			  AND gl.recorded_at > NOW() - INTERVAL '2 hours'
			ORDER BY gl.recorded_at DESC
		)
		SELECT COALESCE(
			EXTRACT(EPOCH FROM (NOW() - MIN(recorded_at))) / 60,
			0
		)::INT AS out_of_zone_minutes
		FROM ranked_logs
		WHERE was_inside = FALSE
		  AND rn <= (
			-- Find the first row where the courier was inside, then take all rows before it
			SELECT COALESCE(MIN(rn) - 1, 9999)
			FROM ranked_logs
			WHERE was_inside = TRUE
		  )
	`

	var outMinutes int
	if durationErr := r.db.GetContext(ctx, &outMinutes, outDurationQuery, courierID); durationErr != nil {
		// If we can't calculate duration, default to 0 (won't trigger alert)
		outMinutes = 0
	}

	return &domain.GeofenceCheckResult{
		IsInsideZone:     false,
		OutOfZoneMinutes: outMinutes,
		AssignedZoneID:   row.ZoneID,
	}, nil
}

// RH-011: ride passenger-safety monitoring support. The alert table and the
// route lookup are read/written through the same pool as tracking.
func (r *PostgresTrackingRepo) GetRideOrderRoute(ctx context.Context, orderID uuid.UUID) (pickupLat, pickupLng, dropoffLat, dropoffLng float64, status string, err error) {
	err = r.db.QueryRowxContext(ctx, `
		SELECT ST_Y(pickup_location::geometry), ST_X(pickup_location::geometry),
		       ST_Y(dropoff_location::geometry), ST_X(dropoff_location::geometry),
		       status
		FROM orders WHERE id = $1`, orderID).Scan(&pickupLat, &pickupLng, &dropoffLat, &dropoffLng, &status)
	return
}

func (r *PostgresTrackingRepo) GetRecentRideTrace(ctx context.Context, courierID uuid.UUID, since time.Time) ([]domain.RideSafetyFix, error) {
	rows, err := r.db.QueryxContext(ctx, `
		SELECT ST_Y(location::geometry) AS lat, ST_X(location::geometry) AS lng, recorded_at
		FROM courier_gps_logs
		WHERE courier_id = $1 AND recorded_at >= $2
		ORDER BY recorded_at ASC
		LIMIT 50`, courierID, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	trace := []domain.RideSafetyFix{}
	for rows.Next() {
		var f domain.RideSafetyFix
		if err := rows.Scan(&f.Latitude, &f.Longitude, &f.At); err != nil {
			return nil, err
		}
		trace = append(trace, f)
	}
	return trace, rows.Err()
}

func (r *PostgresTrackingRepo) GetLastRideSafetyAlertTimes(ctx context.Context, orderID uuid.UUID) (map[domain.RideSafetyAlertKind]time.Time, error) {
	rows, err := r.db.QueryxContext(ctx, `
		SELECT DISTINCT ON (alert_kind) alert_kind, created_at
		FROM ride_safety_alerts
		WHERE order_id = $1
		ORDER BY alert_kind, created_at DESC`, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[domain.RideSafetyAlertKind]time.Time{}
	for rows.Next() {
		var kind string
		var at time.Time
		if err := rows.Scan(&kind, &at); err != nil {
			return nil, err
		}
		out[domain.RideSafetyAlertKind(kind)] = at
	}
	return out, rows.Err()
}

func (r *PostgresTrackingRepo) SaveRideSafetyAlert(ctx context.Context, orderID uuid.UUID, courierID *uuid.UUID, verdict domain.RideSafetyVerdict) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO ride_safety_alerts (order_id, courier_id, alert_kind, detail_km, detail_min, reason)
		VALUES ($1, $2, $3, NULLIF($4, 0), NULLIF($5, 0), $6)`,
		orderID, courierID, string(verdict.Alert), verdict.DetailKM, verdict.DetailMin, verdict.FireReason)
	return err
}

// GetRecentRideSafetyAlerts returns the most recent alerts for an order,
// newest first, for the customer tracking surface (RH-011). Reason text is
// capped to keep the payload small and free of free-form leakage.
func (r *PostgresTrackingRepo) GetRecentRideSafetyAlerts(ctx context.Context, orderID uuid.UUID, since time.Time, limit int) ([]domain.RideSafetyAlertRecord, error) {
	if limit <= 0 || limit > 20 {
		limit = 5
	}
	rows, err := r.db.QueryxContext(ctx, `
		SELECT alert_kind,
		       COALESCE(detail_km, 0) AS detail_km,
		       COALESCE(detail_min, 0) AS detail_min,
		       LEFT(COALESCE(reason, ''), 120) AS reason,
		       created_at
		FROM ride_safety_alerts
		WHERE order_id = $1 AND created_at >= $2
		ORDER BY created_at DESC
		LIMIT $3`, orderID, since, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.RideSafetyAlertRecord{}
	for rows.Next() {
		var rec domain.RideSafetyAlertRecord
		var kind string
		if err := rows.Scan(&kind, &rec.DetailKM, &rec.DetailMin, &rec.Reason, &rec.CreatedAt); err != nil {
			return nil, err
		}
		rec.Kind = domain.RideSafetyAlertKind(kind)
		out = append(out, rec)
	}
	return out, rows.Err()
}
