package handler

import (
	"errors"
	"net/http"
	"strings"

	"tembus/order-service/internal/middleware"
	"tembus/order-service/internal/repository"
)

// RideReceiptHandler serves the itemised receipt for a settled ride (L6 /
// Perpres 27/2026 Pasal 11 ayat (2), Pasal 26 huruf c).
//
// The document is built from the settled snapshot, so what a rider and driver see
// is exactly what the ledger booked. Serving it from the pricing policy instead
// would produce a receipt that disagrees with the books the first time a tariff or
// commission changed after the ride.
type RideReceiptHandler struct {
	repo repository.RideReceiptRepository
}

// NewRideReceiptHandler builds the handler.
func NewRideReceiptHandler(repo repository.RideReceiptRepository) *RideReceiptHandler {
	return &RideReceiptHandler{repo: repo}
}

// GetRideReceipt returns the receipt for one ride order.
//
// A ride that has not settled answers 409 rather than 404: the order exists, and
// telling the caller "not found" would suggest they have the wrong id when the
// actual answer is "there is no agreed money to itemise yet".
func (h *RideReceiptHandler) GetRideReceipt(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		middleware.WriteError(w, http.StatusMethodNotAllowed, "ERR_METHOD_NOT_ALLOWED", "Method not allowed", middleware.GetCorrelationID(r.Context()))
		return
	}

	orderID := strings.TrimSpace(r.PathValue("id"))
	if orderID == "" {
		middleware.WriteError(w, http.StatusBadRequest, "ERR_BAD_REQUEST", "order id is required", middleware.GetCorrelationID(r.Context()))
		return
	}

	receipt, err := h.repo.RideReceipt(r.Context(), orderID)
	if err != nil {
		if errors.Is(err, repository.ErrRideReceiptNotSettled) {
			middleware.WriteError(w, http.StatusConflict, "ERR_RIDE_RECEIPT_NOT_SETTLED",
				"Receipt is not available until the ride settles", middleware.GetCorrelationID(r.Context()))
			return
		}
		middleware.WriteError(w, http.StatusInternalServerError, "ERR_INTERNAL", "Internal server error", middleware.GetCorrelationID(r.Context()))
		return
	}

	// Display() carries the application-fee share so the client does not compute a
	// percentage of its own and drift from the server's arithmetic.
	middleware.WriteSuccess(w, http.StatusOK, receipt.Display())
}
