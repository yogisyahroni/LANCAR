package domain

import (
	"strconv"
	"strings"
)

// RH-032: ride data must not reach a client that predates ride-hailing.
//
// The concrete failure this prevents: a customer on an old build opens the
// order list, receives a ride order it has no screen for, and either crashes on
// an unknown enum or renders a package card that offers "track parcel" for a
// person who is currently sitting in the car. Neither is acceptable, and the
// second one is a safety problem rather than a cosmetic one.
//
// The gate is deliberately one-directional. A client that is new enough sees
// everything; a client that is not sees no ride rows at all. Filtering fields
// selectively would still hand a ride order to code that does not know what a
// ride is, which is exactly the crash this exists to avoid.

// RideClientGate is the version comparison only. It holds no repository and no
// policy numbers so it can be exercised without a database or an admin service.
type RideClientGate struct {
	// MinSupportedVersionCode is the lowest build that knows about ride. Zero
	// is treated as "no requirement", which is the safe default for a service
	// whose policy row has not been published yet.
	MinSupportedVersionCode int
}

// ClientVersion is what the request told us about itself. Every field is
// optional because a client that predates these headers sends none of them.
type ClientVersion struct {
	AppType          string
	VersionCode      int
	VersionCodeSet   bool
	SchemaVersion    int
	SchemaVersionSet bool
}

// ClientCompatibility is the answer a caller needs before it decides whether
// ride rows may be serialised.
type ClientCompatibility struct {
	// AllowRide reports whether ride orders may be returned.
	AllowRide bool
	// Reason is stable, machine-readable, and safe to log. It is not shown to
	// users: a client that is too old cannot render the explanation anyway.
	Reason string
}

// Reason values. Kept as constants so a log query does not have to match
// free-form prose.
const (
	// ClientReasonNotRideCapable means the client identified itself as a type
	// that never had ride screens (merchant, web legacy).
	ClientReasonNotRideCapable = "client_type_not_ride_capable"
	// ClientReasonVersionUnknown means the client sent no version at all.
	ClientReasonVersionUnknown = "client_version_unknown"
	// ClientReasonBelowMinimum means the client sent a version below policy.
	ClientReasonBelowMinimum = "client_version_below_minimum"
	// ClientReasonSchemaTooOld means the client speaks an older API schema.
	ClientReasonSchemaTooOld = "client_schema_below_minimum"
	// ClientReasonEligible means ride rows may be returned.
	ClientReasonEligible = "eligible"
)

// CurrentAPISchemaVersion is the schema this build of the service speaks. A
// client below it cannot be trusted to parse ride fields it has never seen.
const CurrentAPISchemaVersion = 1

// rideCapableAppTypes are the client types that have ride screens. Anything
// else is refused rather than guessed at: "unknown" must not be read as "old
// enough to be fine".
var rideCapableAppTypes = map[string]struct{}{
	"customer": {},
	"courier":  {},
}

// Evaluate decides whether this client may receive ride rows.
//
// The unknown-version branch fails closed on purpose. A missing header is the
// normal state for the oldest builds, which are precisely the ones that must
// not receive a ride order, so treating "unknown" as "probably fine" would
// select for exactly the wrong population.
func (g RideClientGate) Evaluate(client ClientVersion) ClientCompatibility {
	appType := strings.ToLower(strings.TrimSpace(client.AppType))
	if appType != "" {
		if _, ok := rideCapableAppTypes[appType]; !ok {
			return ClientCompatibility{AllowRide: false, Reason: ClientReasonNotRideCapable}
		}
	}

	// A schema below the current one is a stronger signal than a version code:
	// it says the client cannot parse the payload, not merely that it is old.
	if client.SchemaVersionSet && client.SchemaVersion > 0 && client.SchemaVersion < CurrentAPISchemaVersion {
		return ClientCompatibility{AllowRide: false, Reason: ClientReasonSchemaTooOld}
	}

	if !client.VersionCodeSet || client.VersionCode <= 0 {
		return ClientCompatibility{AllowRide: false, Reason: ClientReasonVersionUnknown}
	}

	if g.MinSupportedVersionCode > 0 && client.VersionCode < g.MinSupportedVersionCode {
		return ClientCompatibility{AllowRide: false, Reason: ClientReasonBelowMinimum}
	}

	return ClientCompatibility{AllowRide: true, Reason: ClientReasonEligible}
}

// ParseClientVersion reads the headers the Android clients already send
// (AuthInterceptor.kt): X-App-Type, X-App-Version-Code, X-App-Schema-Version.
//
// An unparseable version is reported as unset rather than as zero, so a
// malformed header lands in the same fail-closed branch as a missing one
// instead of silently comparing as a very old build.
func ParseClientVersion(get func(string) string) ClientVersion {
	client := ClientVersion{}
	if get == nil {
		return client
	}
	client.AppType = strings.TrimSpace(get("X-App-Type"))

	if raw := strings.TrimSpace(get("X-App-Version-Code")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			client.VersionCode = parsed
			client.VersionCodeSet = true
		}
	}
	if raw := strings.TrimSpace(get("X-App-Schema-Version")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			client.SchemaVersion = parsed
			client.SchemaVersionSet = true
		}
	}
	return client
}

// FilterRideOrdersForClient removes ride orders the client cannot render and
// returns how many were withheld.
//
// It returns the same slice header when nothing is withheld, so the common
// case allocates nothing.
func FilterRideOrdersForClient(orders []*Order, compat ClientCompatibility) ([]*Order, int) {
	if compat.AllowRide {
		return orders, 0
	}
	kept := make([]*Order, 0, len(orders))
	withheld := 0
	for _, order := range orders {
		if order != nil && IsRideOrder(order) {
			withheld++
			continue
		}
		kept = append(kept, order)
	}
	return kept, withheld
}

// IsRideOrder reports whether an order belongs to the ride vertical.
//
// Two signals are checked, and the second one is not redundant. Rows written
// before the category was normalised can carry an empty service_category while
// their model still says `can_ride`, which is the catalog code ride dispatch
// uses. A gate that read only the category would hand exactly those rows to an
// old client, and they are the oldest rows in the table.
func IsRideOrder(order *Order) bool {
	if order == nil {
		return false
	}
	if category := CanonicalServiceCategoryFor(order); category != nil {
		return *category == CanonicalRideHailing
	}
	return CanonicalServiceCategoryForModel(order.Model) == string(CanonicalRideHailing)
}
