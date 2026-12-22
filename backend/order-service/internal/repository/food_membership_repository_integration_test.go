package repository

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	_ "github.com/lib/pq"
)

func TestFoodMembershipPaymentLifecycleAgainstStagingSchema(t *testing.T) {
	dsn := os.Getenv("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL is not configured")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	// Jangan `defer db.Close()`: defer berjalan sebelum t.Cleanup, sehingga
	// pembersihan baris mengenai database yang sudah tertutup dan (karena
	// galatnya ditelan) sisanya tertinggal sampai run berikutnya. t.Cleanup
	// berjalan LIFO: daftar paling awal = eksekusi paling akhir.
	t.Cleanup(func() { _ = db.Close() })
	if err := db.PingContext(context.Background()); err != nil {
		t.Fatal(err)
	}

	// The user and plan are created here rather than taken from seed data. This test
	// used to hardcode both ids, which meant it only passed on a database someone had
	// already seeded: on a freshly migrated database it failed the
	// food_membership_entitlements_plan_id_fkey constraint. A test that needs another
	// test's leftovers is not testing the schema, it is testing the order the suite ran
	// in, so the fixture is now owned by the test.
	userID := uuid.NewString()
	planID := uuid.NewString()
	orderID := uuid.NewString()
	key := "staging-membership-" + uuid.NewString()
	intentID := uuid.NewString()
	repo := NewFoodMembershipRepository(db)

	ctx := context.Background()
	if _, err := db.ExecContext(ctx, `
		INSERT INTO users (id, phone_number, full_name, role)
		VALUES ($1::uuid, $2, 'Food membership integration fixture', 'customer')`,
		userID, "+628"+strings.ReplaceAll(userID, "-", "")[:12]); err != nil {
		t.Fatalf("insert fixture user: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO food_membership_plans (id, name, monthly_fee_idr, free_delivery_cap_idr)
		VALUES ($1::uuid, $2, 49000, 50000)`,
		planID, "Integration plan "+planID[:8]); err != nil {
		t.Fatalf("insert fixture plan: %v", err)
	}
	// The plan is removed last: the entitlement references it, and the entitlement is
	// deleted by the deferred cleanup below this one runs in reverse order.
	t.Cleanup(func() {
		_, _ = db.Exec(`DELETE FROM food_membership_plans WHERE id = $1::uuid`, planID)
		_, _ = db.Exec(`DELETE FROM users WHERE id = $1::uuid`, userID)
	})

	entitlement, err := repo.CreatePendingFoodMembership(context.Background(), userID, planID, key)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = db.Exec(`DELETE FROM food_membership_subsidy_ledger WHERE entitlement_id = $1::uuid`, entitlement.ID)
		_, _ = db.Exec(`DELETE FROM food_membership_payment_events WHERE entitlement_id = $1::uuid`, entitlement.ID)
		_, _ = db.Exec(`DELETE FROM food_membership_entitlements WHERE id = $1::uuid`, entitlement.ID)
	}()

	active, err := repo.ApplyFoodMembershipPaymentEvent(context.Background(), entitlement.ID, "SUCCEEDED", intentID, "provider-staging-1", key+"-success")
	if err != nil {
		t.Fatal(err)
	}
	if active.Status != "active" || active.CurrentPeriodEnd.IsZero() || active.CurrentPeriodEnd.Before(active.CurrentPeriodStart) {
		t.Fatalf("expected active entitlement with a valid period, got %+v", active)
	}
	renewed, err := repo.ApplyFoodMembershipPaymentEvent(context.Background(), entitlement.ID, "SUCCEEDED", intentID, "provider-staging-renewal", key+"-renewal")
	if err != nil {
		t.Fatal(err)
	}
	if !renewed.CurrentPeriodEnd.After(active.CurrentPeriodEnd) {
		t.Fatalf("successful renewal must extend the active period: before=%s after=%s", active.CurrentPeriodEnd, renewed.CurrentPeriodEnd)
	}
	if err := repo.RecordFoodMembershipSubsidy(context.Background(), entitlement.ID, orderID, 1); err != nil {
		t.Fatal(err)
	}
	activeAfterSubsidy, _, err := repo.GetActiveFoodMembership(context.Background(), userID)
	if err != nil {
		t.Fatal(err)
	}
	if activeAfterSubsidy == nil || activeAfterSubsidy.FreeDeliveryUsedIDR != 1 {
		t.Fatalf("expected one authoritative subsidy ledger unit, got %+v", activeAfterSubsidy)
	}

	duplicate, err := repo.ApplyFoodMembershipPaymentEvent(context.Background(), entitlement.ID, "SUCCEEDED", intentID, "provider-staging-1", key+"-success")
	if err != nil {
		t.Fatal(err)
	}
	if duplicate.Status != "active" {
		t.Fatalf("same event replay changed entitlement: %+v", duplicate)
	}

	if _, err := repo.ApplyFoodMembershipPaymentEvent(context.Background(), entitlement.ID, "REFUNDED", intentID, "provider-staging-2", key+"-success"); err == nil {
		t.Fatal("expected idempotency-key reuse with different payment result to fail")
	}

	grace, err := repo.ApplyFoodMembershipPaymentEvent(context.Background(), entitlement.ID, "FAILED", intentID, "provider-staging-3", key+"-failed")
	if err != nil {
		t.Fatal(err)
	}
	if grace.Status != "grace" {
		t.Fatalf("expected active payment failure to enter grace, got %+v", grace)
	}

	refunded, err := repo.ApplyFoodMembershipPaymentEvent(context.Background(), entitlement.ID, "REFUNDED", intentID, "provider-staging-4", key+"-refunded")
	if err != nil {
		t.Fatal(err)
	}
	if refunded.Status != "refunded" {
		t.Fatalf("expected refund to become terminal refunded, got %+v", refunded)
	}
	if activeAfterRefund, _, err := repo.GetActiveFoodMembership(context.Background(), userID); err != nil {
		t.Fatal(err)
	} else if activeAfterRefund != nil {
		t.Fatalf("refunded entitlement must not remain eligible: %+v", activeAfterRefund)
	}
}
