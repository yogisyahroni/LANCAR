package service

import (
	"context"
	"log"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
	"tembus/order-service/internal/domain"
)

// RH-016 lives here rather than in ride_dispatch_service.go: the gate plus its
// thresholds and helpers outgrew the file's line budget, and the budget exists
// so one file does not accumulate every responsibility on the offer path.

// rideFraudLookupLimit bounds the trip-history read per offer. The rule only
// needs enough recent trips to cross its own threshold, and this sits in the
// dispatch hot path, so a deeper history would cost latency without buying a
// better decision.
const rideFraudLookupLimit = 50

// rideFraudAssessment applies the RH-016 gate to one offer.
//
// A read failure is treated as ALLOW. Holding a subsidy because the history
// table is briefly unreachable would pay an honest driver nothing for an
// outage, and the sample-level case is already covered by the RH-007 integrity
// gate. The opposite error is bounded: a real farming pattern repeats, so it is
// caught on a later offer rather than never.
func (s *rideDispatchServiceImpl) rideFraudAssessment(
	ctx context.Context,
	order *domain.Order,
	driverID uuid.UUID,
	incentiveEligible bool,
	gpsViolated bool,
	now time.Time,
) domain.RideFraudAssessment {
	if order == nil {
		return domain.RideFraudAssessment{Action: domain.RideFraudActionAllow}
	}
	current := domain.RideTripObservation{
		OrderID:              order.ID,
		CustomerID:           order.CustomerID,
		DriverID:             driverID.String(),
		DistanceMetres:       rideDistanceMetres(order),
		HadPickupIncentive:   incentiveEligible,
		GPSIntegrityViolated: gpsViolated,
		OccurredAt:           now,
	}
	if s.orderRepo == nil {
		return domain.AssessRideIncentiveFraud(nil, current, now)
	}
	history, err := s.orderRepo.ListRecentTripsByCourier(
		ctx, driverID.String(), now.Add(-domain.RideFraudWindow), rideFraudLookupLimit)
	if err != nil {
		log.Printf("[RideDispatch] fraud history lookup failed driver=%s: %v", driverID, err)
		return domain.AssessRideIncentiveFraud(nil, current, now)
	}
	observations := make([]domain.RideTripObservation, 0, len(history))
	for _, trip := range history {
		observations = append(observations, domain.RideTripObservation{
			OrderID:               trip.OrderID,
			CustomerID:            trip.CustomerID,
			DriverID:              trip.CourierID,
			DistanceMetres:        trip.DistanceMetres,
			HadPickupIncentive:    trip.HadPickupIncentive,
			BoardingPINLocked:     trip.BoardingPINLocked,
			RouteDeviationAlerted: trip.RouteDeviationAlerted,
			OccurredAt:            trip.OccurredAt,
		})
	}
	return domain.AssessRideIncentiveFraud(observations, current, now)
}

// rideDistanceMetres converts the order's stored distance to integer metres,
// which is the unit the fraud rule thresholds are expressed in.
func rideDistanceMetres(order *domain.Order) int64 {
	if order == nil || order.DistanceKM <= 0 {
		return 0
	}
	return int64(math.Round(order.DistanceKM * 1000))
}

// rideFraudSignalNames flattens the RH-016 signals for the metric label set.
// Returned as plain strings so the telemetry package does not have to import
// the domain, and deduplicated because a label repeated twice in one hold would
// be counted twice.
func rideFraudSignalNames(signals []domain.RideFraudSignal) []string {
	if len(signals) == 0 {
		return nil
	}
	names := make([]string, 0, len(signals))
	seen := make(map[string]struct{}, len(signals))
	for _, signal := range signals {
		name := strings.TrimSpace(string(signal))
		if name == "" {
			continue
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		names = append(names, name)
	}
	return names
}
