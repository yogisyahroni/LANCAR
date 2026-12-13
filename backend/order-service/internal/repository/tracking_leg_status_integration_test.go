package repository

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"tembus/order-service/internal/domain"
)

// A GPS fix must attach to the leg it was recorded under for the whole life of
// that leg, including the handover.
//
// The statuses a fix could attach to used to be an allow-list that omitted
// delivering and handed_over - exactly the two statuses that cover the handover.
// The result was order_leg_id NULL while the parcel was in the courier's hands,
// so the chain of custody went blank in the phase that is audited most.
//
// This runs against Postgres rather than a mock because the defect lived entirely
// in a SQL predicate. Both writers are covered, and both status vocabularies
// (parcel: picked_up/in_transit/delivering/handed_over, ride: accepted/on_trip),
// so a future narrowing of either list fails here.
//
// Terminal legs are deliberately not exercised here: excluding them is behaviour
// that predates this change and is unchanged. The predicate assertion below pins
// the terminal set instead, which avoids minting delivered legs (their incentive
// trigger writes an append-only ledger row that would then leak into the fixture).
func TestGPSTrailAttachesToLegDuringHandover(t *testing.T) {
	db := openTrackingTestDB(t)
	repo := NewPostgresTrackingRepo(db)
	ctx := context.Background()

	courierID, customerID := trackingFixtureUsers(t, db)

	for _, status := range []string{"pending", "assigned", "accepted", "picked_up", "in_transit", "delivering", "handed_over", "on_trip"} {
		t.Run("active/"+status, func(t *testing.T) {
			startedAt := time.Now().Add(-time.Second)
			orderID, legID := trackingFixtureLeg(t, db, customerID, courierID, status)
			t.Cleanup(func() {
				// courier_gps_logs.order_leg_id references order_legs, so the
				// trail has to go before the cascade can remove the leg.
				if _, err := db.Exec(`DELETE FROM courier_gps_logs WHERE courier_id = $1 AND recorded_at >= $2`,
					courierID, startedAt); err != nil {
					t.Logf("gps trail cleanup: %v", err)
				}
			})

			// Single-fix writer: the subquery form.
			if err := repo.SaveGPSLog(ctx, courierID, &orderID, trackingTestFix(), false, nil); err != nil {
				t.Fatalf("SaveGPSLog() error = %v", err)
			}
			if got := lastRecordedLegID(t, db, courierID); got != legID.String() {
				t.Fatalf("order_leg_id = %q, want %s: a %q leg still holds the parcel", got, legID, status)
			}

			// Batch writer: the resolved-once-per-batch form.
			if err := repo.SaveGPSLogBatch(ctx, courierID, []domain.GPSLogEntry{{OrderID: &orderID, Location: trackingTestFix()}}); err != nil {
				t.Fatalf("SaveGPSLogBatch() error = %v", err)
			}
			if got := lastRecordedLegID(t, db, courierID); got != legID.String() {
				t.Fatalf("batch order_leg_id = %q, want %s", got, legID)
			}
		})
	}
}

// The predicate must classify a status nobody has written yet as active.
// order_legs.status has no CHECK constraint, so an allow-list silently drops any
// status added later; that is the class of bug this guards against.
func TestLegActivePredicateTreatsUnknownStatusAsActive(t *testing.T) {
	const want = "NOT IN ('delivered', 'completed', 'cancelled', 'failed', 'rejected')"

	if got := legActivePredicate(""); got != "status "+want {
		t.Fatalf("legActivePredicate(\"\") = %q", got)
	}
	if got := legActivePredicate("ol"); got != "ol.status "+want {
		t.Fatalf("legActivePredicate(\"ol\") = %q", got)
	}
}

func openTrackingTestDB(t *testing.T) *sqlx.DB {
	t.Helper()
	dsn := os.Getenv("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL is not configured")
	}
	db, err := sqlx.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("open postgres: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Ping(); err != nil {
		t.Fatalf("ping postgres: %v", err)
	}
	return db
}

func trackingTestFix() domain.GPSLocation {
	return domain.GPSLocation{
		Latitude:  -6.20903,
		Longitude: 106.82043,
		Accuracy:  6,
		Timestamp: time.Now(),
	}
}

func trackingFixtureUsers(t *testing.T, db *sqlx.DB) (courierID, customerID uuid.UUID) {
	t.Helper()
	if err := db.QueryRow(`SELECT id FROM users ORDER BY id OFFSET 1 LIMIT 1`).Scan(&courierID); err != nil {
		t.Fatalf("find fixture courier: %v", err)
	}
	if err := db.QueryRow(`SELECT id FROM users ORDER BY id LIMIT 1`).Scan(&customerID); err != nil {
		t.Fatalf("find fixture customer: %v", err)
	}
	return courierID, customerID
}

