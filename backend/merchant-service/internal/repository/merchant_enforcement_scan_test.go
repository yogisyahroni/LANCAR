package repository

import (
	"database/sql"
	"errors"
	"testing"
	"time"
)

// Merchant enforcement row scanning, tested without a database.
//
// These functions turn nullable SQL columns into the policy overlay the merchant
// sees (which branch, which menu item, why they were stopped, whether they may
// appeal). The invariants worth pinning:
//   - a NULL column must become an ABSENT value, not the literal "NULL" and not
//     a pointer to an empty string;
//   - a present column must be carried through unchanged;
//   - several optional fields must stay independent - a shared scan variable
//     would make them all point at the last value read, silently attaching the
//     wrong branch or item to an enforcement action;
//   - a scan failure must be returned, never swallowed into an empty result.

// fakeScanner feeds fixed values to Scan in the exact order the caller passes
// its destinations.
type fakeScanner struct {
	values []any
	err    error
}

func (f *fakeScanner) Scan(dest ...any) error {
	if f.err != nil {
		return f.err
	}
	if len(dest) != len(f.values) {
		return errors.New("fakeScanner: destination count mismatch")
	}
	for i, d := range dest {
		switch p := d.(type) {
		case *string:
			*p = f.values[i].(string)
		case *sql.NullString:
			*p = f.values[i].(sql.NullString)
		case *time.Time:
			*p = f.values[i].(time.Time)
		case **time.Time:
			*p = f.values[i].(*time.Time)
		case *int:
			*p = f.values[i].(int)
		case *bool:
			*p = f.values[i].(bool)
		default:
			return errors.New("fakeScanner: unsupported destination type")
		}
	}
	return nil
}

func ns(s string) sql.NullString { return sql.NullString{String: s, Valid: true} }
func nullNS() sql.NullString     { return sql.NullString{} }

// actionValues builds a row with every optional column populated differently,
// so aliasing between optional fields is detectable.
func actionValues() []any {
	t0 := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	t1 := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	return []any{
		"act-1", "merchant-1", "branch",                  // id, merchant_id, scope
		ns("branch-aaa"), ns("Outlet A"), ns("item-xyz"), ns("Nasi Goreng"), // branch/item targets
		ns("checkout"),                                   // capability
		"policy_violation", "repeated late acceptances",  // reason
		ns("Your outlet is paused"), ns("Complete the checklist"), // messages
		"full",                              // disclosure_level
		t0,                                  // effective_from
		(*time.Time)(&t1),                   // effective_until
		"honour_active_orders",              // safe_order_policy
		"active",                            // status
		3,                                   // active_order_count
		true,                                // appeal_eligible
		"ops-1",                             // created_by
		ns("ops-2"),                         // revoked_by
		(*time.Time)(&t1),                   // revoked_at
		t0, t1,                              // created_at, updated_at
	}
}

func TestScanActionCarriesOptionalTargetsIndependently(t *testing.T) {
	action, err := scanMerchantEnforcementAction(&fakeScanner{values: actionValues()})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if action.ID != "act-1" || action.MerchantID != "merchant-1" || action.Scope != "branch" {
		t.Fatalf("identity fields not carried: %+v", action)
	}

	// Each optional pointer must hold ITS OWN value. A shared scan variable
	// would leave all of them pointing at the last one written.
	if action.TargetBranchID == nil || *action.TargetBranchID != "branch-aaa" {
		t.Errorf("TargetBranchID = %v, want branch-aaa", action.TargetBranchID)
	}
	if action.TargetMenuItemID == nil || *action.TargetMenuItemID != "item-xyz" {
		t.Errorf("TargetMenuItemID = %v, want item-xyz", action.TargetMenuItemID)
	}
	if action.TargetBranchName != "Outlet A" {
		t.Errorf("TargetBranchName = %q, want %q", action.TargetBranchName, "Outlet A")
	}
	if action.TargetMenuItemName != "Nasi Goreng" {
		t.Errorf("TargetMenuItemName = %q", action.TargetMenuItemName)
	}
	// The two ID pointers must not be the same address.
	if action.TargetBranchID == action.TargetMenuItemID {
		t.Error("TargetBranchID and TargetMenuItemID alias the same variable")
	}

	if action.Capability != "checkout" {
		t.Errorf("Capability = %q", action.Capability)
	}
	if action.MerchantMessage != "Your outlet is paused" || action.RemediationMessage != "Complete the checklist" {
		t.Errorf("messages not carried: %q / %q", action.MerchantMessage, action.RemediationMessage)
	}
	if action.RevokedBy == nil || *action.RevokedBy != "ops-2" {
		t.Errorf("RevokedBy = %v", action.RevokedBy)
	}
	if action.ActiveOrderCount != 3 || !action.AppealEligible {
		t.Errorf("counts/flags not carried: %d / %v", action.ActiveOrderCount, action.AppealEligible)
	}
	if action.EffectiveUntil == nil || !action.EffectiveUntil.Equal(time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)) {
		t.Errorf("EffectiveUntil not carried: %v", action.EffectiveUntil)
	}
}

