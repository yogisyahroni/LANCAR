package handler

import (
	"net/http"
	"time"

	"tembus/order-service/internal/middleware"
	"tembus/order-service/internal/repository"
)

// RideLedgerSeparationHandler serves the Pasal 13 accounting separation (L4) as an
// exportable monthly report.
//
// It is an admin surface, not a customer or driver one: the document exists to be
// handed to a ministry, and it aggregates revenue across every vertical.
type RideLedgerSeparationHandler struct {
	repo repository.RideLedgerSeparationRepository
}

// NewRideLedgerSeparationHandler builds the handler.
func NewRideLedgerSeparationHandler(repo repository.RideLedgerSeparationRepository) *RideLedgerSeparationHandler {
	return &RideLedgerSeparationHandler{repo: repo}
}

// GetSeparationReport returns the separation for a calendar month.
//
// The period is a month rather than an arbitrary range because Pasal 13 reporting is
// periodic and a stable month boundary keeps two exports comparable. `month` accepts
// YYYY-MM; a missing value means the current month.
func (h *RideLedgerSeparationHandler) GetSeparationReport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		middleware.WriteError(w, http.StatusMethodNotAllowed, "ERR_METHOD_NOT_ALLOWED", "Method not allowed", middleware.GetCorrelationID(r.Context()))
		return
	}

	now := time.Now()
	month := r.URL.Query().Get("month")
	start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	if month != "" {
		parsed, err := time.Parse("2006-01", month)
		if err != nil {
			middleware.WriteError(w, http.StatusBadRequest, "ERR_BAD_REQUEST",
				"month must be YYYY-MM", middleware.GetCorrelationID(r.Context()))
			return
		}
		start = parsed
	}
	end := start.AddDate(0, 1, 0)

	report, err := h.repo.SeparationReport(r.Context(), start, end)
	if err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "ERR_INTERNAL", "Internal server error", middleware.GetCorrelationID(r.Context()))
		return
	}
	middleware.WriteSuccess(w, http.StatusOK, report)
}
