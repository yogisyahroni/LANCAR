package handler

import (
	"encoding/json"
	"errors"
	"net/http"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/middleware"
	"tembus/order-service/internal/service"
)

// RH-017 (paket 10) scope item 4: the customer-facing lost-item endpoint.
//
// The handler does three things and nothing more: it parses a bounded body, it
// takes the caller from the authenticated context rather than the payload, and
// it maps the service's sentinel errors onto stable HTTP codes. Every rule about
// who may file and which rides qualify lives in the service so it can be tested
// without HTTP.
type RideLostItemHandler struct {
	svc *service.RideLostItemService
}

func NewRideLostItemHandler(svc *service.RideLostItemService) *RideLostItemHandler {
	return &RideLostItemHandler{svc: svc}
}

// reportLostItemRequest is the accepted body. OrderID and OpenedBy are
// deliberately absent: the order comes from the path and the reporter from the
// session, so a client cannot file against another user's trip.
type reportLostItemRequest struct {
	Description  string   `json:"description"`
	EvidenceURLs []string `json:"evidence_urls"`
}

// Report handles POST /api/v1/ride/orders/{id}/lost-item.
func (h *RideLostItemHandler) Report(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	correlationID := middleware.GetCorrelationID(ctx)

	if r.Method != http.MethodPost {
		middleware.WriteError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Method not allowed", correlationID)
		return
	}

	orderID := r.PathValue("id")
	if orderID == "" {
		middleware.WriteError(w, http.StatusBadRequest, "INVALID_REQUEST", "Order ID is required", correlationID)
		return
	}

	userID := middleware.GetUserIDFromContext(ctx)
	if userID == "" {
		middleware.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required", correlationID)
		return
	}

	var req reportLostItemRequest
	// 8 KiB matches the chat report surface: a description plus a handful of
	// URLs, and nothing that could be used to post a document.
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8*1024)).Decode(&req) != nil {
		middleware.WriteError(w, http.StatusBadRequest, "INVALID_REQUEST", "Invalid lost item body", correlationID)
		return
	}

	id, err := h.svc.ReportLostItem(ctx, orderID, userID, domain.RideLostItemReport{
		Description:  req.Description,
		EvidenceURLs: req.EvidenceURLs,
	})
	if err != nil {
		writeLostItemError(w, err, correlationID)
		return
	}

	middleware.WriteSuccess(w, http.StatusCreated, map[string]string{
		"status":     "received",
		"dispute_id": id,
	})
}

// writeLostItemError maps the service's sentinels onto stable codes. The
// distinction matters to the client: 403 means "not your trip", 409 means "the
// ride has not finished yet, try after it ends", and both are actionable in a
// way a generic 500 is not.
func writeLostItemError(w http.ResponseWriter, err error, correlationID string) {
	switch {
	case errors.Is(err, service.ErrRideLostItemOrderNotFound):
		middleware.WriteError(w, http.StatusNotFound, "RIDE_ORDER_NOT_FOUND", "That ride was not found", correlationID)
	case errors.Is(err, service.ErrRideLostItemNotOwner):
		middleware.WriteError(w, http.StatusForbidden, "RIDE_LOST_ITEM_FORBIDDEN", "This ride does not belong to you", correlationID)
	case errors.Is(err, service.ErrRideLostItemRideNotFinished):
		middleware.WriteError(w, http.StatusConflict, "RIDE_LOST_ITEM_RIDE_NOT_FINISHED", "You can report a lost item once the ride has ended", correlationID)
	case errors.Is(err, domain.ErrRideLostItemDescriptionRequired):
		middleware.WriteError(w, http.StatusBadRequest, "RIDE_LOST_ITEM_DESCRIPTION_REQUIRED", "A description of the item is required", correlationID)
	case errors.Is(err, domain.ErrRideLostItemDescriptionTooLong):
		middleware.WriteError(w, http.StatusBadRequest, "RIDE_LOST_ITEM_DESCRIPTION_TOO_LONG", "That description is too long", correlationID)
	case errors.Is(err, domain.ErrRideLostItemInvalidInput):
		middleware.WriteError(w, http.StatusBadRequest, "RIDE_LOST_ITEM_INVALID", "That report could not be accepted", correlationID)
	default:
		middleware.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to file the lost item report", correlationID)
	}
}
