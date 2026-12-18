package domain

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Ride vehicle verification statuses. courier_vehicles has stored these
// lowercase values since the courier profile migration, so ride-hailing reuses
// them instead of introducing a second vocabulary.
const (
	RideVehicleVerificationPending   = "pending"
	RideVehicleVerificationApproved  = "approved"
	RideVehicleVerificationRejected  = "rejected"
	RideVehicleVerificationSuspended = "suspended"

	RideServiceClassSourceDerived       = "DERIVED"
	RideServiceClassSourceAdminOverride = "ADMIN_OVERRIDE"

	RidePowertrainICE = "ICE"
	RidePowertrainEV  = "EV"
)

var (
	// ErrRideServiceClassUnmatched is returned when no rule claims a vehicle.
	// It fails closed: an unrecognised vehicle is not offered for ride.
	ErrRideServiceClassUnmatched = errors.New("ride vehicle matches no service class rule")

	// ErrRideServiceClassAmbiguous is returned when more than one rule claims a
	// vehicle. Two classes for one vehicle is a configuration bug, so it is
	// rejected instead of silently picking the first row.
	ErrRideServiceClassAmbiguous = errors.New("ride vehicle matches more than one service class rule")

	// ErrRideVehicleNotVerified is returned when a vehicle is not approved and
	// therefore may not receive ride orders.
	ErrRideVehicleNotVerified = errors.New("ride vehicle is not verified")
)

// NormalizeRideVerificationStatus maps an admin-supplied status to the stored
// lowercase value. RH-002 acceptance text says VERIFIED while the courier
// tables have always stored approved, so both spellings resolve to approved.
func NormalizeRideVerificationStatus(status string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case RideVehicleVerificationPending:
		return RideVehicleVerificationPending, true
	case RideVehicleVerificationApproved, "verified":
		return RideVehicleVerificationApproved, true
	case RideVehicleVerificationRejected:
		return RideVehicleVerificationRejected, true
	case RideVehicleVerificationSuspended:
		return RideVehicleVerificationSuspended, true
	default:
		return "", false
	}
}

// RideVehicleAttributes are the facts that decide a vehicle's service class.
// Every field is optional because a rule only constrains what it cares about.
type RideVehicleAttributes struct {
	VehicleType string  `json:"vehicle_type"`
	Powertrain  string  `json:"powertrain"`
	EngineCC    *int    `json:"engine_cc,omitempty"`
	SeatCount   *int    `json:"seat_count,omitempty"`
	TierHint    *string `json:"tier_hint,omitempty"`
	// Accessibility declares capabilities a passenger may need (L14, Pasal 6
	// huruf g): wheelchair access, child seat, service animal, hearing support.
	// Validated against the closed catalog so a passenger request can actually be
	// matched — free text could be stored but never compared.
	Accessibility []string `json:"accessibility,omitempty"`
}

// Validate rejects attributes that cannot exist in the catalog.
func (a RideVehicleAttributes) Validate() error {
	if a.VehicleType != RideVehicleMotor && a.VehicleType != RideVehicleCar {
		return fmt.Errorf("ride vehicle_type %q is not supported", a.VehicleType)
	}
	if a.Powertrain != RidePowertrainICE && a.Powertrain != RidePowertrainEV {
		return fmt.Errorf("ride powertrain %q is not supported", a.Powertrain)
	}
	if a.EngineCC != nil && *a.EngineCC <= 0 {
		return fmt.Errorf("ride engine_cc must be positive")
	}
	if a.SeatCount != nil && *a.SeatCount <= 0 {
		return fmt.Errorf("ride seat_count must be positive")
	}
	if a.VehicleType == RideVehicleMotor && a.SeatCount != nil {
		return fmt.Errorf("ride motorcycle must not declare seat_count")
	}
	if a.Powertrain == RidePowertrainEV && a.EngineCC != nil {
		return fmt.Errorf("ride electric vehicle must not declare engine_cc")
	}
	normalized, err := NormalizeRideAccessibilityFeatures(a.Accessibility)
	if err != nil {
		return err
	}
	// A motorcycle cannot carry a wheelchair. Accepting the claim would let a
	// passenger request wheelchair access and be matched to a vehicle that
	// physically cannot serve them — worse than having no attribute at all,
	// because it looks like the need was met.
	if a.VehicleType == RideVehicleMotor {
		for _, code := range normalized {
			if code == RideAccessibilityWheelchairRamp || code == RideAccessibilityChildSeat {
				return fmt.Errorf("ride motorcycle must not declare %s accessibility", code)
			}
		}
	}
	if a.TierHint != nil {
		switch *a.TierHint {
		case "HEMAT", "NYAMAN", "XL":
		default:
			return fmt.Errorf("ride tier_hint %q is not supported", *a.TierHint)
		}
	}
	return nil
}

