package repository

import (
	"context"
	"database/sql"
	"os"
	"testing"

	"github.com/google/uuid"
	_ "github.com/lib/pq"

	"tembus/auth-service/internal/domain"
)

// Regression for the second instance of the same root cause as
// BUG-MERCHANT-TRANSITION-001: one placeholder used both as an assigned value
// and as the right-hand side of a text comparison.
//
//	SET status = $1,
//	    onboarding_status = CASE WHEN $1 = 'suspended' THEN ...
//
// Postgres deduced `text` from the comparison and `character varying` from the
// column, then rejected the whole statement before executing it:
//
//	inconsistent types deduced for parameter $1 ... text versus character varying (42P08)
//
// Verified with PREPARE against a real database. The user-visible effect was
// that SuspendCourier always failed, so a courier could never be suspended.
//
// These tests exercise the repository method itself, because the bug was
// invisible to compilation and to any test that replaced the repository with a
// double.

func openCourierStatusDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEMBUS_TEST_DATABASE_URL")
	if dsn == "" {
		dsn = os.Getenv("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL")
	}
	if dsn == "" {
		if os.Getenv("CI") != "" {
			t.Fatalf("database DSN is required in CI for the courier status regression test")
		}
		t.Skip("skip: butuh TEMBUS_TEST_DATABASE_URL / TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL; jalankan dengan DSN untuk mengaktifkan")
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

// insertCourierUser creates a user and its courier profile, returning the
// profile id (not the user id - UpdateStatus takes the profile id).
func insertCourierUser(t *testing.T, ctx context.Context, db *sql.DB) string {
	t.Helper()
	userID := uuid.NewString()
	phone := "+62888" + uuid.NewString()[:9]
	if _, err := db.ExecContext(ctx, `
		INSERT INTO users (id, phone_number, full_name, role, status, is_verified)
		VALUES ($1, $2, 'Courier Status Regression', 'courier', 'active', true)`,
		userID, phone); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	var profileID string
	// Seeded as an already-active courier on purpose: the guard trigger only
	// allows ACTIVE -> SUSPENDED, and an active courier is the real subject of
	// a suspension. Activation itself requires approved verification,
	// is_verified, and a passed checklist - the trigger enforces that on INSERT
	// too, so all three are set here rather than walked through DRAFT.
	if err := db.QueryRowContext(ctx, `
		INSERT INTO courier_profiles (
			user_id, onboarding_status, verification_status, is_verified, onboarding_checklist
		) VALUES ($1, 'ACTIVE', 'approved', TRUE, '{"passed": true}'::jsonb)
		RETURNING id::text`,
		userID).Scan(&profileID); err != nil {
		t.Fatalf("seed courier profile: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), `DELETE FROM courier_profiles WHERE id = $1`, profileID)
		_, _ = db.ExecContext(context.Background(), `DELETE FROM users WHERE id = $1`, userID)
	})
	return profileID
}

func TestUpdateCourierStatusExecutesAndAppliesSuspension(t *testing.T) {
	db := openCourierStatusDB(t)
	repo := NewPostgresRepository(db, db)
	ctx := context.Background()
	profileID := insertCourierUser(t, ctx, db)

	// This call is the regression: before the fix it returned 42P08 instead of
	// changing anything.
	if err := repo.UpdateStatus(ctx, profileID, domain.CourierStatusSuspended); err != nil {
		t.Fatalf("UpdateStatus must execute (42P08 regression): %v", err)
	}

	var status string
	var onboarding, verification sql.NullString
	if err := db.QueryRowContext(ctx, `
		SELECT status, onboarding_status, verification_status
		FROM courier_profiles WHERE id = $1`, profileID).
		Scan(&status, &onboarding, &verification); err != nil {
		t.Fatalf("read courier profile: %v", err)
	}
	if status != string(domain.CourierStatusSuspended) {
		t.Fatalf("status = %q, want %q", status, domain.CourierStatusSuspended)
	}
	// The CASE arms are the second half of the same statement; if the parameter
	// typing regressed they could not have run at all.
	if onboarding.String != "SUSPENDED" {
		t.Errorf("onboarding_status = %q, want SUSPENDED", onboarding.String)
	}
	if verification.String != "suspended" {
		t.Errorf("verification_status = %q, want suspended", verification.String)
	}
}

func TestUpdateCourierStatusLeavesOtherStatusesAlone(t *testing.T) {
	db := openCourierStatusDB(t)
	repo := NewPostgresRepository(db, db)
	ctx := context.Background()
	profileID := insertCourierUser(t, ctx, db)

	// A non-suspending status must still execute and must not touch the
	// onboarding/verification CASE arms.
	if err := repo.UpdateStatus(ctx, profileID, domain.CourierStatusActive); err != nil {
		t.Fatalf("UpdateStatus(active) must execute: %v", err)
	}
	var status string
	var onboarding, verification sql.NullString
	if err := db.QueryRowContext(ctx, `
		SELECT status, onboarding_status, verification_status
		FROM courier_profiles WHERE id = $1`, profileID).
		Scan(&status, &onboarding, &verification); err != nil {
		t.Fatalf("read courier profile: %v", err)
	}
	if status != string(domain.CourierStatusActive) {
		t.Fatalf("status = %q, want active", status)
	}
	if onboarding.String == "SUSPENDED" {
		t.Errorf("a non-suspending update must not mark onboarding as SUSPENDED")
	}
}
