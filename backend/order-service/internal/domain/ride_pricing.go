package domain

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Ride vehicle types are the only two the tariff table covers today. Adding a
// third type is a schema change (CHECK constraint) on purpose: a typo must not
// silently create an unpriced vehicle class.
const (
	RideVehicleMotor = "MOTOR"
	RideVehicleCar   = "CAR"

	// RideMotorCommissionCapBPS is open question 2.1 answered as a hard rule:
	// platform commission for a motorcycle ride is capped at 8%, i.e. 800
	// basis points. The database CHECK and this validator both enforce it.
	RideMotorCommissionCapBPS = 800

	rideCommissionRateMaxBPS = 10000
	rideBasisPointsScale     = 10000
)

var (
	// ErrRideMotorCommissionCap is returned when a motorcycle commission rate
	// is above the 8% ceiling. Callers map it to a validation error, never to
	// a silent clamp: an admin who typed 9% must see the rejection.
	ErrRideMotorCommissionCap = errors.New("ride motorcycle commission rate exceeds the 8% cap")

	// ErrRideFixtureTariff is returned when a fixture tariff band (no official
	// source) is used outside development. Fixture values exist so the system
	// can be tested; they must never price a real ride.
	ErrRideFixtureTariff = errors.New("ride tariff band is an unverified fixture and cannot be used outside development")

	// ErrRideTariffUnavailable is returned when no tariff band covers the
	// requested vehicle type and zone. Ride quotes fail closed: an unpriced
	// ride must never fall back to a generic delivery formula.
	ErrRideTariffUnavailable = errors.New("ride tariff band is not configured for this vehicle type and zone")

	// ErrRideClassesUnavailable (paket 06): the customer ride class selector
	// cannot be served (repository not wired or rules unreadable).
	ErrRideClassesUnavailable = errors.New("ride service classes are not configured")

	// ErrRideServiceClassUnavailable is returned when the quote names a service
	// class that no active rule claims. This is a client-facing answer (the class
	// list changed, or the caller sent a stale code), not a server fault: mapping
	// it to 500 told the app to retry a request that can never succeed and counted
	// a stale client as an outage.
	ErrRideServiceClassUnavailable = errors.New("ride service class is not available")

	// ErrRideServiceClassRequired is returned when a ride quote arrives without a
	// service class. Ride pricing cannot pick a tariff band without one, and
	// guessing would price the wrong vehicle.
	ErrRideServiceClassRequired = errors.New("ride quote requires a service class")
	// ErrRideZoneUnresolved is returned when the pickup coordinates fall
	// outside every configured ride zone.
	ErrRideZoneUnresolved = errors.New("pickup location is outside any ride zone")
)

// RideTariffBand is one row of the regulated per-kilometre range for a vehicle
// type and zone. Both bounds are stored because the official table is a range;
// the quote picks a position inside it. All amounts are integer Rupiah.
type RideTariffBand struct {
	ID                    uuid.UUID  `db:"id" json:"id"`
	VehicleType           string     `db:"vehicle_type" json:"vehicle_type"`
	ZoneCode              string     `db:"zone_code" json:"zone_code"`
	MinPerKMIDR           int64      `db:"min_per_km_idr" json:"min_per_km_idr"`
	MaxPerKMIDR           int64      `db:"max_per_km_idr" json:"max_per_km_idr"`
	MinFareFirst4KMIDRMin int64      `db:"min_fare_first_4km_idr_min" json:"min_fare_first_4km_idr_min"`
	MinFareFirst4KMIDRMax int64      `db:"min_fare_first_4km_idr_max" json:"min_fare_first_4km_idr_max"`
	EffectiveFrom         time.Time  `db:"effective_from" json:"effective_from"`
	EffectiveTo           *time.Time `db:"effective_to" json:"effective_to,omitempty"`
	SourceRef             *string    `db:"source_ref" json:"source_ref,omitempty"`
	VerifiedBy            *uuid.UUID `db:"verified_by" json:"verified_by,omitempty"`
	VerifiedAt            *time.Time `db:"verified_at" json:"verified_at,omitempty"`
	IsFixture             bool       `db:"is_fixture" json:"is_fixture"`
	CreatedAt             time.Time  `db:"created_at" json:"created_at"`
	UpdatedAt             time.Time  `db:"updated_at" json:"updated_at"`
}

