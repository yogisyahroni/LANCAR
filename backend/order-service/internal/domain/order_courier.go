package domain

import (
	"time"
)

type CourierInfo struct {
	ID               string  `json:"id"`
	FullName         string  `json:"full_name"`
	ProfilePhotoURL  string  `json:"profile_photo_url"`
	Initial          string  `json:"initial"`
	VehicleType      string  `json:"vehicle_type"`
	VehiclePlate     string  `json:"vehicle_plate"`
	AvgPartnerRating float64 `json:"avg_partner_rating"`
}

// CourierTripSummary is one past ride reduced to what a fraud rule needs. It is
// deliberately not an Order: a rule that reads whole orders tends to start
// reading addresses and phone numbers it does not need, and a fraud check must
// not become a second copy of the customer record.
//
// All amounts are integer Rupiah and all distances are integer metres, matching
// the rest of the ride money path.
type CourierTripSummary struct {
	OrderID            string
	CustomerID         string
	CourierID          string
	DistanceMetres     int64
	HadPickupIncentive bool
	// BoardingPINLocked records that this trip's boarding PIN reached the attempt
	// ceiling (RH-011), i.e. the PIN was not simply mistyped once.
	BoardingPINLocked bool
	// RouteDeviationAlerted records that a route-deviation alert was raised for
	// this trip by the safety monitor.
	RouteDeviationAlerted bool
	OccurredAt            time.Time
}
