package domain_test

import (
	"strings"
	"testing"

	"tembus/order-service/internal/domain"
)

// RH-008: the beta-zone gate is what makes a staged rollout possible, so the
// cases that matter are not "does it parse" but "can a rider be locked out of an
// area we promised, or let into one we have not staffed yet".
//
// Jakarta and Surabaya boxes are used as fixtures because they are the markets the
// rollout stages name, and because they are far apart: a bad comparison that
// mixed latitude with longitude would accept a Jakarta coordinate as Surabaya and
// the test would catch it.

const jakartaAndSurabaya = "-6.4000,106.7000,-6.1000,106.9500; -7.3500,112.6000,-7.1500,112.8500"

func TestParseRideBetaZoneGateReadsMultipleZones(t *testing.T) {
	gate, err := domain.ParseRideBetaZoneGate(jakartaAndSurabaya)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(gate.Zones) != 2 {
		t.Fatalf("zones = %d, want 2", len(gate.Zones))
	}
	// The first zone is Jakarta: its latitude must be the Jakarta one, not the
	// Surabaya one. A lat/lng swap would still produce two valid-looking boxes.
	if gate.Zones[0].MinLat != -6.4 || gate.Zones[0].MinLng != 106.7 {
		t.Fatalf("first zone = %+v, want Jakarta box", gate.Zones[0])
	}
	if gate.Zones[1].MinLat != -7.35 || gate.Zones[1].MinLng != 112.6 {
		t.Fatalf("second zone = %+v, want Surabaya box", gate.Zones[1])
	}
}

// A value wrapped across lines in a config editor must still parse; operators
// paste multi-line values and a gate that silently turned off would let rides
// outside the staffed area through.
func TestParseRideBetaZoneGateIgnoresWhitespaceAndTrailingSeparators(t *testing.T) {
	spec := "  -6.4000 , 106.7000 , -6.1000 , 106.9500 ;\n\n  -7.3500,112.6000,-7.1500,112.8500 ;  \n"
	gate, err := domain.ParseRideBetaZoneGate(spec)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(gate.Zones) != 2 {
		t.Fatalf("zones = %d, want 2", len(gate.Zones))
	}
}

// Empty config means the gate is off. This is the shipped default and the whole
// reason a market that has not started a rollout is unaffected.
func TestParseRideBetaZoneGateEmptyDisablesGate(t *testing.T) {
	for _, spec := range []string{"", "   ", "\n\t"} {
		gate, err := domain.ParseRideBetaZoneGate(spec)
		if err != nil {
			t.Fatalf("spec %q: unexpected error: %v", spec, err)
		}
		if gate.Enabled() {
			t.Fatalf("spec %q: gate should be disabled", spec)
		}
		decision := gate.Evaluate(-6.2, 106.8)
		if !decision.Allowed {
			t.Fatalf("spec %q: an unconfigured gate must allow orders, got %+v", spec, decision)
		}
		if decision.Reason != domain.BetaZoneReasonNotConfigured {
			t.Fatalf("spec %q: reason = %q", spec, decision.Reason)
		}
	}
}

// A malformed entry must fail loudly. Skipping it would shrink the beta area
// without anyone noticing, and riders inside the dropped box would be told
// ride-hailing is unavailable where it was promised.
func TestParseRideBetaZoneGateRejectsMalformedEntries(t *testing.T) {
	cases := map[string]string{
		"three numbers":    "-6.4,106.7,-6.1",
		"five numbers":     "-6.4,106.7,-6.1,106.9,1",
		"not a number":     "-6.4,abc,-6.1,106.9",
		"empty box":        "-6.4,106.7,-6.4,106.9",
		"inverted lat":     "-6.1,106.7,-6.4,106.9",
		"inverted lng":     "-6.4,106.9,-6.1,106.7",
		"lat out of range": "-91,106.7,-6.1,106.9",
		"lng out of range": "-6.4,181,-6.1,106.9",
	}
	for name, spec := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := domain.ParseRideBetaZoneGate(spec); err == nil {
				t.Fatalf("spec %q was accepted; a bad box must not silently shrink the beta area", spec)
			}
		})
	}
}