func TestScanActionLeavesOptionalFieldsAbsentWhenNull(t *testing.T) {
	t0 := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	values := []any{
		"act-2", "merchant-2", "merchant",
		nullNS(), nullNS(), nullNS(), nullNS(),
		nullNS(),
		"policy_violation", "detail",
		nullNS(), nullNS(),
		"summary",
		t0,
		(*time.Time)(nil),
		"honour_active_orders",
		"active",
		0,
		false,
		"ops-1",
		nullNS(),
		(*time.Time)(nil),
		t0, t0,
	}

	action, err := scanMerchantEnforcementAction(&fakeScanner{values: values})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// NULL must become absent, not the empty string and not the text "NULL".
	if action.TargetBranchID != nil {
		t.Errorf("TargetBranchID must be nil for NULL, got %q", *action.TargetBranchID)
	}
	if action.TargetMenuItemID != nil {
		t.Errorf("TargetMenuItemID must be nil for NULL, got %q", *action.TargetMenuItemID)
	}
	if action.RevokedBy != nil {
		t.Errorf("RevokedBy must be nil for NULL, got %q", *action.RevokedBy)
	}
	if action.EffectiveUntil != nil {
		t.Errorf("EffectiveUntil must be nil for NULL")
	}
	if action.TargetBranchName != "" || action.Capability != "" || action.MerchantMessage != "" {
		t.Errorf("nullable text must be empty when NULL: %q %q %q",
			action.TargetBranchName, action.Capability, action.MerchantMessage)
	}
}

func TestScanActionReturnsScanError(t *testing.T) {
	// A failed scan must not become an empty enforcement action: that would
	// read as "no restrictions" for a merchant who may be suspended.
	action, err := scanMerchantEnforcementAction(&fakeScanner{err: errors.New("column count mismatch")})
	if err == nil {
		t.Fatal("scan failure must be returned")
	}
	if action != nil {
		t.Fatalf("scan failure must not return a partial action, got %+v", action)
	}
}

func appealValues() []any {
	t0 := time.Date(2026, 12, 20, 11, 0, 0, 0, time.UTC)
	t1 := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	return []any{
		"appeal-1", "act-1", "merchant-1",
		"we fixed the checklist", "approved", "looks good",
		t0, (*time.Time)(&t1), ns("ops-9"),
	}
}

func TestScanAppealCarriesReviewerWhenPresent(t *testing.T) {
	appeal, err := scanMerchantEnforcementAppeal(&fakeScanner{values: appealValues()})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if appeal.ID != "appeal-1" || appeal.Status != "approved" || appeal.ReviewNote != "looks good" {
		t.Fatalf("fields not carried: %+v", appeal)
	}
	if appeal.ReviewedBy == nil || *appeal.ReviewedBy != "ops-9" {
		t.Errorf("ReviewedBy = %v, want ops-9", appeal.ReviewedBy)
	}
	if appeal.ReviewedAt == nil {
		t.Error("ReviewedAt must be set")
	}
}

func TestScanAppealLeavesReviewerAbsentWhenNull(t *testing.T) {
	t0 := time.Date(2026, 12, 20, 11, 0, 0, 0, time.UTC)
	values := []any{
		"appeal-2", "act-2", "merchant-2",
		"please review", "pending", "",
		t0, (*time.Time)(nil), nullNS(),
	}
	appeal, err := scanMerchantEnforcementAppeal(&fakeScanner{values: values})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if appeal.ReviewedBy != nil {
		t.Errorf("ReviewedBy must be nil for NULL, got %q", *appeal.ReviewedBy)
	}
	if appeal.ReviewedAt != nil {
		t.Error("ReviewedAt must be nil for NULL")
	}
}

func TestScanAppealReturnsScanError(t *testing.T) {
	appeal, err := scanMerchantEnforcementAppeal(&fakeScanner{err: errors.New("boom")})
	if err == nil {
		t.Fatal("scan failure must be returned")
	}
	if appeal != nil {
		t.Fatalf("scan failure must not return a partial appeal, got %+v", appeal)
	}
}
