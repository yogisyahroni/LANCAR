package handler

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/google/uuid"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/middleware"
)

type SosHandler struct {
	sosSvc domain.SosService
}

func NewSosHandler(svc domain.SosService) *SosHandler {
	return &SosHandler{sosSvc: svc}
}

// writeSosError gives an SOS service error its HTTP meaning.
//
// Every handler used to end in WriteInternalError, so a caller who was not
// entitled to an incident got 500 "internal error" - wrong twice: the client is
// told to retry something that will never succeed, and the app cannot tell
// "you may not do this" from "the server is broken". Unrecognised errors still
// fall through to 500 and keep their text out of the response.
func writeSosError(w http.ResponseWriter, r *http.Request, err error) {
	correlationID := middleware.GetCorrelationID(r.Context())

	switch {
	case errors.Is(err, domain.ErrSosNotAssignedCourier):
		middleware.WriteError(w, http.StatusForbidden, "ERR_SOS_NOT_ASSIGNED",
			"Insiden ini bukan milik Anda.", correlationID)
	case errors.Is(err, domain.ErrSosIncidentResolved):
		middleware.WriteError(w, http.StatusConflict, "ERR_SOS_INCIDENT_RESOLVED",
			"Insiden ini sudah selesai atau tidak lagi menerima aksi tersebut.", correlationID)
	case errors.Is(err, domain.ErrSosHelperQuotaFull):
		middleware.WriteError(w, http.StatusConflict, "ERR_SOS_HELPER_QUOTA_FULL",
			"Jumlah penolong untuk insiden ini sudah penuh.", correlationID)
	default:
		middleware.WriteInternalError(w, err, "ERR_INTERNAL", correlationID)
	}
}

func (h *SosHandler) TriggerSOS(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		middleware.WriteError(w, http.StatusMethodNotAllowed, "ERR_METHOD_NOT_ALLOWED", "Method not allowed", middleware.GetCorrelationID(r.Context()))
		return
	}

	var req domain.SosTriggerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		middleware.WriteError(w, http.StatusBadRequest, "ERR_INVALID_BODY", "Invalid JSON payload", middleware.GetCorrelationID(r.Context()))
		return
	}

	userID, ok := r.Context().Value(middleware.UserIDKey).(string)
	if !ok || userID == "" {
		middleware.WriteError(w, http.StatusUnauthorized, "ERR_UNAUTHORIZED", "Unauthorized", middleware.GetCorrelationID(r.Context()))
		return
	}

	u, err := uuid.Parse(userID)
	if err != nil {
		middleware.WriteError(w, http.StatusUnauthorized, "ERR_UNAUTHORIZED", "Invalid user ID", middleware.GetCorrelationID(r.Context()))
		return
	}
	req.VictimID = u

	incidentID, err := h.sosSvc.TriggerSOS(r.Context(), req)
	if err != nil {
		writeSosError(w, r, err)
		return
	}

	middleware.WriteSuccess(w, http.StatusOK, map[string]interface{}{
		"incident_id": incidentID,
		"status":      "broadcasted",
	})
}

func (h *SosHandler) AcceptSOS(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		middleware.WriteError(w, http.StatusMethodNotAllowed, "ERR_METHOD_NOT_ALLOWED", "Method not allowed", middleware.GetCorrelationID(r.Context()))
		return
	}

	var req domain.SosAcceptRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		middleware.WriteError(w, http.StatusBadRequest, "ERR_INVALID_BODY", "Invalid JSON payload", middleware.GetCorrelationID(r.Context()))
		return
	}

	userID, ok := r.Context().Value(middleware.UserIDKey).(string)
	if !ok || userID == "" {
		middleware.WriteError(w, http.StatusUnauthorized, "ERR_UNAUTHORIZED", "Unauthorized", middleware.GetCorrelationID(r.Context()))
		return
	}

	u, err := uuid.Parse(userID)
	if err != nil {
		middleware.WriteError(w, http.StatusUnauthorized, "ERR_UNAUTHORIZED", "Invalid user ID", middleware.GetCorrelationID(r.Context()))
		return
	}
	req.HelperID = u

	incident, err := h.sosSvc.AcceptSOS(r.Context(), req)
	if err != nil {
		writeSosError(w, r, err)
		return
	}

	middleware.WriteSuccess(w, http.StatusOK, map[string]interface{}{
		"incident": incident,
		"status":   "accepted",
	})
}

