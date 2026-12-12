package domain

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// RH-008: beta-zone geofence for the ride-hailing rollout.
//
// The rollout order is shadow mode, then STANDARD+CHAINED inside a small
// geofence, then THRESHOLD_PICKUP, then widening. This is the gate that makes
// the middle stages possible: until a market is ready to serve rides everywhere,
// an order placed outside the beta area must be refused with a message the
// passenger can act on, not silently accepted and then left unassigned.
//
// Deliberately pure: no repository, no clock, no PostGIS. The zone set arrives as
// configuration, so the rule that decides "is this coordinate inside beta" can be
// tested exhaustively without a database, and the same rule is what the service
// consults at order time. A PostGIS polygon lookup would be the right tool for
// arbitrary zones, but the beta area is a handful of rectangles an operator edits
// by hand, and boxing them keeps the decision explainable in a refusal message.
//
// Failure direction: an unusable coordinate is refused. The gate exists to keep
// rides inside a known area; accepting an order whose position cannot be placed
// would defeat that, and the passenger can retry with a fixed location.

// RideBetaZoneConfigKey is the config row the gate reads. Empty means the gate is
// off, which is the shipped default: a rollout that has not started must not
// refuse anyone.
const RideBetaZoneConfigKey = "ride_beta_zone_gate"

// Beta zone decision reasons. Stable and machine-readable so a refusal can be
// counted and an operator can tell "outside the area" from "we could not tell
// where you are".
const (
	// BetaZoneReasonNotConfigured means no gate is in force for this market.
	BetaZoneReasonNotConfigured = "beta_zone_not_configured"
	// BetaZoneReasonInside means the coordinate is inside a beta zone.
	BetaZoneReasonInside = "beta_zone_inside"
	// BetaZoneReasonOutside means the coordinate is outside every beta zone.
	BetaZoneReasonOutside = "beta_zone_outside"
	// BetaZoneReasonInvalidCoordinate means the request carried no usable
	// position, so the gate cannot answer and refuses rather than guessing.
	BetaZoneReasonInvalidCoordinate = "beta_zone_invalid_coordinate"
)

// ErrRideBetaZoneOutside marks an order placed outside the beta area.
var ErrRideBetaZoneOutside = fmt.Errorf("ride: the pickup point is outside the ride-hailing beta area")

// RideBetaZoneError is the refusal returned when the gate refuses an order.
//
// It carries both the machine reason and the message the passenger should see,
// because the two audiences need different things: support counts reasons, and a
// rider needs to be told the area is not open yet rather than being handed a
// generic failure. errors.Is matches on ErrRideBetaZoneOutside so a caller can
// treat it as one class without string comparison.
type RideBetaZoneError struct {
	Reason  string
	Message string
}

func (e *RideBetaZoneError) Error() string {
	if e == nil {
		return ErrRideBetaZoneOutside.Error()
	}
	if e.Reason == "" {
		return ErrRideBetaZoneOutside.Error()
	}
	return fmt.Sprintf("%s: %s", ErrRideBetaZoneOutside.Error(), e.Reason)
}

// Is reports whether the error belongs to the beta-zone refusal class.
func (e *RideBetaZoneError) Is(target error) bool {
	return target == ErrRideBetaZoneOutside
}

// BetaZone is one rectangular beta area. Rectangles are sufficient for a staged
// rollout and are the shape an operator can keep correct by hand; latitude and
// longitude are South-West and North-East corners.
type BetaZone struct {
	MinLat float64
	MinLng float64
	MaxLat float64
	MaxLng float64
}

// Contains reports whether the coordinate falls inside the zone, boundary
// inclusive so an address on the edge belongs to the area rather than flickering
// in and out with rounding.
func (z BetaZone) Contains(lat, lng float64) bool {
	return lat >= z.MinLat && lat <= z.MaxLat && lng >= z.MinLng && lng <= z.MaxLng
}

// RideBetaZoneGate is the parsed zone set.
type RideBetaZoneGate struct {
	Zones []BetaZone
}

// Enabled reports whether any zone is configured. A gate with no zones is off:
// the safe default during a rollout that has not reached a market yet, and it
// keeps the rule inert instead of refusing every order.
func (g RideBetaZoneGate) Enabled() bool { return len(g.Zones) > 0 }

