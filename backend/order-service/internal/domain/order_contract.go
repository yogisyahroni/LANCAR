package domain

import "strings"

// CanonicalServiceCategory is intentionally separate from the legacy delivery
// product categories. It is the stable category used by every order surface.
type CanonicalServiceCategory string

const (
	CanonicalPackageOnDemand CanonicalServiceCategory = "package_on_demand"
	CanonicalFood            CanonicalServiceCategory = "food"
	CanonicalGrocery         CanonicalServiceCategory = "grocery"
	CanonicalTambalBan       CanonicalServiceCategory = "tambal_ban"
	CanonicalAggregator      CanonicalServiceCategory = "aggregator"
	CanonicalTowing          CanonicalServiceCategory = "towing"
	CanonicalDineIn          CanonicalServiceCategory = "dine_in"
	CanonicalRideHailing     CanonicalServiceCategory = "ride_hailing"
)

// VerticalFood and VerticalGrocery are the merchant catalog verticals that
// share the food ordering pipeline. Empty means food for legacy rows.
const (
	VerticalFood    = "food"
	VerticalGrocery = "grocery"
)

const CurrentOrderContractVersion = "2026-09-01"

type OrderActorOwnership struct {
	CustomerID string  `json:"customer_id,omitempty"`
	MerchantID *string `json:"merchant_id,omitempty"`
	CourierID  *string `json:"courier_id,omitempty"`
}

type ParcelFacts struct {
	Category        string  `json:"category,omitempty"`
	ItemDescription string  `json:"item_description,omitempty"`
	ItemImageURL    string  `json:"item_image_url,omitempty"`
	LengthCM        float64 `json:"length_cm,omitempty"`
	WidthCM         float64 `json:"width_cm,omitempty"`
	HeightCM        float64 `json:"height_cm,omitempty"`
	WeightKG        float64 `json:"weight_kg,omitempty"`
}

type FoodFacts struct {
	MerchantID      *string `json:"merchant_id,omitempty"`
	MerchantName    *string `json:"merchant_name,omitempty"`
	PrepTimeMinutes *int    `json:"prep_time_minutes,omitempty"`
	Contactless     bool    `json:"contactless"`
	Vertical        string  `json:"vertical,omitempty"`
}

type RoadsideFacts struct {
	ServiceSubType string         `json:"service_sub_type,omitempty"`
	VehicleFacts   map[string]any `json:"vehicle_facts,omitempty"`
}

type AggregatorFacts struct {
	Provider    string `json:"provider,omitempty"`
	ServiceType string `json:"service_type,omitempty"`
	TariffIDR   int64  `json:"tariff_idr,omitempty"`
	NetCostIDR  int64  `json:"net_cost_idr,omitempty"`
	AWB         string `json:"awb_number,omitempty"`
}

type TowingFacts struct {
	ServiceSubType string         `json:"service_sub_type,omitempty"`
	VehicleFacts   map[string]any `json:"vehicle_facts,omitempty"`
}

// DineInFacts links a dine-in order to its table reservation. Slot times are
// RFC3339 strings so the metadata stays a plain JSON contract.
type DineInFacts struct {
	ReservationID string `json:"reservation_id,omitempty"`
	TableID       string `json:"table_id,omitempty"`
	TableCode     string `json:"table_code,omitempty"`
	PartySize     int    `json:"party_size,omitempty"`
	SlotStart     string `json:"slot_start,omitempty"`
	SlotEnd       string `json:"slot_end,omitempty"`
}

type OrderServiceMetadata struct {
	Parcel     *ParcelFacts     `json:"parcel,omitempty"`
	Food       *FoodFacts       `json:"food,omitempty"`
	Roadside   *RoadsideFacts   `json:"roadside,omitempty"`
	Aggregator *AggregatorFacts `json:"aggregator,omitempty"`
	Towing     *TowingFacts     `json:"towing,omitempty"`
	DineIn     *DineInFacts     `json:"dine_in,omitempty"`
	// Ride sebelumnya TIDAK ADA, sehingga order ride menerima metadata kosong dan
	// kebutuhan khusus penumpang tidak punya tempat yang sah untuk disimpan.
	Ride *RideFacts `json:"ride,omitempty"`
}

