package domain

import (
	"errors"
	"strings"
	"time"
)

// PARITY-2026-008 — ketersediaan vertical per market.
//
// Pola ini menyalin kill switch batching (delivery_batch.go): operator bisa
// mematikan satu vertical secara global, per vertical, atau per market tanpa
// deploy ulang. Nilai mentah dibaca dari system_configs lewat GetStringConfig.

const (
	VerticalConfigKeyEnabled           = "vertical_availability_enabled"
	VerticalConfigKeyDisabledVerticals = "vertical_availability_disabled_verticals"
	VerticalConfigKeyDisabledMarkets   = "vertical_availability_disabled_markets"
)

// ErrVerticalDisabled dikembalikan saat vertical dimatikan untuk market order.
var ErrVerticalDisabled = errors.New("VERTICAL_DISABLED")

// VerticalAvailabilityPolicy adalah hasil pembacaan konfigurasi ketersediaan.
type VerticalAvailabilityPolicy struct {
	Enabled           bool
	DisabledVerticals map[string]bool
	DisabledMarkets   map[string]bool
}

// ParseVerticalAvailabilityPolicy menormalkan nilai konfigurasi. enabledRaw
// kosong berarti aktif; "false", "0", "off", "no", "disabled" mematikan semua
// vertical non-default.
func ParseVerticalAvailabilityPolicy(enabledRaw, verticalsRaw, marketsRaw string) VerticalAvailabilityPolicy {
	policy := VerticalAvailabilityPolicy{
		Enabled:           true,
		DisabledVerticals: parseConfigSet(verticalsRaw),
		DisabledMarkets:   parseConfigSet(marketsRaw),
	}
	switch strings.ToLower(strings.TrimSpace(enabledRaw)) {
	case "false", "0", "off", "no", "disabled":
		policy.Enabled = false
	}
	return policy
}

// NormalizeVertical memetakan vertical kosong/asing ke food supaya merchant
// lama yang belum punya kolom vertical tetap memakai pipeline food.
func NormalizeVertical(vertical string) string {
	if strings.EqualFold(strings.TrimSpace(vertical), VerticalGrocery) {
		return VerticalGrocery
	}
	return VerticalFood
}

// Allows: vertical yang tidak disebut daftar disable tetap boleh dipesan pada
// market tersebut. Vertical food selalu boleh supaya kill switch ini tidak
// pernah mematikan pipeline food yang sudah berjalan.
func (p VerticalAvailabilityPolicy) Allows(vertical, marketKey string) bool {
	if !p.Enabled {
		return strings.EqualFold(strings.TrimSpace(vertical), VerticalFood)
	}
	normalized := strings.ToLower(strings.TrimSpace(vertical))
	if normalized == VerticalFood {
		return true
	}
	if p.DisabledVerticals[normalized] {
		return false
	}
	return !p.DisabledMarkets[strings.ToLower(strings.TrimSpace(marketKey))]
}

// Aturan fulfillment grocery.

// GroceryMaxOrderWeightGrams membatasi total berat satu order grocery (30 kg).
const GroceryMaxOrderWeightGrams = 30000

var (
	ErrGroceryTemperatureInvalid  = errors.New("GROCERY_TEMPERATURE_INVALID")
	ErrGroceryExpiryInvalid       = errors.New("GROCERY_EXPIRY_INVALID")
	ErrGroceryWeightInvalid       = errors.New("GROCERY_WEIGHT_INVALID")
	ErrGrocerySubstituteUndecided = errors.New("GROCERY_SUBSTITUTE_UNDECIDED")
)

// ValidateGroceryItem menegakkan aturan fulfillment per item grocery:
// temperature class valid, expiry tidak lewat (dan wajib untuk chilled/frozen),
// berat > 0, serta preferensi substitusi diputuskan customer.
func ValidateGroceryItem(item FoodMenuItemInfo, allowSubstitute *bool, now time.Time) error {
	switch strings.ToLower(strings.TrimSpace(item.TemperatureClass)) {
	case TemperatureAmbient:
	case TemperatureChilled, TemperatureFrozen:
		if item.ExpiresAt == nil {
			return ErrGroceryExpiryInvalid
		}
	default:
		return ErrGroceryTemperatureInvalid
	}
	if item.ExpiresAt != nil && !item.ExpiresAt.After(now) {
		return ErrGroceryExpiryInvalid
	}
	if item.WeightGrams == nil || *item.WeightGrams <= 0 {
		return ErrGroceryWeightInvalid
	}
	if allowSubstitute == nil {
		return ErrGrocerySubstituteUndecided
	}
	return nil
}

// GroceryLineWeightGrams mengalikan berat item dengan quantity tanpa overflow
// (quantity dibatasi validator request maksimal 99).
func GroceryLineWeightGrams(item FoodMenuItemInfo, quantity int) int {
	if item.WeightGrams == nil || quantity <= 0 {
		return 0
	}
	return *item.WeightGrams * quantity
}
