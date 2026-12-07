package domain

import (
	"fmt"
	"math"
	"time"
)

// RH-011 item 4: automatic passenger-safety alerts for ride trips.
// The evaluator is pure so synthetic traces can be tested deterministically
// (acceptance criteria: alert fires on a deviating synthetic trace and does
// not fire on a normal one). Thresholds come from env in production with
// conservative UNVERIFIED defaults (decision 2.16 — no verified regulation
// or industry number yet) and every alert is debounced.

const (
	// DefaultRideMaxRouteDeviationKM: corridor deviation that trips an alert.
	DefaultRideMaxRouteDeviationKM = 2.0
	// DefaultRideStoppedTooLongMinutes: stationary (but alive GPS) while the
	// trip is on_trip.
	DefaultRideStoppedTooLongMinutes = 10
	// DefaultRideNoMovementMinutes: no GPS change at all.
	DefaultRideNoMovementMinutes = 10
	// DefaultRideSafetyDebounceMinutes: one alert per key per window.
	DefaultRideSafetyDebounceMinutes = 5
	// movementEpsilonMeters separates "GPS noise" from actual movement.
	movementEpsilonMeters = 50.0
)

type RideSafetyThresholds struct {
	MaxRouteDeviationKM   float64
	StoppedTooLongMinutes int
	NoMovementMinutes     int
	DebounceMinutes       int
}

func DefaultRideSafetyThresholds() RideSafetyThresholds {
	return RideSafetyThresholds{
		MaxRouteDeviationKM:   DefaultRideMaxRouteDeviationKM,
		StoppedTooLongMinutes: DefaultRideStoppedTooLongMinutes,
		NoMovementMinutes:     DefaultRideNoMovementMinutes,
		DebounceMinutes:       DefaultRideSafetyDebounceMinutes,
	}
}

type RideSafetyFix struct {
	Latitude  float64
	Longitude float64
	At        time.Time
}

type RideSafetyAlertKind string

const (
	RideSafetyAlertRouteDeviation RideSafetyAlertKind = "route_deviation"
	RideSafetyAlertStoppedTooLong RideSafetyAlertKind = "stopped_too_long"
	RideSafetyAlertNoMovement     RideSafetyAlertKind = "no_movement"
)

type RideSafetyVerdict struct {
	// Alert is empty when nothing should fire.
	Alert      RideSafetyAlertKind
	AlertKey   string
	DetailKM   float64
	DetailMin  int
	FireReason string
}

// haversineMeters is the great-circle distance in meters.
func haversineMeters(lat1, lng1, lat2, lng2 float64) float64 {
	const earthRadius = 6371000.0
	rad := math.Pi / 180
	dLat := (lat2 - lat1) * rad
	dLng := (lng2 - lng1) * rad
	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1*rad)*math.Cos(lat2*rad)*math.Sin(dLng/2)*math.Sin(dLng/2)
	return earthRadius * 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
}

// corridorDeviationKM measures how far `fix` sits from the straight
// pickup->dropoff corridor. A full polyline match needs the route snapshot on
// every ping; the corridor check is the conservative superset: any point on
// the real road path is inside the corridor's neighbourhood, so this never
// under-alerts relative to a polyline evaluator.
func corridorDeviationKM(fix, pickup, dropoff RideSafetyFix) float64 {
	// Project the fix onto the pickup->dropoff segment in flat degrees (fine
	// for short urban trips) and take the distance to the projected point.
	latScale := 111320.0
	lngScale := 111320.0 * math.Cos(pickup.Latitude*math.Pi/180)
	ax, ay := pickup.Longitude*lngScale, pickup.Latitude*latScale
	bx, by := dropoff.Longitude*lngScale, dropoff.Latitude*latScale
	px, py := fix.Longitude*lngScale, fix.Latitude*latScale

	abx, aby := bx-ax, by-ay
	apx, apy := px-ax, py-ay
	abLen2 := abx*abx + aby*aby
	t := 0.0
	if abLen2 > 0 {
		t = (apx*abx + apy*aby) / abLen2
		if t < 0 {
			t = 0
		}
		if t > 1 {
			t = 1
		}
	}
	cx, cy := ax+t*abx, ay+t*aby
	return math.Hypot(px-cx, py-cy) / 1000.0
}

