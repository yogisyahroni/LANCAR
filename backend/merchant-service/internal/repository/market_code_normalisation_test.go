package repository

import (
	"context"
	"database/sql"
	"os"
	"testing"

	"github.com/google/uuid"
	_ "github.com/lib/pq"

	"tembus/merchant-service/internal/domain"
)

// Regression for the market_code normalisation audit
// (docs/bug-sweep/MARKET-CODE-AUDIT.md).
//
// market_code is not stored consistently across tables: `merchants` keeps it
// upper-cased (a trigger forces that), while `courier_market_configs` keeps it
// lower-cased, and policy rows can be written either way. QualityScore compared
// them directly:
//
//	AND (p.market_code = m.market_code OR p.market_code = '*')
//
// Measured on a real database: a policy written 'id' does NOT match a merchant
// at 'ID' without normalisation (0 rows) and does match with lower() on both
// sides (1 row). The effect was silent - the merchant fell back to the '*'
// policy, so a market-specific policy was never applied.
//
// Two mistakes were made building this test, and both are guarded against here:
//   1. it once ran a COPY of the SQL instead of calling QualityScore, so
//      mutations to the production query never touched it;
//   2. it once picked an arbitrary merchant, which happened to be lower-cased,
//      so the un-normalised comparison matched and the test passed vacuously.
//
// The test therefore calls the production method, on a merchant it creates
// itself with an upper-cased market code.

func openQualityDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEMBUS_MERCHANT_FINANCE_TEST_DATABASE_URL")
	if dsn == "" {
		dsn = os.Getenv("TEMBUS_TEST_DATABASE_URL")
	}
	if dsn == "" {
		if os.Getenv("CI") != "" {
			t.Fatalf("database DSN is required in CI for the market normalisation regression")
		}
		t.Skip("skip: butuh DSN; jalankan dengan DSN untuk mengaktifkan")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.Ping(); err != nil {
		t.Fatalf("ping db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// createMerchantWithUpperCaseMarket builds its own merchant so the test does
// not depend on whatever market_code other fixtures happen to carry.
func createMerchantWithUpperCaseMarket(t *testing.T, ctx context.Context, db *sql.DB) (string, string) {
	t.Helper()
	userID := uuid.NewString()
	if _, err := db.ExecContext(ctx, `
		INSERT INTO users (id, phone_number, full_name, role, status, is_verified)
		VALUES ($1, $2, 'Market Normalisation Owner', 'merchant', 'active', true)`,
		userID, "+62889"+uuid.NewString()[:8]); err != nil {
		t.Fatalf("seed owner user: %v", err)
	}
	merchantID := uuid.NewString()
	// Lower-case in the INSERT on purpose: the guard trigger upper-cases it, and
	// the test then reads back what was actually stored.
	if _, err := db.ExecContext(ctx, `
		INSERT INTO merchants (id, user_id, nama_toko, alamat, market_code, is_open)
		VALUES ($1, $2, 'Market Normalisation', 'Jl. Uji No. 1', 'id-jk', TRUE)`,
		merchantID, userID); err != nil {
		t.Fatalf("seed merchant: %v", err)
	}
	var storedMarket string
	if err := db.QueryRowContext(ctx, `
		SELECT market_code FROM merchants WHERE id = $1`, merchantID).Scan(&storedMarket); err != nil {
		t.Fatalf("read stored market_code: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(),
			`DELETE FROM merchant_quality_scorecards WHERE merchant_id = $1`, merchantID)
		_, _ = db.ExecContext(context.Background(),
			`DELETE FROM merchants WHERE id = $1`, merchantID)
		_, _ = db.ExecContext(context.Background(),
			`DELETE FROM users WHERE id = $1`, userID)
	})
	return merchantID, storedMarket
}

func TestQualityScoreSelectsLowerCaseMarketPolicy(t *testing.T) {
	db := openQualityDB(t)
	ctx := context.Background()
	merchantID, storedMarket := createMerchantWithUpperCaseMarket(t, ctx, db)

	// The whole point: the stored value must be upper-cased, otherwise the
	// un-normalised comparison matches and this test proves nothing.
	if storedMarket == toLowerASCII(storedMarket) {
		t.Fatalf("merchant market_code %q is not upper-cased; the guard trigger did not run "+
			"and the test would be vacuous", storedMarket)
	}

	// A market-specific policy written in LOWER case - the shape that silently
	// lost before the fix.
	policyVersion := "market-normalisation-" + uuid.NewString()[:8]
	lowerMarket := toLowerASCII(storedMarket)
	// The market-specific policy is deliberately OLDER than the wildcard policy
	// (effective_from - 1 day). Otherwise it wins on effective_from alone and the
	// ORDER BY market-priority arm is never exercised - a mutation removing that
	// arm survived until this was fixed.
	if _, err := db.ExecContext(ctx, `
		INSERT INTO merchant_quality_policies (
			policy_version, market_code, window_days, is_active, effective_from,
			acceptance_weight, prep_accuracy_weight, item_availability_weight,
			customer_review_weight, refund_cancel_weight, safety_policy_weight,
			search_min_score, ads_min_score, apply_to_search, apply_to_ads
		) VALUES ($1, $2, 30, TRUE, NOW() - INTERVAL '1 day', 0.2, 0.2, 0.15, 0.2, 0.15, 0.1, 70, 70, FALSE, FALSE)`,
		policyVersion, lowerMarket); err != nil {
		t.Fatalf("insert lower-case market policy: %v", err)
	}
	t.Cleanup(func() {
		// Order matters: merchant_quality_scorecards.policy_id references the
		// policy row, so the policy cannot be deleted while a scorecard still
		// points at it. This cleanup runs BEFORE the merchant cleanup (t.Cleanup
		// is LIFO), so it removes the scorecards itself instead of relying on a
		// later step.
		//
		// Scorecards are immutable in production: a trigger rejects DELETE. The
		// existing quality integration test disables it for cleanup, so the same
		// is done here - scoped to this merchant's rows and re-enabled at once.
		_, _ = db.ExecContext(context.Background(),
			`ALTER TABLE merchant_quality_scorecards DISABLE TRIGGER trg_prevent_merchant_quality_scorecard_mutation`)
		_, _ = db.ExecContext(context.Background(),
			`DELETE FROM merchant_quality_scorecards WHERE merchant_id = $1`, merchantID)
		_, _ = db.ExecContext(context.Background(),
			`ALTER TABLE merchant_quality_scorecards ENABLE TRIGGER trg_prevent_merchant_quality_scorecard_mutation`)
		_, _ = db.ExecContext(context.Background(),
			`DELETE FROM merchant_quality_policies WHERE policy_version = $1`, policyVersion)
	})

	// Call the PRODUCTION method. Mutating its query must break this test.
	// QualityScore lives on the optional capability interface, so the call goes
	// through a type assertion - the same shape the other quality test uses.
	qualityRepo, ok := NewPostgresReportRepository(db, db).(domain.MerchantQualityRepository)
	if !ok {
		t.Fatal("postgres report repository does not implement merchant quality repository")
	}
	score, err := qualityRepo.QualityScore(ctx, merchantID)
	if err != nil {
		t.Fatalf("quality score: %v", err)
	}
	if score.PolicyVersion != policyVersion {
		t.Fatalf("selected policy = %q, want the lower-case market-specific %q "+
			"(normalisation missing?)", score.PolicyVersion, policyVersion)
	}

	// Spell out the measured behaviour: the comparison without lower() does not
	// match this merchant, which is what made the bug real.
	var withoutNormalisation int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM merchant_quality_policies p
		JOIN merchants m ON m.id = $1
		WHERE p.policy_version = $2 AND p.market_code = m.market_code`,
		merchantID, policyVersion).Scan(&withoutNormalisation); err != nil {
		t.Fatalf("count without normalisation: %v", err)
	}
	if withoutNormalisation != 0 {
		t.Fatalf("comparison without lower() matched %d row(s); the fixture no longer "+
			"reproduces the bug this test guards", withoutNormalisation)
	}

	// And the fold is what makes it match.
	var withNormalisation int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM merchant_quality_policies p
		JOIN merchants m ON m.id = $1
		WHERE p.policy_version = $2 AND LOWER(p.market_code) = LOWER(m.market_code)`,
		merchantID, policyVersion).Scan(&withNormalisation); err != nil {
		t.Fatalf("count with normalisation: %v", err)
	}
	if withNormalisation != 1 {
		t.Fatalf("lower() on both sides matched %d row(s), want 1", withNormalisation)
	}
}

// toLowerASCII lowers ASCII letters only; market codes are ASCII by contract.
func toLowerASCII(s string) string {
	out := []rune(s)
	for i, r := range out {
		if r >= 'A' && r <= 'Z' {
			out[i] = r + ('a' - 'A')
		}
	}
	return string(out)
}

var _ = domain.MerchantQualityScore{}