// RideServiceClassRule is one row of a versioned rule set. A NULL criterion is
// a wildcard; a rule with every criterion NULL would match every vehicle, so
// Validate requires at least one.
type RideServiceClassRule struct {
	Version      int       `db:"version" json:"version"`
	ServiceClass string    `db:"service_class" json:"service_class"`
	VehicleType  string    `db:"vehicle_type" json:"vehicle_type"`
	Powertrain   *string   `db:"powertrain" json:"powertrain,omitempty"`
	EngineCCMin  *int      `db:"engine_cc_min" json:"engine_cc_min,omitempty"`
	EngineCCMax  *int      `db:"engine_cc_max" json:"engine_cc_max,omitempty"`
	SeatCountMin *int      `db:"seat_count_min" json:"seat_count_min,omitempty"`
	SeatCountMax *int      `db:"seat_count_max" json:"seat_count_max,omitempty"`
	TierHint     *string   `db:"tier_hint" json:"tier_hint,omitempty"`
	PositionPct  int       `db:"position_pct" json:"position_pct"`
	Active       bool      `db:"active" json:"active"`
	CreatedAt    time.Time `db:"created_at" json:"created_at"`
}

// Validate rejects a rule that can never match or that could overlap every
// other rule.
func (r RideServiceClassRule) Validate() error {
	if strings.TrimSpace(r.ServiceClass) == "" {
		return fmt.Errorf("ride service class rule requires service_class")
	}
	if r.VehicleType != RideVehicleMotor && r.VehicleType != RideVehicleCar {
		return fmt.Errorf("ride service class rule vehicle_type %q is not supported", r.VehicleType)
	}
	if r.Powertrain != nil && *r.Powertrain != RidePowertrainICE && *r.Powertrain != RidePowertrainEV {
		return fmt.Errorf("ride service class rule powertrain %q is not supported", *r.Powertrain)
	}
	if r.Powertrain == nil && r.EngineCCMin == nil && r.EngineCCMax == nil &&
		r.SeatCountMin == nil && r.SeatCountMax == nil && r.TierHint == nil {
		return fmt.Errorf("ride service class rule %q constrains nothing", r.ServiceClass)
	}
	if r.EngineCCMin != nil && *r.EngineCCMin <= 0 {
		return fmt.Errorf("ride service class rule engine_cc_min must be positive")
	}
	if r.EngineCCMax != nil && *r.EngineCCMax <= 0 {
		return fmt.Errorf("ride service class rule engine_cc_max must be positive")
	}
	if r.EngineCCMin != nil && r.EngineCCMax != nil && *r.EngineCCMin >= *r.EngineCCMax {
		return fmt.Errorf("ride service class rule engine_cc_min must be below engine_cc_max")
	}
	if r.SeatCountMin != nil && *r.SeatCountMin <= 0 {
		return fmt.Errorf("ride service class rule seat_count_min must be positive")
	}
	if r.SeatCountMax != nil && *r.SeatCountMax <= 0 {
		return fmt.Errorf("ride service class rule seat_count_max must be positive")
	}
	if r.SeatCountMin != nil && r.SeatCountMax != nil && *r.SeatCountMin > *r.SeatCountMax {
		return fmt.Errorf("ride service class rule seat_count_min must not exceed seat_count_max")
	}
	if r.PositionPct < 0 || r.PositionPct > 100 {
		return fmt.Errorf("ride service class rule position_pct %d must be between 0 and 100", r.PositionPct)
	}
	return nil
}

// Matches reports whether this rule claims the given vehicle attributes.
func (r RideServiceClassRule) Matches(a RideVehicleAttributes) bool {
	if r.VehicleType != a.VehicleType {
		return false
	}
	if r.Powertrain != nil && *r.Powertrain != a.Powertrain {
		return false
	}
	if r.EngineCCMin != nil && (a.EngineCC == nil || *a.EngineCC < *r.EngineCCMin) {
		return false
	}
	if r.EngineCCMax != nil && (a.EngineCC == nil || *a.EngineCC > *r.EngineCCMax) {
		return false
	}
	if r.SeatCountMin != nil && (a.SeatCount == nil || *a.SeatCount < *r.SeatCountMin) {
		return false
	}
	if r.SeatCountMax != nil && (a.SeatCount == nil || *a.SeatCount > *r.SeatCountMax) {
		return false
	}
	if r.TierHint != nil && (a.TierHint == nil || *a.TierHint != *r.TierHint) {
		return false
	}
	return true
}

// ClassifyVehicle returns the single service class that claims the vehicle.
// Zero matches and multiple matches are both errors; guessing would put a
// vehicle in a class its documents do not support.
func ClassifyVehicle(a RideVehicleAttributes, rules []RideServiceClassRule) (string, error) {
	if err := a.Validate(); err != nil {
		return "", err
	}
	var matched []string
	seen := make(map[string]struct{}, len(rules))
	for _, rule := range rules {
		if !rule.Active || !rule.Matches(a) {
			continue
		}
		if _, ok := seen[rule.ServiceClass]; ok {
			continue
		}
		seen[rule.ServiceClass] = struct{}{}
		matched = append(matched, rule.ServiceClass)
	}
	switch len(matched) {
	case 0:
		return "", ErrRideServiceClassUnmatched
	case 1:
		return matched[0], nil
	default:
		return "", fmt.Errorf("%w: %s", ErrRideServiceClassAmbiguous, strings.Join(matched, ", "))
	}
}

