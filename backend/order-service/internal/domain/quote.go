package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
)

// QuoteInputFingerprint identifies the inputs that pricing is allowed to use.
// JSON encoding a typed request keeps the fingerprint deterministic while
// avoiding client-controlled totals or generated quote metadata.
func QuoteInputFingerprint(req PricingEstimateRequest) string {
	payload, _ := json.Marshal(req)
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:])
}

// QuoteSnapshotHash covers the server-produced quote snapshot. Generated
// identity and expiry are intentionally included so support can prove which
// exact quote was consumed by an order.
func QuoteSnapshotHash(quote PricingEstimateResponse) string {
	quote.SnapshotHash = ""
	payload, _ := json.Marshal(quote)
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:])
}

// FoodQuoteSnapshotHash applies the same immutable-snapshot rule to the
// food-specific quote response returned by the food quote endpoint.
func FoodQuoteSnapshotHash(quote FoodQuoteResponse) string {
	quote.SnapshotHash = ""
	payload, _ := json.Marshal(quote)
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:])
}

// RetiredDeliveryModels lists the relay delivery models the owner cancelled.
// Migration 20260526000002_retire_relay_models_p2p_only disabled their feature
// flags and made P2P the only active route model; the relay chain (2-kaki /
// 3-kaki handoff) was never implemented and will never be built. The names are
// kept here only so a stale client sending one of them is refused with a clear
// reason instead of being silently priced as an on-demand parcel.
//
// hub_and_spoke is deliberately NOT in this set: it is the route model of the
// 3PL aggregator services (tembus_aggregator, price_mode = quote), a live and
// separate vertical, not a relay leftover.
var RetiredDeliveryModels = map[string]bool{
	"two_legs":   true,
	"three_legs": true,
}

// IsRetiredDeliveryModel reports whether a client-supplied model names a
// retired relay model. Matching mirrors CanonicalServiceCategoryForModel so a
// value that would otherwise be accepted (case, surrounding spaces) is still
// recognised as retired.
func IsRetiredDeliveryModel(model string) bool {
	return RetiredDeliveryModels[strings.ToLower(strings.TrimSpace(model))]
}

// ValidateRequestedModels refuses a request that names a retired relay model.
//
// Before this guard existed the category resolver mapped two_legs/three_legs to
// package_on_demand, so a stale client asking for a retired model was priced
// and created as an ordinary on-demand parcel: the request succeeded and the
// customer silently received a different product than the one requested.
// docs/P2P_ONLY_COURIER_MODES.md already states such requests must fail fast;
// this is that failure. The error is a ModelUnavailableError so every existing
// handler maps it to the same 4xx path with a reason the client can display.
func ValidateRequestedModels(models []string) error {
	for _, model := range models {
		if IsRetiredDeliveryModel(model) {
			return &ModelUnavailableError{
				Model:     model,
				MessageID: "MODEL_RETIRED",
				UserMsg:   "Model pengiriman ini sudah tidak tersedia. Pilih layanan P2P.",
			}
		}
	}
	return nil
}

func CanonicalServiceCategoryForModel(model string) string {
	switch strings.ToLower(strings.TrimSpace(model)) {
	case "food", "food_delivery":
		return "food"
	case "tambal_ban", "tambalban", "tambal_ban_mobil", "tambal_ban_motor":
		return "tambal_ban"
	case "towing", "towing_mobil", "towing_motor":
		return "towing"
	case "aggregator", "tembus_aggregator", "jne", "jnt", "sicepat", "anteraja":
		return "aggregator"
	// two_legs/three_legs stay mapped for HISTORICAL rows only. New requests are
	// rejected earlier by IsRetiredDeliveryModel; removing the mapping here would
	// make existing rows report an unknown category.
	case "p2p", "two_legs", "three_legs", "hub_and_spoke", "model_p2p", "package_on_demand", "on_demand", "network",
		"tembus_reg", "tembus_instant", "tembus_same_day", "tembus_hemat", "tembus_priority", "tembus_mobil", "tembus_yes":
		return "package_on_demand"
	case "ride_hailing", "ride", "ride-hailing", "can_ride":
		return "ride_hailing"
	default:
		return "unknown"
	}
}

// FeatureFlagKeyForModel returns the gate flag that owns new orders for a
// model. Ride-hailing dispatch uses the catalog code `can_ride` while its gate
// and kill switch are registered under `ride_hailing`; without this mapping a
// ride order is rejected as MODEL_UNAVAILABLE even when the vertical is on.
func FeatureFlagKeyForModel(model string) string {
	if CanonicalServiceCategoryForModel(model) == string(CanonicalRideHailing) {
		return string(CanonicalRideHailing)
	}
	return strings.ToLower(strings.TrimSpace(model))
}

// ResolveCanonicalServiceCategory prefers an already canonical category and
// otherwise derives one from the delivery product code. An unrecognised pair
// returns "", which the orders table stores as NULL rather than failing the
// orders_canonical_service_category_check constraint.
func ResolveCanonicalServiceCategory(category, model string) CanonicalServiceCategory {
	raw := strings.ToLower(strings.TrimSpace(category))
	switch CanonicalServiceCategory(raw) {
	case CanonicalPackageOnDemand, CanonicalFood, CanonicalTambalBan, CanonicalAggregator, CanonicalTowing, CanonicalRideHailing:
		return CanonicalServiceCategory(raw)
	}
	if derived := CanonicalServiceCategoryForModel(model); derived != "unknown" {
		return CanonicalServiceCategory(derived)
	}
	return ""
}