// BetaZoneDecision is the gate's answer.
type BetaZoneDecision struct {
	Allowed bool
	Reason  string
	// Message is safe to show a user: it says what to do, not which internal
	// zone list exists.
	Message string
}

// Evaluate decides whether an order may be placed at this coordinate.
//
// Order of checks matters. The gate is skipped entirely when unconfigured, so a
// market without a beta area behaves exactly as before this task. When it is
// configured, a coordinate that cannot be placed is refused, because the whole
// point of the area is to guarantee service coverage and an unplaceable order
// cannot be shown to be inside it.
func (g RideBetaZoneGate) Evaluate(lat, lng float64) BetaZoneDecision {
	if !g.Enabled() {
		return BetaZoneDecision{Allowed: true, Reason: BetaZoneReasonNotConfigured}
	}

	if math.IsNaN(lat) || math.IsNaN(lng) || math.IsInf(lat, 0) || math.IsInf(lng, 0) ||
		lat < -90 || lat > 90 || lng < -180 || lng > 180 || (lat == 0 && lng == 0) {
		return BetaZoneDecision{
			Allowed: false,
			Reason:  BetaZoneReasonInvalidCoordinate,
			Message: "We could not determine your pickup location. Please set it and try again.",
		}
	}

	for _, zone := range g.Zones {
		if zone.Contains(lat, lng) {
			return BetaZoneDecision{Allowed: true, Reason: BetaZoneReasonInside}
		}
	}

	return BetaZoneDecision{
		Allowed: false,
		Reason:  BetaZoneReasonOutside,
		Message: "Ride-hailing is not available at this pickup point yet. We are opening areas gradually.",
	}
}

// ParseRideBetaZoneGate reads the operator-configured zone list.
//
// The format is deliberately boring and hard to get wrong:
//
//	-6.4000,106.7000,-6.1000,106.9500; -7.3500,112.6000,-7.1500,112.8500
//
// Each entry is minLat,minLng,maxLat,maxLng. Entries are separated by ';' and
// whitespace and newlines are ignored, so a value wrapped across lines in a config
// editor still parses. An empty or whitespace-only spec means the gate is off.
//
// A malformed entry is an error rather than being skipped: silently dropping one
// zone would shrink the beta area without anyone noticing, and riders inside the
// dropped rectangle would be told ride-hailing is unavailable where it was
// promised to work.
func ParseRideBetaZoneGate(spec string) (RideBetaZoneGate, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return RideBetaZoneGate{}, nil
	}

	gate := RideBetaZoneGate{}
	for _, entry := range strings.Split(spec, ";") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		parts := strings.Split(entry, ",")
		if len(parts) != 4 {
			return RideBetaZoneGate{}, fmt.Errorf(
				"%s: zone %q must have four numbers (minLat,minLng,maxLat,maxLng)", RideBetaZoneConfigKey, entry)
		}
		values := make([]float64, 4)
		for i, part := range parts {
			parsed, err := strconv.ParseFloat(strings.TrimSpace(part), 64)
			if err != nil {
				return RideBetaZoneGate{}, fmt.Errorf(
					"%s: zone %q value %d is not a number", RideBetaZoneConfigKey, entry, i+1)
			}
			values[i] = parsed
		}
		zone := BetaZone{MinLat: values[0], MinLng: values[1], MaxLat: values[2], MaxLng: values[3]}
		if zone.MinLat >= zone.MaxLat || zone.MinLng >= zone.MaxLng {
			return RideBetaZoneGate{}, fmt.Errorf(
				"%s: zone %q has an empty or inverted box (min must be below max)", RideBetaZoneConfigKey, entry)
		}
		if zone.MinLat < -90 || zone.MaxLat > 90 || zone.MinLng < -180 || zone.MaxLng > 180 {
			return RideBetaZoneGate{}, fmt.Errorf(
				"%s: zone %q is outside valid latitude/longitude ranges", RideBetaZoneConfigKey, entry)
		}
		gate.Zones = append(gate.Zones, zone)
	}
	return gate, nil
}
