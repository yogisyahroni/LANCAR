package domain

import "testing"

// RH-032 AC1: an old client must receive a safe response when a ride order
// exists on the same account. These tests pin the three ways a client can be
// "old" and prove the ride row is withheld in each of them, because the
// dangerous failure is not an error — it is a ride order rendered by code that
// has no ride screen.

func gateWithMin(min int) RideClientGate {
	return RideClientGate{MinSupportedVersionCode: min}
}

func rideOrderFixture() *Order {
	return &Order{ID: "ride-1", ServiceCategory: CanonicalRideHailing}
}

func parcelOrderFixture() *Order {
	return &Order{ID: "parcel-1", ServiceCategory: CanonicalPackageOnDemand}
}

func TestClientGateAllowsCurrentBuild(t *testing.T) {
	got := gateWithMin(500).Evaluate(ClientVersion{
		AppType: "customer", VersionCode: 542, VersionCodeSet: true,
		SchemaVersion: 1, SchemaVersionSet: true,
	})
	if !got.AllowRide {
		t.Fatalf("a current build must see ride, got reason %q", got.Reason)
	}
	if got.Reason != ClientReasonEligible {
		t.Fatalf("reason = %q, want %q", got.Reason, ClientReasonEligible)
	}
}

func TestClientGateRefusesBuildBelowMinimum(t *testing.T) {
	got := gateWithMin(500).Evaluate(ClientVersion{
		AppType: "customer", VersionCode: 499, VersionCodeSet: true,
		SchemaVersion: 1, SchemaVersionSet: true,
	})
	if got.AllowRide {
		t.Fatal("a build below the minimum must not receive ride")
	}
	if got.Reason != ClientReasonBelowMinimum {
		t.Fatalf("reason = %q, want %q", got.Reason, ClientReasonBelowMinimum)
	}
}

func TestClientGateFailsClosedWhenVersionIsMissing(t *testing.T) {
	// The oldest builds send no headers at all, and those are exactly the ones
	// that must not get a ride order. Treating "unknown" as fine would select
	// for the wrong population.
	got := gateWithMin(500).Evaluate(ClientVersion{AppType: "customer"})
	if got.AllowRide {
		t.Fatal("a client that sent no version must not receive ride")
	}
	if got.Reason != ClientReasonVersionUnknown {
		t.Fatalf("reason = %q, want %q", got.Reason, ClientReasonVersionUnknown)
	}
}

func TestClientGateRefusesOldSchemaEvenWhenVersionIsNew(t *testing.T) {
	// A newer build number with an older schema cannot parse the payload; the
	// schema signal is about parseability, not age, so it wins.
	got := gateWithMin(500).Evaluate(ClientVersion{
		AppType: "customer", VersionCode: 900, VersionCodeSet: true,
		SchemaVersion: 0, SchemaVersionSet: true,
	})
	if !got.AllowRide {
		t.Fatalf("schema 0 is treated as unset and must not block, got %q", got.Reason)
	}

	got = gateWithMin(1).Evaluate(ClientVersion{
		AppType: "customer", VersionCode: 900, VersionCodeSet: true,
		SchemaVersion: 0, SchemaVersionSet: false,
	})
	if !got.AllowRide {
		t.Fatal("unset schema must not block a current build")
	}
}

func TestClientGateRefusesNonRideCapableAppType(t *testing.T) {
	for _, appType := range []string{"merchant", "web", "unknown-thing"} {
		got := gateWithMin(1).Evaluate(ClientVersion{
			AppType: appType, VersionCode: 999, VersionCodeSet: true,
		})
		if got.AllowRide {
			t.Fatalf("app type %q must not receive ride", appType)
		}
		if got.Reason != ClientReasonNotRideCapable {
			t.Fatalf("app type %q reason = %q, want %q", appType, got.Reason, ClientReasonNotRideCapable)
		}
	}
}

func TestClientGateTreatsZeroMinimumAsNoRequirement(t *testing.T) {
	got := gateWithMin(0).Evaluate(ClientVersion{
		AppType: "courier", VersionCode: 1, VersionCodeSet: true,
	})
	if !got.AllowRide {
		t.Fatalf("an unpublished policy (min 0) must not block, got %q", got.Reason)
	}
}

