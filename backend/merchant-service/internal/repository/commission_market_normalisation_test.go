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

// Coverage for the market_code comparison in
// CurrentMerchantCommissionTerms (docs/bug-sweep/MARKET-CODE-AUDIT.md).
//
// CurrentMerchantCommissionTerms joined commission contracts to the merchant by
// raw market_code equality:
//
//	AND contract.market_code = COALESCE(NULLIF(m.market_code, ''), $2::text)
//
// The audit raised this as a risk, on the theory that a contract written in
// lower case would never match a merchant stored upper-cased. Checking the
// schema disproved the premise: trg_validate_merchant_commission_contract runs
// `NEW.market_code := UPPER(...)` on write, and merchants.market_code is NOT
// NULL with a default, so neither side can be lower case in stored data.
//
// LOWER() was added on both sides anyway, as defensive hardening: the join must
// not depend on a trigger in another table continuing to upper-case the value.
// Because the bug is not reproducible, removing LOWER() does NOT fail this test
// - and saying otherwise would be a false claim of protection.
//
// What this test does prove, against a real database: a market-specific approved
// contract is selected instead of the standard fallback, which is the behaviour
// that actually moves money.

func openCommissionTermsDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEMBUS_MERCHANT_FINANCE_TEST_DATABASE_URL")
	if dsn == "" {
		dsn = os.Getenv("TEMBUS_TEST_DATABASE_URL")
	}
	if dsn == "" {
		if os.Getenv("CI") != "" {
			t.Fatalf("database DSN is required in CI for the commission market regression")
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

func TestCommissionTermsMatchesLowerCaseMarketContract(t *testing.T) {
	db := openCommissionTermsDB(t)
	ctx := context.Background()

	// Own merchant, so the test does not depend on whatever market_code other
	// fixtures carry. Inserted lower-case on purpose: the guard trigger
	// upper-cases it, and the stored value is read back below.
	ownerID := uuid.NewString()
	if _, err := db.ExecContext(ctx, `
		INSERT INTO users (id, phone_number, full_name, role, status, is_verified)
		VALUES ($1, $2, 'Commission Terms Owner', 'merchant', 'active', true)`,
		ownerID, "+62886"+uuid.NewString()[:8]); err != nil {
		t.Fatalf("seed owner: %v", err)
	}
	merchantID := uuid.NewString()
	if _, err := db.ExecContext(ctx, `
		INSERT INTO merchants (id, user_id, nama_toko, alamat, market_code, is_open)
		VALUES ($1, $2, 'Commission Terms Test', 'Jl. Uji No. 2', 'id-jk', TRUE)`,
		merchantID, ownerID); err != nil {
		t.Fatalf("seed merchant: %v", err)
	}

	var storedMarket string
	if err := db.QueryRowContext(ctx, `SELECT market_code FROM merchants WHERE id = $1`, merchantID).
		Scan(&storedMarket); err != nil {
		t.Fatalf("read merchant market_code: %v", err)
	}
	if storedMarket == toLowerASCII(storedMarket) {
		t.Fatalf("merchant market_code %q is not upper-cased; the guard trigger did not run "+
			"and the test would be vacuous", storedMarket)
	}

	// A contract for the same market. Written lower-case on purpose: the trigger
	// upper-cases it, and reading it back is what tells us that assumption still
	// holds. Unique contract_version so leftovers from a failed run cannot
	// masquerade as this one.
	contractVersion := "market-normalisation-" + uuid.NewString()[:8]
	lowerMarket := toLowerASCII(storedMarket)
	// Status 'approved' ditolak penjaga validate_merchant_commission_contract
	// bila approval_reference / approved_by / approved_at kosong, jadi ketiganya
	// diisi. effective_from -1 hari agar kontrak berlaku sekarang.
	if _, err := db.ExecContext(ctx, `
		INSERT INTO merchant_commission_contracts (
			merchant_id, market_code, service_code, contract_version,
			commission_percent, effective_from, status,
			approval_reference, approved_by, approved_at
		) VALUES ($1, $2, 'food_delivery', $3, 3.75, NOW() - INTERVAL '1 day', 'approved',
			$4, $5, NOW())`,
		merchantID, lowerMarket, contractVersion, "approval-"+contractVersion, ownerID); err != nil {
		t.Fatalf("seed contract: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(),
			`DELETE FROM merchant_commission_contracts WHERE merchant_id = $1`, merchantID)
		_, _ = db.ExecContext(context.Background(),
			`DELETE FROM merchants WHERE id = $1`, merchantID)
		_, _ = db.ExecContext(context.Background(),
			`DELETE FROM users WHERE id = $1`, ownerID)
	})

	repo := NewPostgresReportRepository(db, db)
	// CurrentMerchantCommissionTerms lives on the optional capability interface,
	// so the call goes through a type assertion - the same shape the other
	// capability tests in this package use.
	commissionRepo, ok := repo.(domain.MerchantCommercialTermsRepository)
	if !ok {
		t.Fatal("postgres report repository does not implement merchant commercial terms repository")
	}
	terms, err := commissionRepo.CurrentMerchantCommissionTerms(ctx, merchantID, storedMarket)
	if err != nil {
		t.Fatalf("current commission terms: %v", err)
	}
	if terms == nil {
		t.Fatal("expected commission terms, got nil")
	}

	// The selected contract must be the lower-cased market contract, not the
	// standard fallback. ContractVersion is what identifies it.
	if terms.ContractVersion != contractVersion {
		t.Fatalf("selected contract_version = %q, want the market-specific %q "+
			"(did the merchant fall back to the standard rate?)", terms.ContractVersion, contractVersion)
	}

	// And the stored contract value must itself be upper-cased - the fact that
	// made the "lower-case contract never matches" theory unreproducible.
	var storedContractMarket string
	if err := db.QueryRowContext(ctx, `
		SELECT market_code FROM merchant_commission_contracts
		WHERE merchant_id = $1 AND contract_version = $2`, merchantID, contractVersion).
		Scan(&storedContractMarket); err != nil {
		t.Fatalf("read contract market_code: %v", err)
	}
	if storedContractMarket != storedMarket {
		t.Fatalf("contract market_code = %q, merchant market_code = %q; the trigger no longer "+
			"normalises the contract side, so the defensive LOWER() in the query is now "+
			"load-bearing and this assumption must be revisited", storedContractMarket, storedMarket)
	}
}
