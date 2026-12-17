package handler

import (
	"net/http"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/middleware"
)

// RideDisclosureHandler exposes the driver-facing explanation of automated
// decisions (L11 / Perpres 27/2026 Pasal 4(2) huruf j).
//
// Deliberately dumb: no repository, no config, no clock. The catalog is a pure
// function of the domain rule, so the HTTP layer cannot disagree with the reason
// codes the rest of the platform enforces. If this handler ever needs to look
// something up, that is a sign the explanation has become a decision, and the
// decision belongs in the domain.
type RideDisclosureHandler struct{}

func NewRideDisclosureHandler() *RideDisclosureHandler {
	return &RideDisclosureHandler{}
}

// ListExplanations handles GET /api/v1/ride/driver/algorithm-explanations.
//
// Behind auth because it is a driver-facing surface and because an unauthenticated
// catalog is a free map of the platform's enforcement rules to anyone probing the
// API. The content is not secret — it is a legal obligation to the driver — but
// there is no reason to serve it to strangers.
func (h *RideDisclosureHandler) ListExplanations(w http.ResponseWriter, r *http.Request) {
	correlationID := middleware.GetCorrelationID(r.Context())

	if r.Method != http.MethodGet {
		middleware.WriteError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Method not allowed", correlationID)
		return
	}

	// The driver's identity is not used to filter the catalog: every driver is
	// entitled to the full explanation, not only the rules that already hit them.
	// Checked anyway so an expired token cannot read it.
	if middleware.GetUserIDFromContext(r.Context()) == "" {
		middleware.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required", correlationID)
		return
	}

	explanations := domain.RideRestrictionExplanations()
	middleware.WriteSuccess(w, http.StatusOK, map[string]any{
		"explanations": explanations,
		"count":        len(explanations),
		// Named so a client does not invent its own appeal destination; the notice
		// already carries appeal_path per code, and this is the platform-wide entry.
		"appeal_path": "ride_abuse_appeal",
	})
}
