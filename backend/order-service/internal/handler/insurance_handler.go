package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/middleware"
	"tembus/order-service/internal/service"
)

type InsuranceHandler struct {
	insuranceSvc domain.InsuranceService
	// courierLookup memetakan user id (dari header gateway) ke
	// courier_profiles.id. EnrollBPJSTK membutuhkan courier id, sedangkan header
	// hanya membawa user id; tanpa pemetaan ini pendaftaran akan menulis baris
	// milik profil yang salah. Diambil dari domain.OrderRepository.GetCourierIDByUserID
	// yang sudah ada (AUDIT-FIX m5) — bukan mekanisme baru.
	courierLookup CourierLookup
}

// CourierLookup adalah irisan sempit dari domain.OrderRepository yang dibutuhkan
// handler ini. Dipisahkan agar handler tidak menerima seluruh repository order
// hanya untuk satu kueri.
type CourierLookup interface {
	GetCourierIDByUserID(ctx context.Context, userID string) (string, error)
}

func NewInsuranceHandler(insuranceSvc domain.InsuranceService) *InsuranceHandler {
	return &InsuranceHandler{insuranceSvc: insuranceSvc}
}

// NewInsuranceHandlerWithCourierLookup membuat handler yang dapat melakukan
// pendaftaran jaminan sosial (L8). Tanpa lookup, EnrollBPJSTK menolak dengan 503
// alih-alih menebak courier id — lebih baik menolak daripada menulis ke profil
// yang salah.
func NewInsuranceHandlerWithCourierLookup(insuranceSvc domain.InsuranceService, lookup CourierLookup) *InsuranceHandler {
	return &InsuranceHandler{insuranceSvc: insuranceSvc, courierLookup: lookup}
}

type orderInsuranceClaimRequest struct {
	Reason        string   `json:"reason"`
	ClaimedAmount int      `json:"claimed_amount"`
	EvidenceURLs  []string `json:"evidence_urls"`
}

// HandleOrderClaim exposes the provider-neutral claim intake. It creates a
// real internal claim and marks the purchased cover as claimed atomically;
// external provider acknowledgement is deliberately represented by the
// nullable provider_claim_id field and is not fabricated here.
func (h *InsuranceHandler) HandleOrderClaim(w http.ResponseWriter, r *http.Request) {
	userID, err := uuid.Parse(r.Header.Get("X-User-ID"))
	if err != nil {
		middleware.WriteError(w, http.StatusUnauthorized, "ERR_UNAUTHORIZED", "Unauthorized", middleware.GetCorrelationID(r.Context()))
		return
	}

	orderPath := strings.TrimPrefix(r.URL.Path, "/api/v1/insurance/orders/")
	orderPath = strings.TrimSuffix(orderPath, "/claim")
	orderID, err := uuid.Parse(orderPath)
	if err != nil {
		middleware.WriteError(w, http.StatusBadRequest, "ERR_BAD_REQUEST", "Invalid order ID", middleware.GetCorrelationID(r.Context()))
		return
	}

	switch r.Method {
	case http.MethodGet:
		claim, getErr := h.insuranceSvc.GetOrderInsuranceClaim(r.Context(), orderID, userID)
		if getErr != nil {
			h.writeClaimError(w, getErr, r)
			return
		}
		middleware.WriteSuccess(w, http.StatusOK, claim)
	case http.MethodPost:
		var req orderInsuranceClaimRequest
		decoder := json.NewDecoder(r.Body)
		if err := decoder.Decode(&req); err != nil {
			middleware.WriteError(w, http.StatusBadRequest, "ERR_BAD_REQUEST", "Invalid claim payload", middleware.GetCorrelationID(r.Context()))
			return
		}
		evidence, validationErr := service.ValidateInsuranceEvidenceURLs(req.EvidenceURLs)
		if validationErr != nil {
			middleware.WriteError(w, http.StatusBadRequest, "ERR_BAD_REQUEST", validationErr.Error(), middleware.GetCorrelationID(r.Context()))
			return
		}
		claim, submitErr := h.insuranceSvc.SubmitOrderInsuranceClaim(r.Context(), orderID, userID, req.Reason, req.ClaimedAmount, evidence)
		if submitErr != nil {
			h.writeClaimError(w, submitErr, r)
			return
		}
		middleware.WriteSuccess(w, http.StatusCreated, claim)
	default:
		middleware.WriteError(w, http.StatusMethodNotAllowed, "ERR_METHOD_NOT_ALLOWED", "Method not allowed", middleware.GetCorrelationID(r.Context()))
	}
}