func (h *SosHandler) SubmitHelperReport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		middleware.WriteError(w, http.StatusMethodNotAllowed, "ERR_METHOD_NOT_ALLOWED", "Method not allowed", middleware.GetCorrelationID(r.Context()))
		return
	}

	var req domain.SosSubmitReportRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		middleware.WriteError(w, http.StatusBadRequest, "ERR_INVALID_BODY", "Invalid JSON payload", middleware.GetCorrelationID(r.Context()))
		return
	}

	userID, ok := r.Context().Value(middleware.UserIDKey).(string)
	if !ok || userID == "" {
		middleware.WriteError(w, http.StatusUnauthorized, "ERR_UNAUTHORIZED", "Unauthorized", middleware.GetCorrelationID(r.Context()))
		return
	}

	u, err := uuid.Parse(userID)
	if err != nil {
		middleware.WriteError(w, http.StatusUnauthorized, "ERR_UNAUTHORIZED", "Invalid user ID", middleware.GetCorrelationID(r.Context()))
		return
	}
	req.HelperID = u

	if err := h.sosSvc.SubmitHelperReport(r.Context(), req); err != nil {
		writeSosError(w, r, err)
		return
	}

	middleware.WriteSuccess(w, http.StatusOK, map[string]interface{}{
		"status": "report_submitted",
	})
}

func (h *SosHandler) ReportTamper(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		middleware.WriteError(w, http.StatusMethodNotAllowed, "ERR_METHOD_NOT_ALLOWED", "Method not allowed", middleware.GetCorrelationID(r.Context()))
		return
	}

	var req domain.SosTamperRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		middleware.WriteError(w, http.StatusBadRequest, "ERR_INVALID_BODY", "Invalid JSON payload", middleware.GetCorrelationID(r.Context()))
		return
	}

	userID, ok := r.Context().Value(middleware.UserIDKey).(string)
	if !ok || userID == "" {
		middleware.WriteError(w, http.StatusUnauthorized, "ERR_UNAUTHORIZED", "Unauthorized", middleware.GetCorrelationID(r.Context()))
		return
	}

	u, err := uuid.Parse(userID)
	if err != nil {
		middleware.WriteError(w, http.StatusUnauthorized, "ERR_UNAUTHORIZED", "Invalid user ID", middleware.GetCorrelationID(r.Context()))
		return
	}
	req.VictimID = u

	if err := h.sosSvc.MarkAsTampered(r.Context(), req); err != nil {
		writeSosError(w, r, err)
		return
	}

	middleware.WriteSuccess(w, http.StatusOK, map[string]interface{}{
		"status": "tamper_reported",
	})
}

func (h *SosHandler) ArriveAtSOS(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		middleware.WriteError(w, http.StatusMethodNotAllowed, "ERR_METHOD_NOT_ALLOWED", "Method not allowed", middleware.GetCorrelationID(r.Context()))
		return
	}

	var req domain.SosArriveRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		middleware.WriteError(w, http.StatusBadRequest, "ERR_INVALID_BODY", "Invalid JSON payload", middleware.GetCorrelationID(r.Context()))
		return
	}

	userID, ok := r.Context().Value(middleware.UserIDKey).(string)
	if !ok || userID == "" {
		middleware.WriteError(w, http.StatusUnauthorized, "ERR_UNAUTHORIZED", "Unauthorized", middleware.GetCorrelationID(r.Context()))
		return
	}

	u, err := uuid.Parse(userID)
	if err != nil {
		middleware.WriteError(w, http.StatusUnauthorized, "ERR_UNAUTHORIZED", "Invalid user ID", middleware.GetCorrelationID(r.Context()))
		return
	}
	req.HelperID = u

	if err := h.sosSvc.ArriveAtSOS(r.Context(), req); err != nil {
		writeSosError(w, r, err)
		return
	}

	middleware.WriteSuccess(w, http.StatusOK, map[string]interface{}{
		"status": "arrived_and_resolved",
	})
}