func TestRideBetaZoneGateAllowsInsideAndRefusesOutside(t *testing.T) {
	gate, err := domain.ParseRideBetaZoneGate(jakartaAndSurabaya)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Monas, Jakarta.
	inside := gate.Evaluate(-6.1754, 106.8272)
	if !inside.Allowed {
		t.Fatalf("central Jakarta must be inside the beta area: %+v", inside)
	}
	if inside.Reason != domain.BetaZoneReasonInside {
		t.Fatalf("reason = %q", inside.Reason)
	}

	// Bandung: between the two boxes, inside neither.
	outside := gate.Evaluate(-6.9175, 107.6191)
	if outside.Allowed {
		t.Fatalf("Bandung must be outside the Jakarta and Surabaya beta areas: %+v", outside)
	}
	if outside.Reason != domain.BetaZoneReasonOutside {
		t.Fatalf("reason = %q", outside.Reason)
	}
	// The message has to tell the rider what is happening; an empty message would
	// surface as a bare failure with no explanation.
	if strings.TrimSpace(outside.Message) == "" {
		t.Fatal("an out-of-area refusal must carry a user-facing message")
	}
}

// A coordinate exactly on the boundary belongs to the area. Without this, an
// address on the edge would flicker between accepted and refused as coordinates
// round, which is the worst kind of intermittent bug to explain to a rider.
func TestRideBetaZoneGateIncludesBoundary(t *testing.T) {
	gate, err := domain.ParseRideBetaZoneGate(jakartaAndSurabaya)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	corners := [][2]float64{
		{-6.4000, 106.7000},
		{-6.4000, 106.9500},
		{-6.1000, 106.7000},
		{-6.1000, 106.9500},
	}
	for _, corner := range corners {
		if decision := gate.Evaluate(corner[0], corner[1]); !decision.Allowed {
			t.Fatalf("corner %v must be inside the zone: %+v", corner, decision)
		}
	}

	// Just outside by a thousandth of a degree: the box is closed, not fuzzy.
	if decision := gate.Evaluate(-6.4001, 106.8000); decision.Allowed {
		t.Fatalf("a coordinate just south of the box must be refused: %+v", decision)
	}
}

// An unplaceable coordinate cannot be shown to be inside the staffed area, so it
// is refused with a message the rider can act on rather than silently accepted.
func TestRideBetaZoneGateRefusesInvalidCoordinate(t *testing.T) {
	gate, err := domain.ParseRideBetaZoneGate(jakartaAndSurabaya)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	cases := map[string][2]float64{
		"zero island":  {0, 0},
		"lat too low":  {-91, 106.8},
		"lat too high": {91, 106.8},
		"lng too low":  {-6.2, -181},
		"lng too high": {-6.2, 181},
	}
	for name, point := range cases {
		t.Run(name, func(t *testing.T) {
			decision := gate.Evaluate(point[0], point[1])
			if decision.Allowed {
				t.Fatalf("coordinate %v was accepted: %+v", point, decision)
			}
			if decision.Reason != domain.BetaZoneReasonInvalidCoordinate {
				t.Fatalf("reason = %q, want %q", decision.Reason, domain.BetaZoneReasonInvalidCoordinate)
			}
			if strings.TrimSpace(decision.Message) == "" {
				t.Fatal("an invalid coordinate must produce a user-facing message")
			}
		})
	}
}

// The two beta boxes do not overlap, and a coordinate in the second one must not
// be accepted because it matched the first. Latitude and longitude are compared
// as separate dimensions; a swap would pass every single-zone test above.
func TestRideBetaZoneGateDoesNotMixLatitudeAndLongitude(t *testing.T) {
	gate, err := domain.ParseRideBetaZoneGate(jakartaAndSurabaya)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Surabaya coordinates, where lat is around -7.2 and lng around 112.7. If the
	// implementation compared latitude against the Jakarta longitude range this
	// would still pass, so the Jakarta refusal below is the load-bearing half.
	if decision := gate.Evaluate(-7.2500, 112.7500); !decision.Allowed {
		t.Fatalf("central Surabaya must be inside its beta box: %+v", decision)
	}

	// A point formed by taking Jakarta's longitude as latitude is not in any box.
	if decision := gate.Evaluate(106.8, -6.2); decision.Allowed {
		t.Fatalf("a swapped coordinate must be refused: %+v", decision)
	}
}