// trackingFixtureLeg creates an order owned by customerID with one leg in the
// requested status, held by courierID. courier_id and assigned_at are stamped for
// every status so the order_legs_active_work_requires_courier CHECK holds.
//
// The parent order is created as 'pending', not 'searching'. A leg may only carry a
// courier from the accepting transition onward, and trg_no_courier_while_searching
// enforces exactly that: a courier-bearing leg under a searching order is rejected.
// This fixture needs a courier on the leg for every status it exercises, so the
// order has to be past the searching phase for the row to be legal at all. Making the
// fixture legal is the point; the trigger is not loosened to accommodate it.
func trackingFixtureLeg(t *testing.T, db *sqlx.DB, customerID, courierID uuid.UUID, status string) (uuid.UUID, uuid.UUID) {
	t.Helper()
	orderID := uuid.New()
	legID := uuid.New()

	tx, err := db.Beginx()
	if err != nil {
		t.Fatalf("begin fixture tx: %v", err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.Exec(`
		INSERT INTO orders
			(id, order_number, customer_id, model, status, pickup_location, pickup_address,
			 dropoff_location, dropoff_address, base_price_idr, total_price_idr, ppn_idr, mdr_idr,
			 service_category)
		VALUES ($1, $2, $3, 'p2p', 'pending',
			ST_SetSRID(ST_MakePoint(106.8, -6.2), 4326), 'pickup gps leg status',
			ST_SetSRID(ST_MakePoint(106.81, -6.21), 4326), 'dropoff gps leg status',
			100000, 100000, 0, 0, 'package_on_demand')`,
		orderID, "gps-leg-"+orderID.String()[:12], customerID); err != nil {
		t.Fatalf("insert fixture order: %v", err)
	}
	if _, err := tx.Exec(`
		INSERT INTO order_legs (id, order_id, leg_number, status, courier_id, assigned_at, assigned_fee_idr)
		VALUES ($1, $2, 1, $3, $4, NOW(), 10000)`,
		legID, orderID, status, courierID); err != nil {
		t.Fatalf("insert fixture leg (%s): %v", status, err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit fixture: %v", err)
	}

	t.Cleanup(func() { deleteFixtureOrderCascade(t, db.DB, orderID.String()) })
	return orderID, legID
}

// lastRecordedLegID reads back what the writer actually stored, as text so a
// NULL is distinguishable from an empty string.
func lastRecordedLegID(t *testing.T, db *sqlx.DB, courierID uuid.UUID) string {
	t.Helper()
	var legID sql.NullString
	if err := db.QueryRow(`
		SELECT order_leg_id::text FROM courier_gps_logs
		 WHERE courier_id = $1
		 ORDER BY recorded_at DESC, id DESC
		 LIMIT 1`, courierID).Scan(&legID); err != nil {
		t.Fatalf("read back gps log: %v", err)
	}
	if !legID.Valid {
		return ""
	}
	return legID.String
}

// GetPreviousFix is the ingest integrity anchor, so it must read the same three
// facts the anomaly detector uses (latitude, longitude, timestamp) without
// touching the partitioned GPS log.
//
// It exists because the log lookup planned across every partition - 15.7 ms of
// planning against 1.1 ms of execution - for fields the single-row profile
// already carries. This pins the substitution to the database: write a profile
// location, read it back through the new method, and confirm a courier with no
// location yields (nil, nil) rather than year zero.
func TestGetPreviousFixReadsProfileNotPartitionedLog(t *testing.T) {
	db := openTrackingTestDB(t)
	repo := NewPostgresTrackingRepo(db)
	ctx := context.Background()

	// A courier with no stored location must read as "no previous fix".
	// The detector treats nil as a first sample and skips anomaly judgement.
	if got, err := repo.GetPreviousFix(ctx, uuid.New()); err != nil || got != nil {
		t.Fatalf("GetPreviousFix(unknown) = (%v, %v), want (nil, nil)", got, err)
	}

	// Pick a courier that actually owns a profile row, and put its location back
	// afterwards so the test leaves no residue in the shared fixture data.
	var courierID uuid.UUID
	var prevLat, prevLng sql.NullFloat64
	var prevAt sql.NullTime
	if err := db.QueryRow(`
		SELECT user_id,
		       ST_Y(current_location::geometry), ST_X(current_location::geometry),
		       last_location_at
		  FROM courier_profiles
		 WHERE user_id IS NOT NULL
		 ORDER BY id
		 LIMIT 1`).Scan(&courierID, &prevLat, &prevLng, &prevAt); err != nil {
		t.Fatalf("find courier with profile: %v", err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec(`
			UPDATE courier_profiles
			   SET current_location = CASE WHEN $2::float8 IS NULL THEN NULL
			                               ELSE ST_SetSRID(ST_MakePoint($3, $2), 4326) END,
			       last_location_at = $4
			 WHERE user_id = $1`, courierID, prevLat, prevLng, prevAt); err != nil {
			t.Logf("restore profile location: %v", err)
		}
	})

	const (
		lat = -6.20903
		lng = 106.82043
	)
	if _, err := db.Exec(`
		UPDATE courier_profiles
		   SET current_location = ST_SetSRID(ST_MakePoint($2, $1), 4326),
		       last_location_at = NOW()
		 WHERE user_id = $3`, lat, lng, courierID); err != nil {
		t.Fatalf("seed profile location: %v", err)
	}

	got, err := repo.GetPreviousFix(ctx, courierID)
	if err != nil {
		t.Fatalf("GetPreviousFix() error = %v", err)
	}
	if got == nil {
		t.Fatal("GetPreviousFix() = nil, want the stored profile location")
	}
	if delta := got.Latitude - lat; delta > 1e-6 || delta < -1e-6 {
		t.Fatalf("latitude = %v, want %v", got.Latitude, lat)
	}
	if delta := got.Longitude - lng; delta > 1e-6 || delta < -1e-6 {
		t.Fatalf("longitude = %v, want %v", got.Longitude, lng)
	}
	if got.Timestamp.IsZero() {
		t.Fatal("timestamp is zero, want the profile's last_location_at")
	}
}
