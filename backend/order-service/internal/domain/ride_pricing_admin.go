package domain

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

// RidePricingConfigAudit is one row of ride_pricing_config_audit. The table is
// append-only (a trigger rejects UPDATE and DELETE), so this type is read-only
// on purpose: the admin console needs to show who changed a live price and why,
// and nothing in the service is allowed to rewrite that record.
type RidePricingConfigAudit struct {
	ID              uuid.UUID  `db:"id" json:"id"`
	Entity          string     `db:"entity" json:"entity"`
	Action          string     `db:"action" json:"action"`
	ActorID         *uuid.UUID `db:"actor_id" json:"actor_id,omitempty"`
	Reason          *string    `db:"reason" json:"reason,omitempty"`
	PreviousVersion *int64     `db:"previous_version" json:"previous_version,omitempty"`
	NewVersion      *int64     `db:"new_version" json:"new_version,omitempty"`
	// The audit columns are nullable jsonb: the first row for an entity has no
	// previous config. They are pointers so a NULL scans to nil instead of
	// failing the whole admin snapshot.
	PreviousConfig *json.RawMessage `db:"previous_config" json:"previous_config,omitempty"`
	NewConfig      *json.RawMessage `db:"new_config" json:"new_config,omitempty"`
	CreatedAt      time.Time        `db:"created_at" json:"created_at"`
}

// RidePricingConfigSnapshot is everything an operator must be able to see
// before publishing a price: the policy in force, the tariff bands effective
// now, the month's promo budget, and the recent audit trail. Reading it in one
// call is deliberate — a screen that fetches policy and bands separately can
// render a combination that never existed.
type RidePricingConfigSnapshot struct {
	Policy         *RidePricingPolicy       `json:"policy"`
	TariffBands    []RideTariffBand         `json:"tariff_bands"`
	PromoBudget    *RidePromoBudget         `json:"promo_budget,omitempty"`
	RecentAudit    []RidePricingConfigAudit `json:"recent_audit"`
	FixtureAllowed bool                     `json:"fixture_allowed"`
	// TariffFreshness carries the L3 admin banner and staleness alert. It is part of
	// the snapshot rather than a separate endpoint so an operator loading the pricing
	// console cannot miss the warning: the numbers and their legal status arrive
	// together.
	TariffFreshness RideTariffFreshness `json:"tariff_freshness"`
}

// RidePricingAdminRepository is the read/write surface the admin console needs.
// It is a separate interface from RidePricingRepository so a quote-path fake
// does not have to grow admin methods it will never call, and so a test can
// assert exactly which admin operations a handler is able to reach.
type RidePricingAdminRepository interface {
	CurrentPolicy(ctx context.Context) (*RidePricingPolicy, error)
	PublishPolicy(ctx context.Context, policy RidePricingPolicy, actorID *uuid.UUID, reason string) (*RidePricingPolicy, error)
	ListTariffBands(ctx context.Context, at time.Time) ([]RideTariffBand, error)
	UpsertTariffBand(ctx context.Context, band RideTariffBand, actorID *uuid.UUID, reason string) (*RideTariffBand, error)
	PromoBudget(ctx context.Context, month time.Time) (*RidePromoBudget, error)
	SetPromoBudget(ctx context.Context, month time.Time, budgetIDR int64, actorID *uuid.UUID, reason string) (*RidePromoBudget, error)
	RecentConfigAudit(ctx context.Context, limit int) ([]RidePricingConfigAudit, error)
}

// MinRidePricingChangeReasonLength is the shortest reason the audit trail
// accepts. "x" is not an audit trail: when the price of a live ride changes,
// the row has to explain itself months later.
const MinRidePricingChangeReasonLength = 8

// ValidateRidePricingChangeReason rejects a missing or placeholder reason.
func ValidateRidePricingChangeReason(reason string) error {
	trimmed := strings.TrimSpace(reason)
	if len(trimmed) < MinRidePricingChangeReasonLength {
		return fmt.Errorf("ride pricing change reason must be at least %d characters", MinRidePricingChangeReasonLength)
	}
	return nil
}

// RidePromoMonth normalises an instant to the first day of its UTC month. The
// promo budget table stores one row per month and its CHECK constraint refuses
// anything else, so accepting a mid-month date in the admin request would turn
// a correctable input error into a 500 from the database.
func RidePromoMonth(at time.Time) time.Time {
	utc := at.UTC()
	return time.Date(utc.Year(), utc.Month(), 1, 0, 0, 0, 0, time.UTC)
}

// ApplicableTariffBands filters bands to those in force at the given instant.
// The repository already filters by SQL; this helper exists so the handler can
// be tested without a database and so both paths share one definition.
func ApplicableTariffBands(bands []RideTariffBand, at time.Time) []RideTariffBand {
	applicable := make([]RideTariffBand, 0, len(bands))
	for _, band := range bands {
		if band.EffectiveFrom.After(at) {
			continue
		}
		if band.EffectiveTo != nil && !band.EffectiveTo.After(at) {
			continue
		}
		applicable = append(applicable, band)
	}
	return applicable
}
