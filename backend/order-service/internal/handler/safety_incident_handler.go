package handler

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/middleware"
)

// SafetyIncidentHandler mencatat insiden keselamatan lewat jalur admin.
//
// Tanpa handler ini, `safety_incidents` hanya bisa diisi lewat SQL manual dan
// aturan santunan tidak punya insiden nyata untuk dioperasikan — itulah celah
// yang membuat pembuatan santunan belum bisa dipicu aplikasi.
type SafetyIncidentHandler struct {
	svc domain.SafetyIncidentService
}

func NewSafetyIncidentHandler(svc domain.SafetyIncidentService) *SafetyIncidentHandler {
	return &SafetyIncidentHandler{svc: svc}
}

// reportIncidentRequest adalah bentuk JSON yang diterima.
//
// `victim` dan `outcome` TIDAK punya nilai bawaan: keduanya wajib dikirim, karena
// keduanya menentukan apakah santunan kematian berlaku. Menebaknya berarti
// menebak apakah keluarga korban menerima apa pun.
type reportIncidentRequest struct {
	CounterpartyID     string   `json:"counterparty_id"`
	OrderID            string   `json:"order_id"`
	ServiceCode        string   `json:"service_code"`
	MarketCode         string   `json:"market_code"`
	Category           string   `json:"category"`
	Severity           string   `json:"severity"`
	Victim             string   `json:"victim"`
	Outcome            string   `json:"outcome"`
	HadTravelInsurance bool     `json:"had_travel_insurance"`
	CompanyAtFault     bool     `json:"company_at_fault"`
	CourierID          string   `json:"courier_id"`
	BeneficiaryID      string   `json:"beneficiary_user_id"`
	Latitude           *float64 `json:"latitude"`
	Longitude          *float64 `json:"longitude"`
}

func optionalUUID(raw string) (*uuid.UUID, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, nil
	}
	parsed, err := uuid.Parse(trimmed)
	if err != nil {
		return nil, err
	}
	return &parsed, nil
}

// Report membuat insiden baru dan, bila aturan menghendaki, santunannya.
func (h *SafetyIncidentHandler) Report(w http.ResponseWriter, r *http.Request) {
	correlation := middleware.GetCorrelationID(r.Context())

	reporterID, err := uuid.Parse(r.Header.Get("X-User-ID"))
	if err != nil {
		middleware.WriteError(w, http.StatusUnauthorized, "ERR_UNAUTHORIZED", "Unauthorized", correlation)
		return
	}

	var body reportIncidentRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		middleware.WriteError(w, http.StatusBadRequest, "ERR_BAD_REQUEST", "Body tidak valid", correlation)
		return
	}

	// Validasi enum secara eksplisit supaya pesan galatnya jelas; domain
	// memvalidasi ulang sebagai pertahanan terakhir.
	victim := domain.IncidentVictimParty(strings.TrimSpace(body.Victim))
	switch victim {
	case domain.IncidentVictimCustomer, domain.IncidentVictimDriver, domain.IncidentVictimThirdParty:
	default:
		middleware.WriteError(w, http.StatusBadRequest, "ERR_BAD_REQUEST",
			"victim wajib salah satu: customer, driver, third_party", correlation)
		return
	}

	outcome := domain.IncidentOutcome(strings.TrimSpace(body.Outcome))
	switch outcome {
	case domain.IncidentOutcomeInjury, domain.IncidentOutcomeDeath,
		domain.IncidentOutcomeProperty, domain.IncidentOutcomeOther:
	default:
		middleware.WriteError(w, http.StatusBadRequest, "ERR_BAD_REQUEST",
			"outcome wajib salah satu: injury, death, property_damage, other", correlation)
		return
	}

	counterpartyID, err := optionalUUID(body.CounterpartyID)
	if err != nil {
		middleware.WriteError(w, http.StatusBadRequest, "ERR_BAD_REQUEST", "counterparty_id tidak valid", correlation)
		return
	}
	orderID, err := optionalUUID(body.OrderID)
	if err != nil {
		middleware.WriteError(w, http.StatusBadRequest, "ERR_BAD_REQUEST", "order_id tidak valid", correlation)
		return
	}
	courierID, err := optionalUUID(body.CourierID)
	if err != nil {
		middleware.WriteError(w, http.StatusBadRequest, "ERR_BAD_REQUEST", "courier_id tidak valid", correlation)
		return
	}
	beneficiaryID, err := optionalUUID(body.BeneficiaryID)
	if err != nil {
		middleware.WriteError(w, http.StatusBadRequest, "ERR_BAD_REQUEST", "beneficiary_user_id tidak valid", correlation)
		return
	}

	result, err := h.svc.Report(r.Context(), domain.ReportIncidentRequest{
		ReporterID:         reporterID,
		CounterpartyID:     counterpartyID,
		OrderID:            orderID,
		ServiceCode:        body.ServiceCode,
		MarketCode:         body.MarketCode,
		Category:           body.Category,
		Severity:           domain.SafetySeverity(strings.TrimSpace(body.Severity)),
		Victim:             victim,
		Outcome:            outcome,
		HadTravelInsurance: body.HadTravelInsurance,
		CompanyAtFault:     body.CompanyAtFault,
		CourierID:          courierID,
		BeneficiaryID:      beneficiaryID,
		Latitude:           body.Latitude,
		Longitude:          body.Longitude,
	})
	if err != nil {
		middleware.WriteError(w, http.StatusBadRequest, "ERR_INCIDENT_INVALID", err.Error(), correlation)
		return
	}

	middleware.WriteSuccess(w, http.StatusCreated, map[string]any{
		"incident": result.Incident,
		// `benefit` null berarti tidak ada santunan yang dibuat, dan
		// `benefit_reason` menjelaskan mengapa. Null tanpa alasan akan terbaca
		// seperti kegagalan yang disembunyikan.
		"benefit":        result.Benefit,
		"benefit_reason": result.BenefitReason,
	})
}