// Validate rejects a band that could produce a nonsensical price. It does not
// decide whether the band is legally usable; Usable does that per environment.
func (b RideTariffBand) Validate() error {
	if b.VehicleType != RideVehicleMotor && b.VehicleType != RideVehicleCar {
		return fmt.Errorf("ride tariff band vehicle_type %q is not supported", b.VehicleType)
	}
	if code := strings.TrimSpace(b.ZoneCode); code == "" || len(code) > 8 {
		return fmt.Errorf("ride tariff band zone_code %q must be 1-8 characters", b.ZoneCode)
	}
	if b.MinPerKMIDR <= 0 {
		return fmt.Errorf("ride tariff band min_per_km_idr must be positive")
	}
	if b.MaxPerKMIDR < b.MinPerKMIDR {
		return fmt.Errorf("ride tariff band max_per_km_idr must be >= min_per_km_idr")
	}
	if b.MinFareFirst4KMIDRMin <= 0 {
		return fmt.Errorf("ride tariff band min_fare_first_4km_idr_min must be positive")
	}
	if b.MinFareFirst4KMIDRMax < b.MinFareFirst4KMIDRMin {
		return fmt.Errorf("ride tariff band min_fare_first_4km_idr_max must be >= min")
	}
	if b.EffectiveTo != nil && !b.EffectiveTo.After(b.EffectiveFrom) {
		return fmt.Errorf("ride tariff band effective_to must be after effective_from")
	}
	if b.IsFixture {
		return nil
	}
	if b.SourceRef == nil || strings.TrimSpace(*b.SourceRef) == "" {
		return fmt.Errorf("ride tariff band requires source_ref unless it is a fixture")
	}
	if b.VerifiedBy == nil || b.VerifiedAt == nil {
		return fmt.Errorf("ride tariff band requires verified_by and verified_at unless it is a fixture")
	}
	return nil
}

// Usable enforces the rule that only a verified band may price a real ride.
// allowFixture comes from RidePricingEnvironmentAllowsFixture.
func (b RideTariffBand) Usable(allowFixture bool) error {
	if err := b.Validate(); err != nil {
		return err
	}
	if b.IsFixture && !allowFixture {
		return ErrRideFixtureTariff
	}
	return nil
}

// RidePricingEnvironmentAllowsFixture reports whether fixture tariff values may
// be used. Anything that is not an explicit development or test environment is
// treated as production-like, so an unset ENVIRONMENT fails closed.
func RidePricingEnvironmentAllowsFixture(environment string) bool {
	switch strings.ToLower(strings.TrimSpace(environment)) {
	case "development", "dev", "local", "test":
		return true
	default:
		return false
	}
}

