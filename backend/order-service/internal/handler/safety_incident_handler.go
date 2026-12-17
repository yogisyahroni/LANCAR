package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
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

// List menampilkan insiden terbaru, opsional disaring status.
//
// Tanpa endpoint ini, admin harus tahu UUID insiden untuk melihat santunannya —
// artinya fitur hanya bisa dipakai orang yang sudah tahu jawabannya.
func (h *SafetyIncidentHandler) List(w http.ResponseWriter, r *http.Request) {
	correlation := middleware.GetCorrelationID(r.Context())

	state := strings.TrimSpace(r.URL.Query().Get("state"))
	limit := 50
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed <= 0 || parsed > 200 {
			middleware.WriteError(w, http.StatusBadRequest, "ERR_BAD_REQUEST",
				"limit harus bilangan 1-200", correlation)
			return
		}
		limit = parsed
	}

	cursor := strings.TrimSpace(r.URL.Query().Get("cursor"))

	incidents, nextCursor, err := h.svc.List(r.Context(), state, cursor, limit)
	if err != nil {
		if errors.Is(err, domain.ErrSafetyIncidentInvalid) {
			middleware.WriteError(w, http.StatusBadRequest, "ERR_BAD_REQUEST", err.Error(), correlation)
			return
		}
		middleware.WriteError(w, http.StatusInternalServerError, "ERR_INCIDENT_LIST", "Gagal memuat insiden", correlation)
		return
	}

	middleware.WriteSuccess(w, http.StatusOK, map[string]any{
		"incidents": incidents,
		"count":     len(incidents),
		// next_cursor kosong berarti tidak ada halaman berikutnya. Klien tidak
		// perlu menebak dari jumlah baris.
		"next_cursor": nextCursor,
	})
}

type transitionIncidentRequest struct {
	State string `json:"state"`
}

// Transition mengubah status insiden (acknowledge, escalate, resolve, dismiss,
// reopen). Transisi yang tidak sah ditolak 409, bukan diterima diam-diam.
func (h *SafetyIncidentHandler) Transition(w http.ResponseWriter, r *http.Request) {
	correlation := middleware.GetCorrelationID(r.Context())

	incidentID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		middleware.WriteError(w, http.StatusBadRequest, "ERR_BAD_REQUEST", "Invalid incident ID", correlation)
		return
	}

	var body transitionIncidentRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		middleware.WriteError(w, http.StatusBadRequest, "ERR_BAD_REQUEST", "Body tidak valid", correlation)
		return
	}
	target := domain.SafetyIncidentState(strings.TrimSpace(strings.ToUpper(body.State)))
	if target == "" {
		middleware.WriteError(w, http.StatusBadRequest, "ERR_BAD_REQUEST", "state wajib diisi", correlation)
		return
	}

	incident, err := h.svc.Transition(r.Context(), incidentID, target)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrSafetyIncidentNotFound):
			middleware.WriteError(w, http.StatusNotFound, "ERR_INCIDENT_NOT_FOUND", err.Error(), correlation)
		case errors.Is(err, domain.ErrSafetyIncidentInvalid):
			// 409: permintaannya terbentuk benar, tetapi keadaannya tidak
			// mengizinkan. 400 akan menyesatkan pemanggil untuk memperbaiki
			// bentuk permintaan, padahal yang salah adalah urutan transisinya.
			middleware.WriteError(w, http.StatusConflict, "ERR_INCIDENT_TRANSITION", err.Error(), correlation)
		default:
			middleware.WriteError(w, http.StatusInternalServerError, "ERR_INCIDENT_TRANSITION", "Gagal mengubah status insiden", correlation)
		}
		return
	}

	middleware.WriteSuccess(w, http.StatusOK, incident)
}