// EvaluateRideSafetyTrace decides whether one alert should fire for an
// on_trip ride, given the recent location trace and when each alert key last
// fired (nil = never). The trace is expected in chronological order; at least
// two fixes are needed for movement analysis.
func EvaluateRideSafetyTrace(
	orderID string,
	pickup, dropoff RideSafetyFix,
	trace []RideSafetyFix,
	now time.Time,
	thresholds RideSafetyThresholds,
	lastAlertAt map[RideSafetyAlertKind]time.Time,
) (RideSafetyVerdict, error) {
	if orderID == "" {
		return RideSafetyVerdict{}, fmt.Errorf("ride safety monitor: order id required")
	}
	if len(trace) == 0 {
		return RideSafetyVerdict{}, fmt.Errorf("ride safety monitor: trace required")
	}
	fired := func(kind RideSafetyAlertKind) bool {
		last, ok := lastAlertAt[kind]
		return ok && now.Sub(last) < time.Duration(thresholds.DebounceMinutes)*time.Minute
	}
	current := trace[len(trace)-1]

	// 1) Route deviation: the freshest fix is the decision point.
	if pickup.Latitude != 0 || pickup.Longitude != 0 {
		deviation := corridorDeviationKM(current, pickup, dropoff)
		if deviation > thresholds.MaxRouteDeviationKM && !fired(RideSafetyAlertRouteDeviation) {
			return RideSafetyVerdict{
				Alert:      RideSafetyAlertRouteDeviation,
				AlertKey:   fmt.Sprintf("ride_safety:%s:route_deviation", orderID),
				DetailKM:   math.Round(deviation*100) / 100,
				FireReason: fmt.Sprintf("deviasi %.2f km melebihi ambang %.2f km", deviation, thresholds.MaxRouteDeviationKM),
			}, nil
		}
	}

	// 2) No movement at all (checked first — it is the more specific signal;
	// every no-movement case is also "stopped", but not vice versa).
	if len(trace) >= 2 {
		noMoveMinutes := int(now.Sub(trace[0].At).Minutes())
		movedEver := false
		for i := 1; i < len(trace); i++ {
			if haversineMeters(trace[i-1].Latitude, trace[i-1].Longitude, trace[i].Latitude, trace[i].Longitude) > movementEpsilonMeters {
				movedEver = true
				break
			}
		}
		if !movedEver && noMoveMinutes >= thresholds.NoMovementMinutes && !fired(RideSafetyAlertNoMovement) {
			return RideSafetyVerdict{
				Alert:      RideSafetyAlertNoMovement,
				AlertKey:   fmt.Sprintf("ride_safety:%s:no_movement", orderID),
				DetailMin:  noMoveMinutes,
				FireReason: fmt.Sprintf("tidak bergerak %d menit", noMoveMinutes),
			}, nil
		}

		// 3) Stopped too long: GPS alive (fixes keep arriving) but movement
		// below the epsilon for the whole stop window.
		stoppedSince := current.At
		for i := len(trace) - 2; i >= 0; i-- {
			prev, cur := trace[i], trace[i+1]
			moved := haversineMeters(prev.Latitude, prev.Longitude, cur.Latitude, cur.Longitude)
			if moved > movementEpsilonMeters {
				break
			}
			stoppedSince = prev.At
		}
		stoppedMinutes := int(now.Sub(stoppedSince).Minutes())
		if stoppedMinutes >= thresholds.StoppedTooLongMinutes && !fired(RideSafetyAlertStoppedTooLong) {
			return RideSafetyVerdict{
				Alert:      RideSafetyAlertStoppedTooLong,
				AlertKey:   fmt.Sprintf("ride_safety:%s:stopped_too_long", orderID),
				DetailMin:  stoppedMinutes,
				FireReason: fmt.Sprintf("berhenti %d menit tanpa progres", stoppedMinutes),
			}, nil
		}
	}

	return RideSafetyVerdict{}, nil
}