// RidePricingPolicy is one immutable version of the non-tariff pricing
// configuration. A change inserts a new version; running orders keep the
// version they were priced with.
type RidePricingPolicy struct {
	Version                     int64 `db:"version" json:"version"`
	TariffIncludesAppFee        bool  `db:"tariff_includes_app_fee" json:"tariff_includes_app_fee"`
	CommissionFloorRateBPS      int   `db:"commission_floor_rate_bps" json:"commission_floor_rate_bps"`
	CommissionFloorAmountIDR    int64 `db:"commission_floor_amount_idr" json:"commission_floor_amount_idr"`
	MaxSubsidyPerOrderIDR       int64 `db:"max_subsidy_per_order_idr" json:"max_subsidy_per_order_idr"`
	PickupThresholdM            int   `db:"pickup_threshold_m" json:"pickup_threshold_m"`
	PickupIncentiveRatePerKMIDR int64 `db:"pickup_incentive_rate_per_km_idr" json:"pickup_incentive_rate_per_km_idr"`
	ChainMaxDropoffToPickupM    int   `db:"chain_max_dropoff_to_pickup_m" json:"chain_max_dropoff_to_pickup_m"`
	ChainMaxRemainingMinutes    int   `db:"chain_max_remaining_minutes" json:"chain_max_remaining_minutes"`
	ChainReservationTTLSeconds  int   `db:"chain_reservation_ttl_seconds" json:"chain_reservation_ttl_seconds"`
	DriverInsuranceCostIDR      int64 `db:"driver_insurance_cost_idr" json:"driver_insurance_cost_idr"`
	// Biaya jemput yang dibayar PENUMPANG (F9). Empat field ini BUKAN insentif
	// jemput di atas: insentif mengalir dari platform ke driver, sedangkan biaya
	// ini ditagihkan ke penumpang untuk jarak yang ditempuh driver menjemputnya.
	//
	// Semuanya disimpan dalam meter dan rupiah bulat, mengikuti gaya kolom
	// pickup_threshold_m yang sudah ada. KM pecahan hanya dipakai di domain saat
	// menghitung, karena jarak memang pecahan; uangnya tetap integer.
	//
	// Default nol berarti fitur ini MATI: penumpang tidak dibebani apa pun
	// sampai admin menerbitkan versi policy yang mengisinya. Itu arah yang aman,
	// karena salah mengisi tarif berarti menagih orang.
	PickupFeeFreeDistanceM int64 `db:"pickup_fee_free_distance_m" json:"pickup_fee_free_distance_m"`
	PickupFeePerKMIDR      int64 `db:"pickup_fee_per_km_idr" json:"pickup_fee_per_km_idr"`
	PickupFeeMaxDistanceM  int64 `db:"pickup_fee_max_distance_m" json:"pickup_fee_max_distance_m"`
	PickupFeeCeilingIDR    int64 `db:"pickup_fee_ceiling_idr" json:"pickup_fee_ceiling_idr"`
	// Harga kontrak tunggu yang dibeli penumpang di muka (F5). Tiga blok,
	// mengikuti keputusan pemilik: 10/20/30 menit. Nilainya adalah DEFAULT
	// 3.000/5.000/7.000 dan wajib dapat diubah admin tanpa deploy, karena itu
	// disimpan sebagai konfigurasi ber-versi di sini, bukan sebagai konstanta.
	//
	// Default nol berarti blok tersebut TIDAK DITAWARKAN. Itu arah yang aman:
	// lebih baik penumpang tidak melihat pilihan daripada melihat harga yang
	// belum pernah disetujui siapa pun.
	WaitingContractBlock10IDR   int64          `db:"waiting_contract_block10_idr" json:"waiting_contract_block10_idr"`
	WaitingContractBlock20IDR   int64          `db:"waiting_contract_block20_idr" json:"waiting_contract_block20_idr"`
	WaitingContractBlock30IDR   int64          `db:"waiting_contract_block30_idr" json:"waiting_contract_block30_idr"`
	WaitingContractGraceSeconds int            `db:"waiting_contract_grace_seconds" json:"waiting_contract_grace_seconds"`
	ChangeReason                *string        `db:"change_reason" json:"change_reason,omitempty"`
	CreatedBy                   *uuid.UUID     `db:"created_by" json:"created_by,omitempty"`
	CreatedAt                   time.Time      `db:"created_at" json:"created_at"`
	CommissionRates             map[string]int `db:"-" json:"commission_rates"`
}

