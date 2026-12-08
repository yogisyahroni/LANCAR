package domain

import (
	"fmt"
	"strings"
)

// RH-022/023 (paket 06): the customer ride class selector must show only the
// service classes that are actually quotable for the pickup zone. The rules
// table (ride_service_class_rules) defines which classes exist and are active;
// the regulated tariff band table decides whether a vehicle class can be
// priced in a given zone. This pure evaluation keeps that decision testable
// without a database.

// RideServiceClassOption is one selectable ride class as surfaced to the
// customer app by GET /api/v1/ride/service-classes.
type RideServiceClassOption struct {
	ServiceClass     string `json:"service_class"`
	VehicleType      string `json:"vehicle_type"`
	PositionPct      int    `json:"position_pct"`
	AvailableForZone bool   `json:"available_for_zone"`
	UnavailableWhy   string `json:"unavailable_reason,omitempty"`
}

// EvaluateRideServiceClassOptions maps active service-class rules onto zone
// availability. rules must already be filtered to the active version by the
// repository; inactive rules are skipped defensively. zoneBands maps
// vehicle_type -> tariff band (nil = no band for that type in the pickup
// zone). allowFixture mirrors the pricing service's environment gate: when the
// environment allows fixture tariffs, a fixture band is as quotable as a
// verified one.
func EvaluateRideServiceClassOptions(
	rules []RideServiceClassRule,
	zoneBands map[string]*RideTariffBand,
	allowFixture bool,
) ([]RideServiceClassOption, error) {
	options := make([]RideServiceClassOption, 0, len(rules))
	seen := map[string]bool{}
	for _, rule := range rules {
		if !rule.Active {
			continue
		}
		code := strings.ToUpper(strings.TrimSpace(rule.ServiceClass))
		if code == "" {
			return nil, fmt.Errorf("ride service class rule has an empty service_class")
		}
		if seen[code] {
			return nil, fmt.Errorf("ride service class rule %q appears twice in the active version", code)
		}
		seen[code] = true
		option := RideServiceClassOption{
			ServiceClass:     code,
			VehicleType:      strings.ToUpper(strings.TrimSpace(rule.VehicleType)),
			PositionPct:      rule.PositionPct,
			AvailableForZone: false,
		}
		band := zoneBands[option.VehicleType]
		switch {
		case band == nil:
			option.UnavailableWhy = "tariff_band_missing_for_zone"
		case band.Usable(allowFixture) != nil:
			option.UnavailableWhy = "tariff_band_not_effective"
		default:
			option.AvailableForZone = true
		}
		options = append(options, option)
	}
	return options, nil
}
