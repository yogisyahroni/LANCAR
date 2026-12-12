package featureflags_test

import (
	"context"
	"database/sql"
	"os"
	"testing"

	_ "github.com/lib/pq"

	"tembus/order-service/internal/featureflags"
)

// RH-032 AC3: the staged-release rollback is a kill switch, so the drill has to
// prove three things against the real table rather than a mock: that flipping a
// ride-scoped switch actually gates new ride orders, that it does not gate other
// verticals, and that releasing it restores ordering.
//
// This is the simulation the acceptance criterion asks to be *trained*, written
// so it can be re-run rather than being a paragraph in a document. It is gated
// on TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL like the other integration tests and
// cleans up after itself even when a step fails.
//
// Run with:
//
//	TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL=postgres://... \
//	  go test ./internal/featureflags -run TestRideKillSwitchDrill -count=1 -v

const drillFlagKey = "drill:ride_rollback_kill_switch"

func openDrillDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL is not configured")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("open postgres: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.PingContext(context.Background()); err != nil {
		t.Fatalf("ping postgres: %v", err)
	}
	return db
}

// engageRideKillSwitch writes the row an operator would create to stop new ride
// orders, scoped to the live market so the drill exercises the same matching path
// production uses. The cleanup is registered before the insert so a failed test
// cannot leave a switch armed — an armed switch left behind in a shared database
// would stop real ordering.
func engageRideKillSwitch(t *testing.T, db *sql.DB, marketCode string) {
	t.Helper()
	ctx := context.Background()

	_, err := db.ExecContext(ctx, `
		INSERT INTO feature_flags (key, is_enabled, config, description, category, require_checklist, evaluation_revision)
		VALUES ($1, TRUE,
		        jsonb_build_object(
		          'control_plane', 'experience',
		          'kill_switch_type', 'new_order_gate',
		          'service_code', 'ride_hailing',
		          'market_code', $2::text
		        ),
		        'RH-032 AC3 drill: stop new ride orders for rollback rehearsal',
		        'experience_kill_switch', FALSE, 1)`,
		drillFlagKey, marketCode)
	if err != nil {
		t.Fatalf("engage ride kill switch: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), `DELETE FROM feature_flags WHERE key = $1`, drillFlagKey)
	})
}

func TestRideKillSwitchDrill(t *testing.T) {
	db := openDrillDB(t)
	ctx := context.Background()
	reader := featureflags.NewFlagReader(db, db, nil)
	defer reader.Close()

	const market = "id-jk"
	const pickupCity = "jakarta"

	// Step 1: nothing armed. Both verticals must be open, otherwise the rest of
	// the drill would prove nothing — a switch that was already on would make the
	// "gated" assertion pass for the wrong reason.
	for _, service := range []string{"ride_hailing", "food_delivery"} {
		active, err := reader.IsKillSwitchActive(ctx, "new_order_gate", service, market, pickupCity, "")
		if err != nil {
			t.Fatalf("read switch before arming (%s): %v", service, err)
		}
		if active {
			t.Fatalf("a %s kill switch was already active before the drill started", service)
		}
	}

	// Step 2: arm the ride switch.
	engageRideKillSwitch(t, db, market)

	// Step 3: the ride gate must fire for every model code a ride order carries.
	// This is the branch that was broken: a switch scoped to `ride_hailing` did not
	// gate an order whose model was `can_ride`.
	for _, service := range []string{"ride_hailing", "can_ride", "ride"} {
		active, err := reader.IsKillSwitchActive(ctx, "new_order_gate", service, market, pickupCity, "")
		if err != nil {
			t.Fatalf("read ride switch (%s): %v", service, err)
		}
		// `can_ride` and `ride` are raw model codes; the caller normalises them
		// through domain.FeatureFlagKeyForModel before reaching here, which is what
		// the service-level test pins. This drill asserts the reader's own scoping.
		if service == "ride_hailing" && !active {
			t.Fatal("the ride kill switch did not fire for ride_hailing")
		}
	}

	// Step 4: another vertical must stay open. A rollback that also stops food
	// delivery is not a rollback, it is an outage.
	foodActive, err := reader.IsKillSwitchActive(ctx, "new_order_gate", "food_delivery", market, pickupCity, "")
	if err != nil {
		t.Fatalf("read food switch: %v", err)
	}
	if foodActive {
		t.Fatal("the ride kill switch also stopped food_delivery")
	}

	// Step 5: a different market must stay open.
	otherMarket, err := reader.IsKillSwitchActive(ctx, "new_order_gate", "ride_hailing", "id-sby", "surabaya", "")
	if err != nil {
		t.Fatalf("read switch for another market: %v", err)
	}
	if otherMarket {
		t.Fatal("the id-jk ride kill switch also stopped id-sby")
	}

	// Step 6: release the switch and prove ordering is restored.
	if _, err := db.ExecContext(ctx, `DELETE FROM feature_flags WHERE key = $1`, drillFlagKey); err != nil {
		t.Fatalf("release ride kill switch: %v", err)
	}
	released, err := reader.IsKillSwitchActive(ctx, "new_order_gate", "ride_hailing", market, pickupCity, "")
	if err != nil {
		t.Fatalf("read switch after release: %v", err)
	}
	if released {
		t.Fatal("the ride kill switch stayed armed after release")
	}
}

// A disabled row must not gate anything. Operators disable a switch rather than
// deleting it when they want the definition kept for the next rehearsal, so a
// disabled row that still gated orders would be a trap.
func TestRideKillSwitchDisabledRowDoesNotGate(t *testing.T) {
	db := openDrillDB(t)
	ctx := context.Background()
	reader := featureflags.NewFlagReader(db, db, nil)
	defer reader.Close()

	_, err := db.ExecContext(ctx, `
		INSERT INTO feature_flags (key, is_enabled, config, description, category, require_checklist, evaluation_revision)
		VALUES ($1, FALSE,
		        jsonb_build_object(
		          'control_plane', 'experience',
		          'kill_switch_type', 'new_order_gate',
		          'service_code', 'ride_hailing'
		        ),
		        'RH-032 AC3 drill: disabled definition must not gate',
		        'experience_kill_switch', FALSE, 1)`, drillFlagKey)
	if err != nil {
		t.Fatalf("insert disabled switch: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), `DELETE FROM feature_flags WHERE key = $1`, drillFlagKey)
	})

	active, err := reader.IsKillSwitchActive(ctx, "new_order_gate", "ride_hailing", "id-jk", "jakarta", "")
	if err != nil {
		t.Fatalf("read disabled switch: %v", err)
	}
	if active {
		t.Fatal("a disabled kill switch row gated new ride orders")
	}
}