// RideCatalogModel is one vehicle model an admin can attach a driver vehicle
// to. Adding a model is a row insert, never a deploy.
type RideCatalogModel struct {
	ID          uuid.UUID `db:"id" json:"id"`
	Brand       string    `db:"brand" json:"brand"`
	Model       string    `db:"model" json:"model"`
	VehicleType string    `db:"vehicle_type" json:"vehicle_type"`
	BodyType    *string   `db:"body_type" json:"body_type,omitempty"`
	EngineCC    *int      `db:"engine_cc" json:"engine_cc,omitempty"`
	Powertrain  string    `db:"powertrain" json:"powertrain"`
	SeatCount   *int      `db:"seat_count" json:"seat_count,omitempty"`
	TierHint    *string   `db:"tier_hint" json:"tier_hint,omitempty"`
	// Accessibility declares what a passenger may need from this model (L14).
	// Stored as a DB array so dispatch can filter with `@>` instead of parsing
	// JSON per row; see migration 20261218000007.
	Accessibility []string  `db:"accessibility" json:"accessibility,omitempty"`
	Active        bool      `db:"active" json:"active"`
	CreatedAt     time.Time `db:"created_at" json:"created_at"`
	UpdatedAt     time.Time `db:"updated_at" json:"updated_at"`
}

// Validate rejects a catalog row that could not be classified.
func (m RideCatalogModel) Validate() error {
	if strings.TrimSpace(m.Brand) == "" || strings.TrimSpace(m.Model) == "" {
		return fmt.Errorf("ride catalog model requires brand and model")
	}
	return RideVehicleAttributes{
		VehicleType:   m.VehicleType,
		Powertrain:    m.Powertrain,
		EngineCC:      m.EngineCC,
		SeatCount:     m.SeatCount,
		TierHint:      m.TierHint,
		Accessibility: m.Accessibility,
	}.Validate()
}

// Attributes returns the classification inputs for this catalog row.
func (m RideCatalogModel) Attributes() RideVehicleAttributes {
	return RideVehicleAttributes{
		VehicleType:   m.VehicleType,
		Powertrain:    m.Powertrain,
		EngineCC:      m.EngineCC,
		SeatCount:     m.SeatCount,
		TierHint:      m.TierHint,
		Accessibility: m.Accessibility,
	}
}

// RideVehicleClassification is the outcome of classifying or overriding one
// driver vehicle.
type RideVehicleClassification struct {
	CourierVehicleID   uuid.UUID  `db:"courier_vehicle_id" json:"courier_vehicle_id"`
	CourierProfileID   uuid.UUID  `db:"courier_profile_id" json:"courier_profile_id"`
	CatalogID          *uuid.UUID `db:"catalog_id" json:"catalog_id,omitempty"`
	ServiceClass       string     `db:"service_class" json:"service_class"`
	ServiceClassSource string     `db:"service_class_source" json:"service_class_source"`
	VerificationStatus string     `db:"verification_status" json:"verification_status"`
	VerifiedBy         *uuid.UUID `db:"verified_by" json:"verified_by,omitempty"`
	VerifiedAt         *time.Time `db:"verified_at" json:"verified_at,omitempty"`
}

// RideEligibleVehicle is a driver vehicle that may receive a ride order of a
// given service class.
type RideEligibleVehicle struct {
	CourierProfileID uuid.UUID `db:"courier_profile_id" json:"courier_profile_id"`
	CourierVehicleID uuid.UUID `db:"courier_vehicle_id" json:"courier_vehicle_id"`
	ServiceClass     string    `db:"service_class" json:"service_class"`
}

// RideVehicleRepository stores the ride vehicle catalog, the versioned class
// rules, and each driver vehicle's classification.
type RideVehicleRepository interface {
	CatalogModels(ctx context.Context, vehicleType string, activeOnly bool) ([]RideCatalogModel, error)
	AddCatalogModel(ctx context.Context, model RideCatalogModel, actorID *uuid.UUID) (*RideCatalogModel, error)
	CurrentServiceClassRules(ctx context.Context) ([]RideServiceClassRule, error)
	ClassifyAndStore(ctx context.Context, courierVehicleID, actorID uuid.UUID) (*RideVehicleClassification, error)
	OverrideServiceClass(ctx context.Context, courierVehicleID, actorID uuid.UUID, serviceClass, reason string) (*RideVehicleClassification, error)
	SetVerificationStatus(ctx context.Context, courierVehicleID, actorID uuid.UUID, status string) (*RideVehicleClassification, error)
	RideEligibleVehicles(ctx context.Context, serviceClass string, limit int) ([]RideEligibleVehicle, error)
}