// RideFacts adalah fakta perjalanan ride yang perlu terbaca setelah order dibuat.
//
// AccessibilityNeeds disimpan sebagai kode katalog tertutup (lihat
// ride_accessibility.go), bukan teks bebas: permintaan yang tidak bisa dicocokkan
// dengan kemampuan kendaraan mana pun berarti penumpang menunggu tanpa batas.
type RideFacts struct {
	AccessibilityNeeds []string `json:"accessibility_needs,omitempty"`
}

// CanonicalServiceCategoryFor returns nil for a genuinely unknown legacy
// record. Callers can render that record degraded-safe without inventing a
// service identity.
func CanonicalServiceCategoryFor(o *Order) *CanonicalServiceCategory {
	if o == nil {
		return nil
	}
	rawCategory := strings.ToLower(strings.TrimSpace(string(o.ServiceCategory)))
	switch rawCategory {
	case string(CanonicalPackageOnDemand), "on_demand", "network":
		category := CanonicalPackageOnDemand
		return &category
	case string(CanonicalFood), "food_delivery":
		category := CanonicalFood
		return &category
	case string(CanonicalGrocery), "grocery_delivery":
		category := CanonicalGrocery
		return &category
	case string(CanonicalTambalBan):
		category := CanonicalTambalBan
		return &category
	case string(CanonicalAggregator):
		category := CanonicalAggregator
		return &category
	case string(CanonicalTowing):
		category := CanonicalTowing
		return &category
	case string(CanonicalDineIn), "dine-in", "dinein":
		category := CanonicalDineIn
		return &category
	case string(CanonicalRideHailing), "ride", "ride-hailing", "ridehailing":
		category := CanonicalRideHailing
		return &category
	}

	subtype := strings.ToLower(strings.TrimSpace(o.ServiceSubType))
	switch {
	case subtype == "food_delivery":
		category := CanonicalFood
		return &category
	case subtype == string(CanonicalDineIn):
		category := CanonicalDineIn
		return &category
	case strings.HasPrefix(subtype, "ride_hailing"):
		category := CanonicalRideHailing
		return &category
	case strings.HasPrefix(subtype, "grocery"):
		category := CanonicalGrocery
		return &category
	case strings.HasPrefix(subtype, "tambal_ban"):
		category := CanonicalTambalBan
		return &category
	case strings.HasPrefix(subtype, "towing"):
		category := CanonicalTowing
		return &category
	case strings.TrimSpace(o.LogisticsProvider) != "" || strings.EqualFold(o.Model, "aggregator"):
		category := CanonicalAggregator
		return &category
	case strings.Contains(strings.ToLower(o.Model), "p2p") ||
		strings.EqualFold(o.Model, "two_legs") ||
		strings.EqualFold(o.Model, "three_legs") ||
		strings.EqualFold(o.Model, "hub_and_spoke"):
		category := CanonicalPackageOnDemand
		return &category
	default:
		return nil
	}
}

func BuildOrderServiceMetadata(o *Order) OrderServiceMetadata {
	metadata := OrderServiceMetadata{}
	category := CanonicalServiceCategoryFor(o)
	if category == nil {
		return metadata
	}

	switch *category {
	case CanonicalPackageOnDemand:
		metadata.Parcel = &ParcelFacts{
			Category:        o.ItemCategory,
			ItemDescription: o.ItemDescription,
			ItemImageURL:    o.ItemImageURL,
			LengthCM:        o.Length,
			WidthCM:         o.Width,
			HeightCM:        o.Height,
			WeightKG:        o.Weight,
		}
	case CanonicalFood:
		metadata.Food = &FoodFacts{
			MerchantID:      o.MerchantID,
			MerchantName:    o.MerchantName,
			PrepTimeMinutes: o.PrepTimeMinutes,
			Contactless:     o.Contactless,
		}
	case CanonicalGrocery:
		metadata.Food = &FoodFacts{
			MerchantID:      o.MerchantID,
			MerchantName:    o.MerchantName,
			PrepTimeMinutes: o.PrepTimeMinutes,
			Contactless:     o.Contactless,
			Vertical:        VerticalGrocery,
		}
	case CanonicalTambalBan:
		metadata.Roadside = &RoadsideFacts{
			ServiceSubType: o.ServiceSubType,
			VehicleFacts:   tambalBanVehicleFacts(o.TambalBanReport),
		}
	case CanonicalAggregator:
		metadata.Aggregator = &AggregatorFacts{
			Provider:    o.LogisticsProvider,
			ServiceType: o.LogisticsServiceType,
			TariffIDR:   o.LogisticsTariffIDR,
			NetCostIDR:  o.LogisticsNetCostIDR,
			AWB:         o.AWB,
		}
	case CanonicalTowing:
		metadata.Towing = &TowingFacts{
			ServiceSubType: o.ServiceSubType,
			VehicleFacts:   towingVehicleFacts(o.TowingReport),
		}
	case CanonicalDineIn:
		metadata.DineIn = &DineInFacts{}
	case CanonicalRideHailing:
		// Blok ride selalu dibuat untuk order ride, bahkan tanpa kebutuhan khusus,
		// supaya "tidak butuh apa-apa" bisa dibedakan dari "vertikal lain".
		metadata.Ride = &RideFacts{
			AccessibilityNeeds: o.RideAccessibilityNeeds,
		}
	}
	return metadata
}