// Validate enforces non-negative integer configuration and the 8% motorcycle
// commission ceiling. Both vehicle types must carry a rate so a quote can
// never fall back to an accidental zero.
func (p RidePricingPolicy) Validate() error {
	if p.CommissionFloorRateBPS < 0 || p.CommissionFloorRateBPS > rideCommissionRateMaxBPS {
		return fmt.Errorf("ride commission_floor_rate_bps must be between 0 and 10000")
	}
	for name, value := range map[string]int64{
		"commission_floor_amount_idr":      p.CommissionFloorAmountIDR,
		"max_subsidy_per_order_idr":        p.MaxSubsidyPerOrderIDR,
		"pickup_incentive_rate_per_km_idr": p.PickupIncentiveRatePerKMIDR,
		"driver_insurance_cost_idr":        p.DriverInsuranceCostIDR,
		"pickup_fee_per_km_idr":            p.PickupFeePerKMIDR,
		"pickup_fee_ceiling_idr":           p.PickupFeeCeilingIDR,
		"waiting_contract_block10_idr":     p.WaitingContractBlock10IDR,
		"waiting_contract_block20_idr":     p.WaitingContractBlock20IDR,
		"waiting_contract_block30_idr":     p.WaitingContractBlock30IDR,
	} {
		if value < 0 {
			return fmt.Errorf("ride %s must not be negative", name)
		}
	}
	for name, value := range map[string]int{
		"pickup_threshold_m":             p.PickupThresholdM,
		"chain_max_dropoff_to_pickup_m":  p.ChainMaxDropoffToPickupM,
		"chain_max_remaining_minutes":    p.ChainMaxRemainingMinutes,
		"chain_reservation_ttl_seconds":  p.ChainReservationTTLSeconds,
		"waiting_contract_grace_seconds": p.WaitingContractGraceSeconds,
	} {
		if value < 0 {
			return fmt.Errorf("ride %s must not be negative", name)
		}
	}
	// Biaya jemput (F9): jarak dalam meter, jadi diperiksa bersama kolom meter
	// yang lain supaya satuan tidak tercampur. Batas jarak di bawah jarak gratis
	// berarti fitur ini tidak akan pernah menagih apa pun, jadi konfigurasinya pasti
	// salah, bukan cara mematikan fitur (untuk mematikan, tarif disetel nol).
	if p.PickupFeeFreeDistanceM < 0 || p.PickupFeeMaxDistanceM < 0 {
		return fmt.Errorf("ride pickup_fee free and max distance must not be negative")
	}
	if p.PickupFeeMaxDistanceM > 0 && p.PickupFeeMaxDistanceM < p.PickupFeeFreeDistanceM {
		return fmt.Errorf("ride pickup_fee_max_distance_m (%d) must not be below pickup_fee_free_distance_m (%d)",
			p.PickupFeeMaxDistanceM, p.PickupFeeFreeDistanceM)
	}
	for _, vehicleType := range []string{RideVehicleMotor, RideVehicleCar} {
		rate, ok := p.CommissionRates[vehicleType]
		if !ok {
			return fmt.Errorf("ride commission rate for %s is required", vehicleType)
		}
		if rate < 0 || rate > rideCommissionRateMaxBPS {
			return fmt.Errorf("ride commission rate for %s must be between 0 and 10000 bps", vehicleType)
		}
	}
	if p.CommissionRates[RideVehicleMotor] > RideMotorCommissionCapBPS {
		return ErrRideMotorCommissionCap
	}
	return nil
}

// CommissionRateBPS returns the configured rate for a vehicle type, or 0 when
// the type is unknown. Callers validate the policy first, so 0 here means
// "no such vehicle type", not "free ride".
func (p RidePricingPolicy) CommissionRateBPS(vehicleType string) int {
	return p.CommissionRates[vehicleType]
}

// PickupFeePolicy menerjemahkan konfigurasi versi ini menjadi policy biaya
// jemput yang dipakai EvaluateRidePickupFee.
//
// Konversi meter->km dilakukan di sini, di satu tempat, karena itu satu-satunya
// perbedaan satuan antara penyimpanan (meter, integer) dan perhitungan (km,
// pecahan). Menaruhnya di pemanggil akan membuat setiap pemanggil berpotensi
// membagi dengan angka yang berbeda.
func (p RidePricingPolicy) PickupFeePolicy() RidePickupFeePolicy {
	toKM := func(meters int64) float64 {
		if meters <= 0 {
			return 0
		}
		return float64(meters) / 1000
	}
	return RidePickupFeePolicy{
		FreeDistanceKM: toKM(p.PickupFeeFreeDistanceM),
		PerKMIDR:       p.PickupFeePerKMIDR,
		MaxDistanceKM:  toKM(p.PickupFeeMaxDistanceM),
		CeilingIDR:     p.PickupFeeCeilingIDR,
		// Versi policy ikut dibawa, sehingga biaya yang ditagih pada satu order
		// dapat ditelusuri ke versi konfigurasi yang berlaku saat itu.
		PolicyVersion: fmt.Sprintf("ride-pricing-v%d", p.Version),
	}
}