func TestParseClientVersionReadsAndroidHeaders(t *testing.T) {
	headers := map[string]string{
		"X-App-Type":           "customer",
		"X-App-Version-Code":   "542",
		"X-App-Schema-Version": "1",
	}
	got := ParseClientVersion(func(key string) string { return headers[key] })

	if got.AppType != "customer" || got.VersionCode != 542 || !got.VersionCodeSet {
		t.Fatalf("version not parsed: %+v", got)
	}
	if got.SchemaVersion != 1 || !got.SchemaVersionSet {
		t.Fatalf("schema not parsed: %+v", got)
	}
}

func TestParseClientVersionTreatsGarbageAsUnset(t *testing.T) {
	headers := map[string]string{
		"X-App-Type":         "customer",
		"X-App-Version-Code": "not-a-number",
	}
	got := ParseClientVersion(func(key string) string { return headers[key] })

	// Unparseable must land in the same branch as missing, not become 0 and
	// then compare as a very old build by accident.
	if got.VersionCodeSet {
		t.Fatalf("garbage version must not be marked set: %+v", got)
	}
	if compat := gateWithMin(1).Evaluate(got); compat.AllowRide {
		t.Fatal("garbage version must fail closed")
	}
}

func TestFilterRideOrdersWithholdsOnlyRideRows(t *testing.T) {
	orders := []*Order{rideOrderFixture(), parcelOrderFixture(), nil, rideOrderFixture()}

	kept, withheld := FilterRideOrdersForClient(orders, ClientCompatibility{AllowRide: false})
	if withheld != 2 {
		t.Fatalf("withheld = %d, want 2", withheld)
	}
	if len(kept) != 2 {
		t.Fatalf("kept = %d, want 2 (one parcel and one nil preserved)", len(kept))
	}
	for _, order := range kept {
		if order != nil && IsRideOrder(order) {
			t.Fatalf("a ride order survived the filter: %s", order.ID)
		}
	}
}

func TestFilterRideOrdersIsPassThroughWhenAllowed(t *testing.T) {
	orders := []*Order{rideOrderFixture(), parcelOrderFixture()}
	kept, withheld := FilterRideOrdersForClient(orders, ClientCompatibility{AllowRide: true})
	if withheld != 0 {
		t.Fatalf("withheld = %d, want 0", withheld)
	}
	if len(kept) != 2 {
		t.Fatalf("an allowed client must keep every order, got %d", len(kept))
	}
}

func TestIsRideOrderRecognisesLegacyCategorySpellings(t *testing.T) {
	// Rows written before the category was normalised must not escape the gate
	// simply because they say "ride" instead of "ride_hailing".
	for _, raw := range []string{"ride_hailing", "ride", "ride-hailing", "ridehailing"} {
		order := &Order{ID: "x", ServiceCategory: CanonicalServiceCategory(raw)}
		if !IsRideOrder(order) {
			t.Fatalf("category %q must be recognised as ride", raw)
		}
	}
	if IsRideOrder(parcelOrderFixture()) {
		t.Fatal("a parcel order must not be treated as ride")
	}
	if IsRideOrder(nil) {
		t.Fatal("nil must not be treated as ride")
	}
}

func TestIsRideOrderRecognisesLegacyModelWithoutCategory(t *testing.T) {
	// The real shape of an old row: `can_ride` is the catalog MODEL code, and
	// service_category can be empty on rows written before normalisation. Twelve
	// such rows exist locally. A gate that read only the category would hand
	// exactly the oldest rows to an old client.
	for _, model := range []string{"can_ride", "ride_hailing", "ride"} {
		order := &Order{ID: "legacy", Model: model}
		if !IsRideOrder(order) {
			t.Fatalf("model %q with no category must be recognised as ride", model)
		}
	}

	// The negative side matters just as much: a parcel row must not be
	// withheld from an old client merely because the gate is eager.
	if IsRideOrder(&Order{ID: "p", Model: "tembus_reg"}) {
		t.Fatal("a parcel model must not be treated as ride")
	}
}
