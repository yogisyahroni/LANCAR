package domain

import (
	"fmt"
	"strings"
	"time"
)

// L3 / Perpres 27/2026: motorcycle tariffs must be versioned with effective_from and
// source_ref, and the admin console must warn that new Ministry of Transportation
// tariff rules are pending.
//
// The decision brief cites KP 667/2022 (amended by KP 1001/2022) with per-zone
// corridor values. Those numbers cannot be verified from this environment — web
// search is unavailable and no official text was fetched — so they are recorded here
// as an UNVERIFIED reference baseline rather than asserted as law. What this file
// actually enforces is operational: the console must tell an operator when the bands
// in force are older than the newest regulation we know about, and that the values
// are not yet legally verified.

// RideTariffZoneCorridor is one zone's per-kilometre and minimum-fare corridor.
type RideTariffZoneCorridor struct {
	ZoneCode              string
	MinPerKMIDR           int64
	MaxPerKMIDR           int64
	MinFareFirst4KMIDRMin int64
	MinFareFirst4KMIDRMax int64
}

// RideTariffReference is a known regulation that tariff bands should reflect.
type RideTariffReference struct {
	// SourceRef identifies the regulation, e.g. "KP 667/2022 sebagaimana diubah KP 1001/2022".
	SourceRef string
	// EffectiveFrom is when the regulation's corridors took effect.
	EffectiveFrom time.Time
	// Verified is false when the corridors were never checked against the official
	// text. The console must surface this rather than imply legal certainty.
	Verified bool
	// Corridors is the per-zone value set.
	Corridors []RideTariffZoneCorridor
}

// RideTariffReferenceKP667 is the corridor set the goal specifies for KP 667/2022 as
// amended by KP 1001/2022.
//
// Verified is false on purpose. These numbers come from the task brief, not from the
// regulation text: no official source could be fetched in this environment. Marking
// them verified would put unverified figures into an admin console with the
// authority of law behind them.
func RideTariffReferenceKP667() RideTariffReference {
	return RideTariffReference{
		SourceRef:     "KP 667/2022 sebagaimana diubah KP 1001/2022",
		EffectiveFrom: time.Date(2022, 6, 1, 0, 0, 0, 0, time.UTC),
		Verified:      false,
		Corridors: []RideTariffZoneCorridor{
			{ZoneCode: "I", MinPerKMIDR: 2000, MaxPerKMIDR: 2500, MinFareFirst4KMIDRMin: 8000, MinFareFirst4KMIDRMax: 10000},
			{ZoneCode: "II", MinPerKMIDR: 2550, MaxPerKMIDR: 2800, MinFareFirst4KMIDRMin: 10200, MinFareFirst4KMIDRMax: 11200},
			{ZoneCode: "III", MinPerKMIDR: 2300, MaxPerKMIDR: 2750, MinFareFirst4KMIDRMin: 9200, MinFareFirst4KMIDRMax: 11000},
		},
	}
}

// RideAdminTariffBannerText is the banner the admin console must show while new
// tariff rules are outstanding.
const RideAdminTariffBannerText = "Menunggu aturan tarif baru Kementerian Perhubungan"

// RideTariffFreshness reports whether the bands in force still match the newest
// known regulation.
type RideTariffFreshness struct {
	// Banner is the operator-facing warning. It is always populated while the
	// reference regulation is unverified or newer bands are expected.
	Banner string
	// Stale is true when at least one applicable band predates the reference
	// regulation's effective date, meaning the operator is pricing against an
	// older basis than the newest regulation we know of.
	Stale bool
	// UnverifiedBandCount counts applicable bands still flagged as fixtures.
	UnverifiedBandCount int
	// OldestEffectiveFrom is the earliest effective date among the bands in force,
	// formatted RFC3339, or empty when there are no bands.
	OldestEffectiveFrom string
	// ReferenceSourceRef is the regulation the comparison is against.
	ReferenceSourceRef string
	// ReferenceVerified is false when that regulation's text was never checked.
	ReferenceVerified bool
}

// EvaluateRideTariffFreshness compares the bands in force against a reference
// regulation and produces the admin warning.
//
// The banner always appears while ReferenceVerified is false even when no band is
// stale: an operator must not read "no staleness" as "legally confirmed". These are
// separate questions and conflating them is how unverified numbers acquire authority.
func EvaluateRideTariffFreshness(bands []RideTariffBand, reference RideTariffReference) RideTariffFreshness {
	freshness := RideTariffFreshness{
		ReferenceSourceRef: reference.SourceRef,
		ReferenceVerified:  reference.Verified,
	}

	var oldest time.Time
	for _, band := range bands {
		if band.IsFixture {
			freshness.UnverifiedBandCount++
		}
		if oldest.IsZero() || band.EffectiveFrom.Before(oldest) {
			oldest = band.EffectiveFrom
		}
		// A band that took effect before the reference regulation cannot reflect it.
		if band.EffectiveFrom.Before(reference.EffectiveFrom) {
			freshness.Stale = true
		}
	}
	if !oldest.IsZero() {
		freshness.OldestEffectiveFrom = oldest.UTC().Format(time.RFC3339)
	}

	needsBanner := !reference.Verified || freshness.Stale || freshness.UnverifiedBandCount > 0
	if needsBanner {
		freshness.Banner = RideAdminTariffBannerText
		if !reference.Verified {
			freshness.Banner += fmt.Sprintf(" (koridor %s berstatus UNVERIFIED: belum dicocokkan ke teks resmi)", reference.SourceRef)
		}
	}
	return freshness
}

// ValidateRideTariffCorridorCoverage checks that every corridor the reference defines
// has a matching band, so an operator cannot silently omit a zone from pricing.
//
// It compares zone codes case-sensitively after trimming: zone codes in this system
// are short tokens ("I", "JKT-SEL"), and folding case would make "i" and "I" collide.
func ValidateRideTariffCorridorCoverage(bands []RideTariffBand, reference RideTariffReference) error {
	present := make(map[string]bool, len(bands))
	for _, band := range bands {
		if band.VehicleType == RideVehicleMotor {
			present[strings.TrimSpace(band.ZoneCode)] = true
		}
	}
	var missing []string
	for _, corridor := range reference.Corridors {
		if !present[strings.TrimSpace(corridor.ZoneCode)] {
			missing = append(missing, corridor.ZoneCode)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("ride tariff bands are missing reference zones: %s", strings.Join(missing, ", "))
	}
	return nil
}