func tambalBanVehicleFacts(report *TambalBanReport) map[string]any {
	if report == nil {
		return nil
	}
	facts := map[string]any{}
	if report.TireConditionBefore != nil && *report.TireConditionBefore != "" {
		facts["tire_condition_before"] = *report.TireConditionBefore
	}
	if report.TireConditionAfter != nil && *report.TireConditionAfter != "" {
		facts["tire_condition_after"] = *report.TireConditionAfter
	}
	if report.ServiceDurationMins != nil {
		facts["service_duration_minutes"] = *report.ServiceDurationMins
	}
	if len(report.MaterialsUsedItems) > 0 {
		facts["materials_used_items"] = report.MaterialsUsedItems
	}
	if len(facts) == 0 {
		return nil
	}
	return facts
}

func towingVehicleFacts(report *TowingReport) map[string]any {
	if report == nil {
		return nil
	}
	facts := map[string]any{}
	if report.VehicleID != "" {
		facts["vehicle_id"] = report.VehicleID
	}
	if report.VehicleConditionBefore != nil && *report.VehicleConditionBefore != "" {
		facts["vehicle_condition_before"] = *report.VehicleConditionBefore
	}
	if report.OdometerReading != nil {
		facts["odometer_reading"] = *report.OdometerReading
	}
	if report.OdometerAfter != nil {
		facts["odometer_after"] = *report.OdometerAfter
	}
	if report.DamageReport != nil {
		facts["damage_report"] = report.DamageReport
	}
	if len(facts) == 0 {
		return nil
	}
	return facts
}

func (o *Order) ApplyCanonicalOrderContract() {
	if o == nil {
		return
	}
	o.ApplyMoneyContract()
	if o.ContractVersion == "" {
		o.ContractVersion = CurrentOrderContractVersion
	}
	if o.StateVersion < 1 {
		o.StateVersion = 1
	}
	category := CanonicalServiceCategoryFor(o)
	if category != nil {
		o.ServiceCategory = *category
	}
	// L14: `RideAccessibilityNeeds` bertanda `db:"-"` — tidak pernah datang dari
	// kolom, melainkan dari `service_metadata.ride.accessibility_needs` yang
	// ditulis saat order dibuat. Tanpa hidrasi di sini, order ride yang dimuat
	// dari database kehilangan kebutuhan penumpangnya, sehingga penyaringan
	// kendaraan di jalur dispatch selalu melihat daftar kosong dan terlihat
	// benar sekaligus tidak pernah menyaring.
	//
	// Vertikal non-ride dikosongkan: kebutuhan aksesibilitas bukan data yang
	// berlaku untuk order makanan atau paket, dan membiarkannya berarti
	// menyimpan klaim yang tidak bisa dipakai siapa pun.
	if category != nil && *category == CanonicalRideHailing {
		if o.ServiceMetadata.Ride != nil {
			needs := make([]string, len(o.ServiceMetadata.Ride.AccessibilityNeeds))
			copy(needs, o.ServiceMetadata.Ride.AccessibilityNeeds)
			o.RideAccessibilityNeeds = needs
		}
	} else {
		o.RideAccessibilityNeeds = nil
	}
	o.ActorOwnership = OrderActorOwnership{
		CustomerID: o.CustomerID,
		MerchantID: o.MerchantID,
		CourierID:  o.CourierID,
	}
	if o.ServiceMetadata.Parcel == nil && o.ServiceMetadata.Food == nil &&
		o.ServiceMetadata.Roadside == nil && o.ServiceMetadata.Aggregator == nil &&
		o.ServiceMetadata.Towing == nil && o.ServiceMetadata.DineIn == nil {
		o.ServiceMetadata = BuildOrderServiceMetadata(o)
	}
}
