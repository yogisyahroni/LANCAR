package domain_test

import (
	"strings"
	"testing"
	"time"

	"tembus/order-service/internal/domain"
)

// L3: the admin console must warn while new Ministry of Transportation tariff rules
// are outstanding, and must alert when the bands in force are older than the newest
// regulation we know about.
//
// The most important property tested here is separation: "no band is stale" and "the
// reference is legally confirmed" are different questions. Conflating them is how
// unverified numbers acquire the authority of law.

func motorBand(zone string, effectiveFrom time.Time, fixture bool) domain.RideTariffBand {
	return domain.RideTariffBand{
		VehicleType:           domain.RideVehicleMotor,
		ZoneCode:              zone,
		MinPerKMIDR:           2550,
		MaxPerKMIDR:           2800,
		MinFareFirst4KMIDRMin: 10200,
		MinFareFirst4KMIDRMax: 11200,
		EffectiveFrom:         effectiveFrom,
		IsFixture:             fixture,
	}
}

// The reference corridors must be marked unverified. If someone flips this to true
// without having read the regulation text, that is a fabricated legal claim.
func TestRideTariffReferenceKP667IsMarkedUnverified(t *testing.T) {
	reference := domain.RideTariffReferenceKP667()
	if reference.Verified {
		t.Fatal("KP 667/2022 corridors are unverified in this environment; marking them verified would fabricate legal certainty")
	}
	if reference.SourceRef == "" {
		t.Fatal("the reference must name its regulation")
	}
	if len(reference.Corridors) != 3 {
		t.Fatalf("corridors = %d, want 3 zones (I, II, III)", len(reference.Corridors))
	}
}

// The brief's corridor numbers must be recorded exactly as given, and the zones must
// be the three the regulation names.
func TestRideTariffReferenceKP667CorridorValues(t *testing.T) {
	reference := domain.RideTariffReferenceKP667()
	want := map[string][4]int64{
		"I":   {2000, 2500, 8000, 10000},
		"II":  {2550, 2800, 10200, 11200},
		"III": {2300, 2750, 9200, 11000},
	}
	for _, corridor := range reference.Corridors {
		expected, ok := want[corridor.ZoneCode]
		if !ok {
			t.Fatalf("unexpected zone %q", corridor.ZoneCode)
		}
		got := [4]int64{corridor.MinPerKMIDR, corridor.MaxPerKMIDR, corridor.MinFareFirst4KMIDRMin, corridor.MinFareFirst4KMIDRMax}
		if got != expected {
			t.Fatalf("zone %s corridor = %v, want %v", corridor.ZoneCode, got, expected)
		}
	}
}

// Even when every band is newer than the reference, the banner must appear while the
// reference is unverified. This is the separation property.
func TestRideTariffFreshnessBannersWhenReferenceUnverifiedEvenWithoutStaleBands(t *testing.T) {
	reference := domain.RideTariffReferenceKP667()
	bands := []domain.RideTariffBand{
		motorBand("II", reference.EffectiveFrom.AddDate(1, 0, 0), false),
	}

	freshness := domain.EvaluateRideTariffFreshness(bands, reference)
	if freshness.Stale {
		t.Fatal("a band newer than the reference must not be reported stale")
	}
	if freshness.Banner == "" {
		t.Fatal("the banner must appear while the reference regulation is unverified")
	}
	if !strings.Contains(freshness.Banner, domain.RideAdminTariffBannerText) {
		t.Fatalf("banner %q does not contain the required text", freshness.Banner)
	}
	if !strings.Contains(freshness.Banner, "UNVERIFIED") {
		t.Fatal("the banner must say the corridors are UNVERIFIED")
	}
	if freshness.ReferenceVerified {
		t.Fatal("freshness must report the reference as unverified")
	}
}

// A band that took effect before the reference regulation cannot reflect it, so it is
// stale and the alert must fire.
func TestRideTariffFreshnessDetectsStaleBands(t *testing.T) {
	reference := domain.RideTariffReferenceKP667()
	bands := []domain.RideTariffBand{
		motorBand("II", reference.EffectiveFrom.AddDate(-2, 0, 0), false),
	}

	freshness := domain.EvaluateRideTariffFreshness(bands, reference)
	if !freshness.Stale {
		t.Fatal("a band older than the reference regulation must be reported stale")
	}
	if freshness.Banner == "" {
		t.Fatal("a stale band must raise the banner")
	}
}

