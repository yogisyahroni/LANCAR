package service

import (
	"context"
	"strings"
	"tembus/order-service/internal/domain"
)

func isFoodDispatchOrder(order *domain.Order) bool {
	if order == nil {
		return false
	}
	if strings.EqualFold(order.Model, "food_delivery") || strings.EqualFold(order.ServiceCode, "food_delivery") {
		return true
	}
	category := domain.CanonicalServiceCategoryFor(order)
	return category != nil && *category == domain.CanonicalFood
}

func serviceProductVehicleTypes(product *domain.DeliveryServiceProduct) []string {
	if product == nil {
		return nil
	}
	return product.VehicleTypes
}

func dispatchVehicleFit(vehicleType string, product *domain.DeliveryServiceProduct) float64 {
	if product == nil || len(product.VehicleTypes) == 0 {
		return 1
	}
	vehicleType = strings.ToLower(strings.TrimSpace(vehicleType))
	if vehicleType == "" {
		return 0
	}
	for _, required := range product.VehicleTypes {
		if vehicleTypeMatches(strings.TrimSpace(required), vehicleType) {
			return 1
		}
	}
	return 0
}

func vehicleTypeMatches(required, actual string) bool {
	required = strings.ToLower(strings.TrimSpace(required))
	actual = strings.ToLower(strings.TrimSpace(actual))
	if required == actual {
		return true
	}
	// Legacy courier profiles use motorcycle variants while newer service
	// products use the marketplace capability family name.
	if required == "motor" && (actual == "bebek" || actual == "matic" || actual == "sport" || actual == "motorcycle") {
		return true
	}
	if required == "mobil" && (actual == "car" || actual == "mobil") {
		return true
	}
	return false
}

func dispatchActiveWorkload(ctx context.Context, repo domain.AvailabilityRepository, courierID string) float64 {
	if repo == nil {
		return 0
	}
	state, err := repo.GetAvailabilityState(ctx, courierID)
	if err != nil || state == nil || state.CurrentState == domain.AvailabilityStateIdle {
		return 0
	}
	return 1
}