func (h *InsuranceHandler) writeClaimError(w http.ResponseWriter, err error, r *http.Request) {
	status, code := http.StatusInternalServerError, "ERR_INSURANCE_CLAIM"
	switch {
	case errors.Is(err, domain.ErrOrderInsuranceNotFound):
		status, code = http.StatusNotFound, "ERR_ORDER_INSURANCE_NOT_FOUND"
	case errors.Is(err, domain.ErrInsuranceClaimNotFound):
		status, code = http.StatusNotFound, "ERR_INSURANCE_CLAIM_NOT_FOUND"
	case errors.Is(err, domain.ErrInsuranceClaimExists):
		status, code = http.StatusConflict, "ERR_INSURANCE_CLAIM_EXISTS"
	case errors.Is(err, domain.ErrInsuranceClaimInvalid):
		status, code = http.StatusBadRequest, "ERR_BAD_REQUEST"
	}
	middleware.WriteError(w, status, code, err.Error(), middleware.GetCorrelationID(r.Context()))
}

func (h *InsuranceHandler) EnrollBPJSTK(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		middleware.WriteError(w, http.StatusMethodNotAllowed, "ERR_METHOD_NOT_ALLOWED", "Method not allowed", middleware.GetCorrelationID(r.Context()))
		return
	}

	userIDStr := r.Header.Get("X-User-ID")
	if userIDStr == "" {
		middleware.WriteError(w, http.StatusUnauthorized, "ERR_UNAUTHORIZED", "Unauthorized", middleware.GetCorrelationID(r.Context()))
		return
	}

	if _, err := uuid.Parse(userIDStr); err != nil {
		middleware.WriteError(w, http.StatusBadRequest, "ERR_BAD_REQUEST", "Invalid user ID", middleware.GetCorrelationID(r.Context()))
		return
	}

	// Sebelumnya fungsi ini berhenti di sini dan mengembalikan 503
	// FEATURE_COMING_SOON, tanpa pernah memanggil service. Akibatnya satu-satunya
	// jalur pendaftaran jaminan sosial kurir tidak ada sama sekali: tabel
	// courier_insurance berisi 0 baris sejak dibuat, dan tidak ada yang menyadari
	// karena stub terlihat seperti "belum diintegrasikan" alih-alih "belum ada".
	//
	// L8 membutuhkan pendaftaran ini benar-benar berjalan sebelum aturan
	// "pengemudi terluka tidak ditanggung" boleh ditampilkan kepada pengemudi:
	// memberi tahu bahwa ia tidak ditanggung, sementara tidak ada jalan untuk
	// mendaftar jaminan, adalah memindahkan risiko kepadanya tanpa jaring.
	if h.courierLookup == nil {
		middleware.WriteError(w, http.StatusServiceUnavailable, "ERR_ENROLMENT_UNAVAILABLE",
			"Pendaftaran jaminan sosial belum tersedia pada instance ini.",
			middleware.GetCorrelationID(r.Context()))
		return
	}

	courierIDStr, err := h.courierLookup.GetCourierIDByUserID(r.Context(), userIDStr)
	if err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "ERR_ENROLMENT_LOOKUP",
			"Gagal memuat profil kurir.", middleware.GetCorrelationID(r.Context()))
		return
	}
	// Kosong berarti pengguna ini tidak punya profil kurir. Pendaftaran jaminan
	// sosial hanya untuk pengemudi; menebak id akan menulis polis milik orang lain.
	if strings.TrimSpace(courierIDStr) == "" {
		middleware.WriteError(w, http.StatusForbidden, "ERR_NOT_A_COURIER",
			"Pendaftaran jaminan sosial hanya untuk pengemudi.",
			middleware.GetCorrelationID(r.Context()))
		return
	}

	courierID, err := uuid.Parse(courierIDStr)
	if err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "ERR_ENROLMENT_LOOKUP",
			"Profil kurir tidak valid.", middleware.GetCorrelationID(r.Context()))
		return
	}

	insurance, err := h.insuranceSvc.EnrollBPJSTK(r.Context(), courierID)
	if err != nil {
		// Kegagalan penyimpanan TIDAK disamarkan sebagai sukses. Pendaftaran yang
		// gagal harus terlihat, karena pengemudi akan mengira dirinya terlindungi.
		middleware.WriteError(w, http.StatusInternalServerError, "ERR_ENROLMENT_FAILED",
			"Pendaftaran jaminan sosial gagal disimpan.", middleware.GetCorrelationID(r.Context()))
		return
	}

	middleware.WriteSuccess(w, http.StatusCreated, map[string]any{
		"courier_id": insurance.CourierID,
		"type":       insurance.Type,
		"status":     insurance.Status,
		"valid_from": insurance.ValidFrom,
	})
}