// A verified reference with fresh, non-fixture bands is the only configuration that
// clears the banner. Anything else must warn.
func TestRideTariffFreshnessOnlyQuietWhenVerifiedAndFresh(t *testing.T) {
	verified := domain.RideTariffReferenceKP667()
	verified.Verified = true
	bands := []domain.RideTariffBand{
		motorBand("I", verified.EffectiveFrom.AddDate(1, 0, 0), false),
		motorBand("II", verified.EffectiveFrom.AddDate(1, 0, 0), false),
		motorBand("III", verified.EffectiveFrom.AddDate(1, 0, 0), false),
	}

	freshness := domain.EvaluateRideTariffFreshness(bands, verified)
	if freshness.Banner != "" {
		t.Fatalf("a verified, fresh, non-fixture set must clear the banner, got %q", freshness.Banner)
	}
	if freshness.Stale {
		t.Fatal("verified fresh bands must not be stale")
	}
	if freshness.UnverifiedBandCount != 0 {
		t.Fatalf("fixture count = %d, want 0", freshness.UnverifiedBandCount)
	}
}

// A verified reference does NOT excuse fixture bands: fixtures are not verified
// values just because the regulation around them is.
func TestRideTariffFreshnessCountsFixtureBands(t *testing.T) {
	verified := domain.RideTariffReferenceKP667()
	verified.Verified = true
	bands := []domain.RideTariffBand{
		motorBand("I", verified.EffectiveFrom.AddDate(1, 0, 0), true),
		motorBand("II", verified.EffectiveFrom.AddDate(1, 0, 0), false),
	}

	freshness := domain.EvaluateRideTariffFreshness(bands, verified)
	if freshness.UnverifiedBandCount != 1 {
		t.Fatalf("fixture count = %d, want 1", freshness.UnverifiedBandCount)
	}
	if freshness.Banner == "" {
		t.Fatal("a fixture band must raise the banner even when the reference is verified")
	}
}

// The oldest effective date is reported so an operator can see how far behind the
// configuration is, rather than only being told that it is behind.
func TestRideTariffFreshnessReportsOldestEffectiveFrom(t *testing.T) {
	reference := domain.RideTariffReferenceKP667()
	oldest := reference.EffectiveFrom.AddDate(-3, 0, 0)
	bands := []domain.RideTariffBand{
		motorBand("I", reference.EffectiveFrom.AddDate(1, 0, 0), false),
		motorBand("II", oldest, false),
	}

	freshness := domain.EvaluateRideTariffFreshness(bands, reference)
	if freshness.OldestEffectiveFrom != oldest.UTC().Format(time.RFC3339) {
		t.Fatalf("oldest = %q, want %q", freshness.OldestEffectiveFrom, oldest.UTC().Format(time.RFC3339))
	}
}

// No bands at all is not "healthy": it must warn, because a console with no tariff
// configured cannot price anything and silence would hide that.
func TestRideTariffFreshnessWarnsWithNoBands(t *testing.T) {
	freshness := domain.EvaluateRideTariffFreshness(nil, domain.RideTariffReferenceKP667())
	if freshness.Banner == "" {
		t.Fatal("no bands must still raise the banner")
	}
	if freshness.OldestEffectiveFrom != "" {
		t.Fatalf("oldest = %q, want empty when there are no bands", freshness.OldestEffectiveFrom)
	}
}

// Coverage: every zone the reference defines must have a motor band, so a zone cannot
// be silently dropped from pricing.
func TestValidateRideTariffCorridorCoverage(t *testing.T) {
	reference := domain.RideTariffReferenceKP667()

	complete := []domain.RideTariffBand{
		motorBand("I", reference.EffectiveFrom, false),
		motorBand("II", reference.EffectiveFrom, false),
		motorBand("III", reference.EffectiveFrom, false),
	}
	if err := domain.ValidateRideTariffCorridorCoverage(complete, reference); err != nil {
		t.Fatalf("complete coverage must pass: %v", err)
	}

	missing := complete[:2] // drop zone III
	err := domain.ValidateRideTariffCorridorCoverage(missing, reference)
	if err == nil {
		t.Fatal("a missing reference zone must fail coverage")
	}
	if !strings.Contains(err.Error(), "III") {
		t.Fatalf("error %q should name the missing zone", err.Error())
	}
}

// A car band does not satisfy motor coverage: the zones are priced per vehicle class.
func TestValidateRideTariffCorridorCoverageIgnoresCarBands(t *testing.T) {
	reference := domain.RideTariffReferenceKP667()
	bands := []domain.RideTariffBand{
		motorBand("I", reference.EffectiveFrom, false),
		motorBand("II", reference.EffectiveFrom, false),
		{
			VehicleType:           domain.RideVehicleCar,
			ZoneCode:              "III",
			MinPerKMIDR:           4000,
			MaxPerKMIDR:           6000,
			MinFareFirst4KMIDRMin: 15000,
			MinFareFirst4KMIDRMax: 20000,
			EffectiveFrom:         reference.EffectiveFrom,
		},
	}
	err := domain.ValidateRideTariffCorridorCoverage(bands, reference)
	if err == nil {
		t.Fatal("a car band must not satisfy motor zone coverage")
	}
	if !strings.Contains(err.Error(), "III") {
		t.Fatalf("error %q should name zone III as missing for motor", err.Error())
	}
}
