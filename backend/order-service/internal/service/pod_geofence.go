package service

import (
	"context"
	"log"

	"tembus/order-service/internal/domain"
)

// ePOD geofence policy helpers.
//
// Pickup and delivery scans assert "I am physically at this parcel's location".
// Until this check existed, ScanPackage accepted those scans from any
// coordinates: the courier could mark delivered from home, and the proof stored
// with the order therefore proved nothing about where the handover happened.
// That is exactly the evidence a "paket tidak sampai" dispute turns on, so the
// missing check was a correctness gap in a money-adjacent flow, not a nicety.
//
// The distance comparison itself lives in ScanPackage (order_consolidation.go)
// because that is the path being guarded; these helpers resolve the target point,
// the radius, and the enforcement mode.
const (
	// podGeofenceRadiusConfigKey is the operator-facing override. It wins over
	// the per-product column because the operator reacting to field data during
	// an incident must be able to widen or tighten the fence without a catalog
	// migration.
	podGeofenceRadiusConfigKey = "proof_geofence_radius_m"

	// podGeofenceFallbackRadiusM applies only when neither the config row nor the
	// product column carries a value. 100 m sits inside the 50-150 m band used by
	// ePOD products (Shipsy, ePOD verification) and is deliberately generous
	// because the first rollout runs in warn mode.
	podGeofenceFallbackRadiusM = 100

	// podGeofenceModeConfigKey turns enforcement on or off without a deploy.
	podGeofenceModeConfigKey = "proof_geofence_mode"

	podGeofenceModeWarn    = "warn"
	podGeofenceModeEnforce = "enforce"
	podGeofenceModeOff     = "off"
)

// podGeofenceScans limits the check to the scans that claim presence at the
// parcel's pickup or dropoff point. Hub scans (inbound_origin, outbound_origin,
// inbound_destination, outbound_destination, out_for_delivery) are excluded:
// their coordinates describe a warehouse or a route, so measuring them against
// the customer address would reject legitimate operations.
var podGeofenceScans = map[string]bool{
	"pickup":    true,
	"delivered": true,
}

// podGeofenceTarget returns the coordinates a scan type must be near.
func podGeofenceTarget(order *domain.Order, scanType string) (lat, lng float64, label string, ok bool) {
	if order == nil {
		return 0, 0, "", false
	}
	switch scanType {
	case "pickup":
		return order.PickupLat, order.PickupLng, "pickup", true
	case "delivered":
		return order.DropoffLat, order.DropoffLng, "dropoff", true
	default:
		return 0, 0, "", false
	}
}

// podGeofenceMode resolves how a violation is handled. An unset or unreadable
// value falls back to warn: enforcing by default before the real GPS accuracy
// distribution is known would reject legitimate couriers in dense areas
// (buildings, basement parking) and stall live orders.
func (s *orderServiceImpl) podGeofenceMode(ctx context.Context) string {
	if s.configRepo == nil {
		return podGeofenceModeWarn
	}
	raw := s.configRepo.GetStringConfig(ctx, podGeofenceModeConfigKey, podGeofenceModeWarn)
	switch raw {
	case podGeofenceModeEnforce, podGeofenceModeOff, podGeofenceModeWarn:
		return raw
	default:
		// A typo must neither silently disable verification nor silently start
		// rejecting couriers.
		return podGeofenceModeWarn
	}
}

// podGeofenceRadius resolves the fence in metres using the agreed precedence:
//
//  1. system_configs `proof_geofence_radius_m`          — operator override
//  2. delivery_service_products.proof_geofence_radius_m — per-product default
//  3. podGeofenceFallbackRadiusM                        — neither is set
//
// A failed product lookup is not fatal: an order whose product row is disabled
// still needs its proof recorded, so the reader falls through to the fallback
// instead of blocking the scan on a catalog read.
func (s *orderServiceImpl) podGeofenceRadius(ctx context.Context, order *domain.Order) int {
	if s.configRepo != nil {
		if v := s.configRepo.GetIntConfig(ctx, podGeofenceRadiusConfigKey, 0); v > 0 {
			return v
		}
	}

	if s.pricingRepo != nil && order != nil {
		code := order.ServiceCode
		if code == "" {
			code = order.Model
		}
		if code != "" {
			if product, err := s.pricingRepo.GetDeliveryServiceByCode(ctx, code); err == nil &&
				product != nil && product.ProofGeofenceRadiusM != nil && *product.ProofGeofenceRadiusM > 0 {
				return *product.ProofGeofenceRadiusM
			}
		}
	}

	return podGeofenceFallbackRadiusM
}

// logPodGeofenceViolation records a violation that was allowed through in warn
// mode, so the gap is visible in logs before it is enforced.
func logPodGeofenceViolation(order *domain.Order, scan *domain.PackageScan, detail string) {
	orderID, scanType := "", ""
	if order != nil {
		orderID = order.ID
	}
	if scan != nil {
		scanType = scan.ScanType
	}
	log.Printf("[POD-GEOFENCE] pelanggaran (mode=warn): order=%s scan=%s %s", orderID, scanType, detail)
}