// RideWaitingContractPolicy menerjemahkan konfigurasi versi ini menjadi policy
// kontrak tunggu yang dipakai PurchaseRideWaitingContract.
//
// Hanya blok yang harganya lebih dari nol yang ikut ditawarkan. Blok dengan harga
// nol berarti admin belum mengaktifkannya, dan menawarkan blok gratis akan
// memberi penumpang janji yang tidak pernah disetujui siapa pun — sekaligus
// mengubah "belum diatur" menjadi "gratis" tanpa ada yang memutuskannya.
func (p RidePricingPolicy) RideWaitingContractPolicy() RideWaitingContractPolicy {
	prices := make([]RideWaitingContractPrice, 0, 3)
	for _, candidate := range []struct {
		minutes int
		price   int64
	}{
		{10, p.WaitingContractBlock10IDR},
		{20, p.WaitingContractBlock20IDR},
		{30, p.WaitingContractBlock30IDR},
	} {
		if candidate.price > 0 {
			prices = append(prices, RideWaitingContractPrice{
				BlockMinutes: candidate.minutes,
				PriceIDR:     candidate.price,
			})
		}
	}
	return RideWaitingContractPolicy{
		Prices:        prices,
		GraceSeconds:  p.WaitingContractGraceSeconds,
		PolicyVersion: fmt.Sprintf("ride-pricing-v%d", p.Version),
	}
}

// RidePromoBudget is the monthly platform promo ceiling and how much of it has
// been used. The database CHECK keeps used <= budget.
type RidePromoBudget struct {
	PeriodMonth   time.Time `db:"period_month" json:"period_month"`
	BudgetIDR     int64     `db:"budget_idr" json:"budget_idr"`
	UsedIDR       int64     `db:"used_idr" json:"used_idr"`
	ConfigVersion *int64    `db:"config_version" json:"config_version,omitempty"`
	UpdatedAt     time.Time `db:"updated_at" json:"updated_at"`
}

// Validate rejects a negative budget and a used amount above the budget.
func (b RidePromoBudget) Validate() error {
	if b.BudgetIDR < 0 {
		return fmt.Errorf("ride promo budget_idr must not be negative")
	}
	if b.UsedIDR < 0 {
		return fmt.Errorf("ride promo used_idr must not be negative")
	}
	if b.UsedIDR > b.BudgetIDR {
		return fmt.Errorf("ride promo used_idr must not exceed budget_idr")
	}
	return nil
}

// RidePricingRepository stores versioned ride pricing configuration. Reads
// return the version that applies at the requested time; writes always create
// a new version or a new time-bounded band so nothing already quoted moves.
type RidePricingRepository interface {
	CurrentPolicy(ctx context.Context) (*RidePricingPolicy, error)
	PublishPolicy(ctx context.Context, policy RidePricingPolicy, actorID *uuid.UUID, reason string) (*RidePricingPolicy, error)
	TariffBand(ctx context.Context, vehicleType, zoneCode string, at time.Time) (*RideTariffBand, error)
	UpsertTariffBand(ctx context.Context, band RideTariffBand, actorID *uuid.UUID, reason string) (*RideTariffBand, error)
	PromoBudget(ctx context.Context, month time.Time) (*RidePromoBudget, error)
	SetPromoBudget(ctx context.Context, month time.Time, budgetIDR int64, actorID *uuid.UUID, reason string) (*RidePromoBudget, error)
}
