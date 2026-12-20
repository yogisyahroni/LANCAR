package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"tembus/order-service/internal/domain"
)

// Courier withholding (PPh 21) for roadside settlements, tested as behaviour.
//
// The rule that matters for money: a missing or failed NPWP lookup must NOT be
// read as "no withholding". The higher rate applies when the profile cannot be
// trusted, and a lookup error is surfaced to the caller instead of silently
// paying the courier in full.

type taxProfileStub struct {
	hasNPWP bool
	err     error
	calls   int
}

func (s *taxProfileStub) HasNPWP(context.Context, string) (bool, error) {
	s.calls++
	return s.hasNPWP, s.err
}

// Unused by the policy under test, but required to satisfy domain.TaxRepository.
func (s *taxProfileStub) GetActiveRuleByCode(context.Context, string) (*domain.TaxRule, error) {
	return nil, nil
}
func (s *taxProfileStub) GetDefaultPPNRule(context.Context) (*domain.TaxRule, error) { return nil, nil }
func (s *taxProfileStub) SaveEFakturExport(context.Context, *domain.TaxEFakturExport) error {
	return nil
}
func (s *taxProfileStub) GetEFakturExportByPeriod(context.Context, string) (*domain.TaxEFakturExport, error) {
	return nil, nil
}
func (s *taxProfileStub) UpdateEFakturExportStatus(context.Context, string, string) error { return nil }
func (s *taxProfileStub) AggregateTaxByPeriod(context.Context, string) (int64, int64, error) {
	return 0, 0, nil
}
func (s *taxProfileStub) GetEFakturDetailsByPeriod(context.Context, string, string, string) ([]domain.EFakturDetailRecord, error) {
	return nil, nil
}

type configStub struct {
	floats map[string]float64
	lookups int
}

func (c *configStub) GetConfig(context.Context, string) (*domain.SystemConfig, error) { return nil, nil }
func (c *configStub) GetFloatConfig(_ context.Context, key string, fallback float64) float64 {
	c.lookups++
	if v, ok := c.floats[key]; ok {
		return v
	}
	return fallback
}
func (c *configStub) GetIntConfig(_ context.Context, _ string, fallback int) int { return fallback }
func (c *configStub) GetStringConfig(_ context.Context, _ string, fallback string) string {
	return fallback
}

func TestWithholdingFailsWhenConfigurationUnavailable(t *testing.T) {
	// A nil repo must be an error, never zero withholding: paying the courier
	// the full amount and booking no tax is a silent under-withholding.
	for name, policy := range map[string]domain.RoadsideSettlementTaxPolicy{
		"nil tax repo":    NewRoadsideSettlementTaxPolicy(nil, &configStub{}),
		"nil config repo": NewRoadsideSettlementTaxPolicy(&taxProfileStub{}, nil),
	} {
		amount, err := policy.CalculateWithholding(context.Background(), "courier-1", 1_000_000)
		if err == nil {
			t.Errorf("%s: expected an error, got nil", name)
		}
		if amount != 0 {
			t.Errorf("%s: expected zero amount on error, got %d", name, amount)
		}
	}
}

func TestWithholdingSurfacesNPWPLookupFailure(t *testing.T) {
	// A failed lookup must not fall back to either rate silently.
	policy := NewRoadsideSettlementTaxPolicy(
		&taxProfileStub{err: errors.New("tax service unavailable")},
		&configStub{},
	)
	_, err := policy.CalculateWithholding(context.Background(), "courier-1", 1_000_000)
	if err == nil {
		t.Fatal("a failed NPWP lookup must be reported")
	}
	if !strings.Contains(err.Error(), "tax service unavailable") {
		t.Errorf("error should carry the cause, got: %v", err)
	}
}

func TestWithholdingUsesLowerDefaultRateWithNPWP(t *testing.T) {
	// 2.5% is the configured default for a courier who has an NPWP.
	policy := NewRoadsideSettlementTaxPolicy(&taxProfileStub{hasNPWP: true}, &configStub{})
	got, err := policy.CalculateWithholding(context.Background(), "courier-1", 1_000_000)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != 25_000 {
		t.Fatalf("withholding with NPWP = %d, want 25000 (2.5%%)", got)
	}
}

func TestWithholdingUsesHigherDefaultRateWithoutNPWP(t *testing.T) {
	// 3% applies when there is no NPWP. Falling back to the lower rate here
	// would under-withhold.
	policy := NewRoadsideSettlementTaxPolicy(&taxProfileStub{hasNPWP: false}, &configStub{})
	got, err := policy.CalculateWithholding(context.Background(), "courier-1", 1_000_000)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != 30_000 {
		t.Fatalf("withholding without NPWP = %d, want 30000 (3%%)", got)
	}
}

func TestWithholdingPrefersConfiguredRateOverDefault(t *testing.T) {
	// Rates come from config so a regulation change does not need a deploy.
	cfg := &configStub{floats: map[string]float64{
		"PPH21_COURIER_RATE_NPWP": 5.0,
	}}
	policy := NewRoadsideSettlementTaxPolicy(&taxProfileStub{hasNPWP: true}, cfg)
	got, err := policy.CalculateWithholding(context.Background(), "courier-1", 1_000_000)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != 50_000 {
		t.Fatalf("withholding = %d, want 50000 (configured 5%%)", got)
	}
}

func TestWithholdingRoundsHalfUp(t *testing.T) {
	// 2.5% of 10,001 = 250.025 -> 250 after half-up rounding in minor units.
	policy := NewRoadsideSettlementTaxPolicy(&taxProfileStub{hasNPWP: true}, &configStub{})
	got, err := policy.CalculateWithholding(context.Background(), "courier-1", 10_001)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != 250 {
		t.Fatalf("withholding = %d, want 250", got)
	}
}

func TestWithholdingFromRateDoesNotLookUpConfig(t *testing.T) {
	// The finalizer passes an immutable rate; a second lookup could pick up a
	// rate that changed after the decision was made, splitting a settlement
	// across two different tax rates.
	cfg := &configStub{floats: map[string]float64{"PPH21_COURIER_RATE_NPWP": 9.0}}
	policy := NewRoadsideSettlementTaxPolicy(&taxProfileStub{hasNPWP: true}, cfg)

	got, err := policy.CalculateWithholdingFromRate(1_000_000, 2.5)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != 25_000 {
		t.Fatalf("withholding = %d, want 25000 from the supplied rate", got)
	}
	if cfg.lookups != 0 {
		t.Errorf("CalculateWithholdingFromRate performed %d config lookup(s), want 0", cfg.lookups)
	}
}

func TestWithholdingFromRateRejectsInvalidRate(t *testing.T) {
	policy := NewRoadsideSettlementTaxPolicy(&taxProfileStub{}, &configStub{})
	for _, rate := range []float64{-1, 101} {
		if _, err := policy.CalculateWithholdingFromRate(1_000_000, rate); err == nil {
			t.Errorf("rate %v must be rejected", rate)
		}
	}
}
