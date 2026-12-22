package repository

import "fmt"

// merchantReportTimezoneFallback is a documented fallback, not a policy. The
// column itself is NOT NULL DEFAULT 'Asia/Jakarta', so this value is only used
// when a row was written with a blank timezone. It lives here rather than in the
// report queries so that `postgres_report_repository.go` carries no hardcoded
// market zone at all - a guard asserts that.
const merchantReportTimezoneFallback = "Asia/Jakarta"

// merchantReportTimezoneExpr returns a scalar SQL expression resolving the IANA
// timezone used for a merchant's business calendar.
//
// key is a SQL expression identifying the merchant: "o.merchant_id" when the
// query joins orders, "$1" when the query already binds the merchant id as its
// first parameter.
//
// Business calendars (the "today" window of a report, the busiest hour, the
// daily chart buckets) must follow the merchant's own zone. Using
// date_trunc('day', NOW()) instead makes them follow the PostgreSQL session
// TimeZone: measured on PostgreSQL 16, the same instant
// (2027-03-31 20:00:00+00) yields 2027-03-31 in a UTC session and 2027-04-01 in
// an Asia/Makassar session, so a WITA merchant's "today" could cut its working
// day in half and change depending on who ran the query.
func merchantReportTimezoneExpr(key string) string {
	return fmt.Sprintf(
		`(SELECT COALESCE(NULLIF(mt.operating_timezone, ''), '%s') FROM merchants mt WHERE mt.id = %s)`,
		merchantReportTimezoneFallback, key)
}
