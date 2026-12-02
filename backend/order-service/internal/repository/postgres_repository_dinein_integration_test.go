package repository

import (
	"context"
	"database/sql"
	"os"
	"testing"

	"github.com/google/uuid"
	_ "github.com/lib/pq"

	"tembus/order-service/internal/domain"
)

// dineInConfigStub hanya melayani GetIntConfig yang dipakai insertOrder.
type dineInConfigStub struct{ domain.ConfigRepository }

func (dineInConfigStub) GetIntConfig(context.Context, string, int) int { return 2500 }

// PARITY-2026-009 regression: dine-in orders have no tax rule and no pricing
// snapshot. Both columns are nullable but jsonb rejects ” as invalid JSON, so
// the insert must send NULL. Before the fix this path answered 500 22P02.
func TestCreateDineInOrderAcceptsEmptyTaxRuleAndPricingSnapshot(t *testing.T) {
	dsn := os.Getenv("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL is not configured")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	if err := db.PingContext(ctx); err != nil {
		t.Fatal(err)
	}

	var customerID string
	if err := db.QueryRowContext(ctx, `SELECT id::text FROM users WHERE role = 'customer' LIMIT 1`).Scan(&customerID); err != nil {
		t.Skipf("no customer fixture available: %v", err)
	}

	orderID := uuid.NewString()
	order := &domain.Order{
		ID:              orderID,
		OrderNumber:     "PARITY009-" + orderID[:8],
		CustomerID:      customerID,
		Model:           "p2p",
		Status:          domain.StatusPending,
		PickupLat:       -6.2,
		PickupLng:       106.8,
		PickupAddress:   "dine-in test pickup",
		DropoffLat:      -6.2,
		DropoffLng:      106.8,
		DropoffAddress:  "dine-in test dropoff",
		BasePriceIDR:    0,
		TotalPriceIDR:   0,
		ServiceSubType:  "dine_in",
		ServiceCategory: domain.CanonicalDineIn,
	}
	defer func() {
		_, _ = db.ExecContext(ctx, `DELETE FROM orders WHERE id = $1::uuid`, orderID)
	}()

	repo := NewPostgresRepository(db, db, dineInConfigStub{})
	if err := repo.Create(ctx, order); err != nil {
		t.Fatalf("create dine-in order: %v", err)
	}

	var taxRule *string
	var pricingSnapshot *string
	if err := db.QueryRowContext(ctx, `
		SELECT tax_rule_code, pricing_snapshot::text FROM orders WHERE id = $1::uuid`, orderID,
	).Scan(&taxRule, &pricingSnapshot); err != nil {
		t.Fatalf("read inserted order: %v", err)
	}
	if taxRule != nil {
		t.Fatalf("expected NULL tax_rule_code, got %q", *taxRule)
	}
	if pricingSnapshot != nil {
		t.Fatalf("expected NULL pricing_snapshot, got %q", *pricingSnapshot)
	}
}
