package repository

import (
	"context"
	"database/sql"
	"strings"
	"time"
)

// courierMarketFallbackTimezone is a documented fallback, not a policy: it is
// used only when a courier has no resolvable market configuration. Market
// truth lives in `courier_market_configs.timezone` (an IANA name per market),
// so a courier in Asia/Makassar or Asia/Jayapura gets WITA/WIT without this
// constant ever being consulted. Recorded as technical debt in
// docs/bug-sweep/BUG-SETTLEMENT-BATCH-DATE-TZ-001.md.
const courierMarketFallbackTimezone = "Asia/Jakarta"

// settlementBatchDate returns the business date for a payout on `now` in the
// given IANA timezone. It exists because `CURRENT_DATE` follows the PostgreSQL
// session TimeZone: measured on a real database, the same instant
// (2027-03-31 20:00:00+00) yields 2027-03-31 in a UTC session and 2027-04-01 in
// an Asia/Jayapura session, so the same payout landed in a different daily batch
// depending on who ran the process.
func settlementBatchDate(now time.Time, timezone string) time.Time {
	loc := resolveBatchDateLocation(timezone)
	return now.In(loc)
}

// resolveBatchDateLocation maps an IANA name to a location. time.LoadLocation("")
// returns UTC with no error, so an empty value is rejected explicitly instead of
// silently producing UTC dates for a market that never configured a zone.
func resolveBatchDateLocation(timezone string) *time.Location {
	name := strings.TrimSpace(timezone)
	if name != "" {
		if loc, err := time.LoadLocation(name); err == nil {
			return loc
		}
	}
	if loc, err := time.LoadLocation(courierMarketFallbackTimezone); err == nil {
		return loc
	}
	// tzdata is unavailable; UTC keeps the value deterministic rather than
	// falling back to the server's local zone.
	return time.UTC
}

// loadCourierMarketTimezone resolves the IANA timezone of the market a courier
// is assigned to. The chain is payout_records.courier_id (users.id) ->
// courier_profiles.user_id -> market_code -> courier_market_configs.timezone.
// Both sides of the market_code comparison are lower-cased because the column
// is not stored consistently across tables (see
// docs/bug-sweep/MARKET-CODE-AUDIT.md); an un-normalised join silently matches
// zero rows and hides the bug behind the fallback.
func loadCourierMarketTimezone(ctx context.Context, tx *sql.Tx, courierUserID string) (string, error) {
	var timezone sql.NullString
	err := tx.QueryRowContext(ctx, `SELECT c.timezone
  FROM courier_profiles cp
  JOIN courier_market_configs c
    ON LOWER(c.market_code) = LOWER(cp.market_code) AND c.is_active
  WHERE cp.user_id = $1
  LIMIT 1`, courierUserID).Scan(&timezone)
	if err != nil && err != sql.ErrNoRows {
		return "", err
	}
	return strings.TrimSpace(timezone.String), nil
}
