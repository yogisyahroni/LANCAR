package repository

import (
	"context"
	"database/sql"
	"testing"

	"tembus/merchant-service/internal/domain"
)

// qualityWeights mirrors the policy row that merchant_quality_calculate reads.
// The test asserts score == weighted aggregate of the reported components, so
// it needs the same weights the database used - read from the database, not
// hard-coded, so a policy change keeps the invariant meaningful instead of
// silently breaking the test.
type qualityWeights struct {
	acceptance float64
	prep       float64
	item       float64
	review     float64
	refund     float64
	safety     float64
}

func loadQualityWeights(t *testing.T, ctx context.Context, db *sql.DB, policyVersion string) qualityWeights {
	t.Helper()
	var w qualityWeights
	err := db.QueryRowContext(ctx, `
		SELECT acceptance_weight::float8, prep_accuracy_weight::float8,
		       item_availability_weight::float8, customer_review_weight::float8,
		       refund_cancel_weight::float8, safety_policy_weight::float8
		FROM merchant_quality_policies
		WHERE is_active AND policy_version = $1
		ORDER BY CASE WHEN market_code = '*' THEN 1 ELSE 0 END, effective_from DESC
		LIMIT 1`, policyVersion).Scan(
		&w.acceptance, &w.prep, &w.item, &w.review, &w.refund, &w.safety)
	if err != nil {
		t.Fatalf("load quality policy weights for %s: %v", policyVersion, err)
	}
	total := w.acceptance + w.prep + w.item + w.review + w.refund + w.safety
	if total < 0.99 || total > 1.01 {
		t.Fatalf("policy weights sum to %.4f, expected 1.0 - the aggregate check would be meaningless", total)
	}
	return w
}

func (w qualityWeights) aggregate(c domain.MerchantQualityComponents) float64 {
	return w.acceptance*c.AcceptanceTimeout +
		w.prep*c.PrepAccuracy +
		w.item*c.ItemAvailability +
		w.review*c.CustomerReview +
		w.refund*c.RefundCancel +
		w.safety*c.SafetyPolicy
}
