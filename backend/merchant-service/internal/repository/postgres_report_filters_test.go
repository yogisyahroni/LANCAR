package repository

import (
	"database/sql"
	"strings"
	"testing"
)

// Report query construction, tested without a database.
//
// These helpers decide WHICH rows a merchant's money report covers. Getting
// them wrong does not crash anything - it silently reports the wrong business:
//   - a branch filter that fails to apply shows one outlet's revenue as all
//     outlets' revenue;
//   - a branch filter applied when no branch was asked for hands back an empty
//     report that reads as "no sales";
//   - a period default that widens to "all time" makes a daily report quote a
//     month of revenue.

func TestPeriodFilterDefaultsToToday(t *testing.T) {
	got := periodFilter("daily")
	// "Today" must be the merchant's calendar day. The earlier shape,
	// date_trunc('day', NOW()), followed the PostgreSQL session TimeZone, so a
	// WITA/WIT merchant's day could start mid-shift and change with the caller.
	if !strings.Contains(got, "date_trunc('day', NOW() AT TIME ZONE") {
		t.Errorf("daily filter must anchor today to the merchant zone, got %q", got)
	}
	if !strings.Contains(got, "operating_timezone") {
		t.Errorf("daily filter must resolve the merchant timezone, got %q", got)
	}
	if !strings.Contains(got, "AT TIME ZONE") {
		t.Errorf("daily filter must convert local midnight back to an instant, got %q", got)
	}
	if strings.Contains(got, "7 days") {
		t.Errorf("daily filter must not widen to a week, got %q", got)
	}
}

func TestPeriodFilterUsesSevenDaysForWeekly(t *testing.T) {
	got := periodFilter("weekly")
	if !strings.Contains(got, "7 days") {
		t.Errorf("weekly filter must span seven days, got %q", got)
	}
	if strings.Contains(got, "date_trunc") {
		t.Errorf("weekly filter must not collapse to a day, got %q", got)
	}
}

func TestPeriodFilterTreatsUnknownPeriodAsDaily(t *testing.T) {
	// An unexpected value must not silently become "all time"; the narrowest
	// window is the safe default.
	for _, period := range []string{"", "monthly", "YEARLY", "  "} {
		got := periodFilter(period)
		if !strings.Contains(got, "date_trunc('day', NOW() AT TIME ZONE") {
			t.Errorf("period %q must fall back to the merchant's today, got %q", period, got)
		}
	}
}

func TestPeriodFilterAppliesTheAlias(t *testing.T) {
	// The alias must be the caller's table alias; hard-coding "o" would break
	// every query that joins orders under a different name.
	got := periodFilterFor("o2", "weekly")
	if !strings.HasPrefix(got, "o2.created_at") {
		t.Errorf("filter must use alias o2, got %q", got)
	}
}

func TestBranchFilterIsEmptyWithoutBranch(t *testing.T) {
	// No branch means "all outlets". Emitting a filter here would return an
	// empty report that looks like zero sales.
	for _, branch := range []string{"", "   ", "\t"} {
		if got := reportBranchFilter("o", branch); got != "" {
			t.Errorf("blank branch %q must produce no filter, got %q", branch, got)
		}
	}
}

func TestBranchFilterBindsParameterTwo(t *testing.T) {
	got := reportBranchFilter("o", "branch-1")
	if !strings.Contains(got, "$2") {
		t.Errorf("branch filter must bind $2, got %q", got)
	}
	if !strings.Contains(got, "o.branch_id") {
		t.Errorf("branch filter must use the merchant scope alias, got %q", got)
	}
}

func TestScopeArgsMatchTheBranchFilter(t *testing.T) {
	// The argument list must line up with the filter: two args exactly when a
	// branch is bound to $2, otherwise one. A mismatch shifts every parameter.
	if args := reportScopeArgs("merchant-1", ""); len(args) != 1 || args[0] != "merchant-1" {
		t.Errorf("no-branch args = %v, want [merchant-1]", args)
	}
	args := reportScopeArgs("merchant-1", "branch-1")
	if len(args) != 2 || args[0] != "merchant-1" || args[1] != "branch-1" {
		t.Errorf("branch args = %v, want [merchant-1 branch-1]", args)
	}
}

func TestScopeArgsTreatWhitespaceBranchAsAbsent(t *testing.T) {
	// Consistency with the filter: a blank branch must not add an argument,
	// or the query would bind a value to a placeholder that is not there.
	if args := reportScopeArgs("merchant-1", "  "); len(args) != 1 {
		t.Errorf("blank branch must not add an argument, got %v", args)
	}
}

func TestNullStringValueUsesFallbackWhenNull(t *testing.T) {
	if got := nullStringValue(sql.NullString{}, "unknown"); got != "unknown" {
		t.Errorf("NULL must fall back, got %q", got)
	}
	if got := nullStringValue(sql.NullString{String: "paid", Valid: true}, "unknown"); got != "paid" {
		t.Errorf("present value must be kept, got %q", got)
	}
}

func TestNullStringValueTreatsBlankAsAbsent(t *testing.T) {
	// Deliberate, not an oversight: the status columns feeding this helper are
	// read as COALESCE(ms.status, rf.status, wr.status, ''), so an empty string
	// is exactly what "all sources were NULL" produces. Returning the fallback
	// there is correct - the report then says "unknown" instead of showing an
	// empty status cell that reads like a real, blank state.
	for _, blank := range []string{"", "   ", "\t"} {
		got := nullStringValue(sql.NullString{String: blank, Valid: true}, "unknown")
		if got != "unknown" {
			t.Errorf("blank value %q must fall back to unknown, got %q", blank, got)
		}
	}
}

func TestNullFloatValueUsesFallbackOnlyWhenNull(t *testing.T) {
	if got := nullFloatValue(sql.NullFloat64{}, 1.5); got != 1.5 {
		t.Errorf("NULL must fall back, got %v", got)
	}
	// A real zero must survive: treating 0 as absent would hide a zero fee.
	if got := nullFloatValue(sql.NullFloat64{Float64: 0, Valid: true}, 1.5); got != 0 {
		t.Errorf("present zero must be kept, got %v", got)
	}
}

func TestNullIntValueUsesFallbackOnlyWhenNull(t *testing.T) {
	if got := nullIntValue(sql.NullInt64{}, 42); got != 42 {
		t.Errorf("NULL must fall back, got %v", got)
	}
	if got := nullIntValue(sql.NullInt64{Int64: 0, Valid: true}, 42); got != 0 {
		t.Errorf("present zero must be kept, got %v", got)
	}
}
