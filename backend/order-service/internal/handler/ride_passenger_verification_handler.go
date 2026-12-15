package handler

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"tembus/order-service/internal/middleware"
	"tembus/order-service/internal/service"
)

// F7: badge verifikasi penumpang untuk driver.
//
// Handler hanya butuh satu metode, jadi service dipegang lewat interface sempit
// dan bisa diganti double satu metode di test.

// passengerVerificationReader adalah potongan service yang dipakai handler.
type passengerVerificationReader interface {
	GetPassengerVerification(ctx context.Context, courierUserID, orderID string) (service.PassengerVerification, error)
}

// RidePassengerVerificationHandler melayani badge verifikasi penumpang.
type RidePassengerVerificationHandler struct {
	svc passengerVerificationReader
}

// NewRidePassengerVerificationHandler membangun handler.
func NewRidePassengerVerificationHandler(svc passengerVerificationReader) *RidePassengerVerificationHandler {
	return &RidePassengerVerificationHandler{svc: svc}
}

// Get menangani GET /api/v1/courier/orders/{id}/passenger-verification.
//
// Driver diambil dari sesi dan order dari path, jadi satu driver tidak bisa
// membaca badge penumpang pada perjalanan orang lain. Respons hanya berisi
// status dan label; tidak ada nama lengkap, NIK, atau tanggal lahir.
func (h *RidePassengerVerificationHandler) Get(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	correlationID := middleware.GetCorrelationID(ctx)

	if r.Method != http.MethodGet {
		middleware.WriteError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Method not allowed", correlationID)
		return
	}

	orderID := strings.TrimSpace(r.PathValue("id"))
	if orderID == "" {
		middleware.WriteError(w, http.StatusBadRequest, "INVALID_REQUEST", "Order ID is required", correlationID)
		return
	}

	userID := middleware.GetUserIDFromContext(ctx)
	if userID == "" {
		middleware.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required", correlationID)
		return
	}

	verification, err := h.svc.GetPassengerVerification(ctx, userID, orderID)
	if err != nil {
		writePassengerVerificationError(w, err, correlationID)
		return
	}

	middleware.WriteSuccess(w, http.StatusOK, map[string]string{
		"status": string(verification.Status),
		"badge":  verification.Badge,
	})
}

// writePassengerVerificationError memetakan sentinel service ke kode stabil.
// 403 berarti "bukan perjalananmu" dan 400 berarti "order ini bukan ride";
// keduanya lebih berguna bagi klien daripada 500 generik.
func writePassengerVerificationError(w http.ResponseWriter, err error, correlationID string) {
	switch {
	case errors.Is(err, service.ErrRidePassengerVerificationOrderNotFound):
		middleware.WriteError(w, http.StatusNotFound, "RIDE_ORDER_NOT_FOUND", "That ride was not found", correlationID)
	case errors.Is(err, service.ErrRidePassengerVerificationNotAssignedCourier):
		middleware.WriteError(w, http.StatusForbidden, "RIDE_PASSENGER_VERIFICATION_FORBIDDEN", "You are not the assigned courier for this ride", correlationID)
	case errors.Is(err, service.ErrRidePassengerVerificationNotRide):
		middleware.WriteError(w, http.StatusBadRequest, "RIDE_PASSENGER_VERIFICATION_NOT_A_RIDE", "That order is not a ride", correlationID)
	default:
		middleware.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to read the passenger verification", correlationID)
	}
}
