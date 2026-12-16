package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/middleware"
)

// IncidentBenefitHandler menangani santunan kematian lewat jalur admin.
//
// Rute di sini memindahkan uang, jadi semuanya memakai requireRoles dengan
// peran keuangan. Tidak ada rute publik: santunan diproses lewat klaim manusia
// dengan dokumen, bukan tombol di aplikasi pengguna.
type IncidentBenefitHandler struct {
	svc domain.IncidentBenefitService
}

func NewIncidentBenefitHandler(svc domain.IncidentBenefitService) *IncidentBenefitHandler {
	return &IncidentBenefitHandler{svc: svc}
}

type markReceivedRequest struct {
	ProofURL  string `json:"proof_url"`
	ProofNote string `json:"proof_note"`
}

// adminActor membaca identitas admin dari header gateway. Nilai ini dipakai
// sebagai `marked_by` sehingga setiap tindakan uang punya pelakunya.
func adminActor(r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.Header.Get("X-User-ID"))
	if err != nil {
		return uuid.Nil, false
	}
	return id, true
}

func (h *IncidentBenefitHandler) writeServiceError(w http.ResponseWriter, r *http.Request, err error) {
	correlation := middleware.GetCorrelationID(r.Context())
	switch {
	case errors.Is(err, domain.ErrIncidentBenefitNotFound):
		middleware.WriteError(w, http.StatusNotFound, "ERR_BENEFIT_NOT_FOUND", err.Error(), correlation)
	case errors.Is(err, domain.ErrIncidentBenefitProofRequired):
		// Bukti wajib: tanpa itu, klaim "sudah diterima" tidak bisa
		// dipertanggungjawabkan. 422, bukan 400, karena permintaannya terbentuk
		// benar tetapi tidak dapat diproses secara semantik.
		middleware.WriteError(w, http.StatusUnprocessableEntity, "ERR_BENEFIT_PROOF_REQUIRED", err.Error(), correlation)
	case errors.Is(err, domain.ErrIncidentBenefitExists):
		// Santunan untuk penerima ini sudah ada pada insiden yang sama. Menolak
		// dengan 409 mencegah pembayaran ganda.
		middleware.WriteError(w, http.StatusConflict, "ERR_BENEFIT_EXISTS", err.Error(), correlation)
	case errors.Is(err, domain.ErrIncidentBenefitInvalid):
		middleware.WriteError(w, http.StatusBadRequest, "ERR_BENEFIT_INVALID", err.Error(), correlation)
	default:
		middleware.WriteError(w, http.StatusInternalServerError, "ERR_BENEFIT_FAILED", "Gagal memproses santunan.", correlation)
	}
}

// ListByIncident menampilkan santunan satu insiden.
func (h *IncidentBenefitHandler) ListByIncident(w http.ResponseWriter, r *http.Request) {
	incidentID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		middleware.WriteError(w, http.StatusBadRequest, "ERR_BAD_REQUEST", "Invalid incident ID", middleware.GetCorrelationID(r.Context()))
		return
	}
	rows, err := h.svc.ListByIncident(r.Context(), incidentID)
	if err != nil {
		h.writeServiceError(w, r, err)
		return
	}
	middleware.WriteSuccess(w, http.StatusOK, map[string]any{"payouts": rows})
}

// MarkDisbursed menandai dana santunan sudah dilepas.
func (h *IncidentBenefitHandler) MarkDisbursed(w http.ResponseWriter, r *http.Request) {
	actor, ok := adminActor(r)
	if !ok {
		middleware.WriteError(w, http.StatusUnauthorized, "ERR_UNAUTHORIZED", "Unauthorized", middleware.GetCorrelationID(r.Context()))
		return
	}
	payoutID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		middleware.WriteError(w, http.StatusBadRequest, "ERR_BAD_REQUEST", "Invalid payout ID", middleware.GetCorrelationID(r.Context()))
		return
	}
	payout, err := h.svc.MarkDisbursed(r.Context(), payoutID, actor)
	if err != nil {
		h.writeServiceError(w, r, err)
		return
	}
	middleware.WriteSuccess(w, http.StatusOK, payout)
}

// MarkReceived menandai penerima sudah menerima, dan mewajibkan bukti.
func (h *IncidentBenefitHandler) MarkReceived(w http.ResponseWriter, r *http.Request) {
	actor, ok := adminActor(r)
	if !ok {
		middleware.WriteError(w, http.StatusUnauthorized, "ERR_UNAUTHORIZED", "Unauthorized", middleware.GetCorrelationID(r.Context()))
		return
	}
	payoutID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		middleware.WriteError(w, http.StatusBadRequest, "ERR_BAD_REQUEST", "Invalid payout ID", middleware.GetCorrelationID(r.Context()))
		return
	}

	var req markReceivedRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		middleware.WriteError(w, http.StatusBadRequest, "ERR_BAD_REQUEST", "Body tidak valid", middleware.GetCorrelationID(r.Context()))
		return
	}
	// Ditolak di sini SEBELUM menyentuh database, agar pesannya jelas dan tidak
	// bergantung pada pesan constraint SQL.
	if strings.TrimSpace(req.ProofURL) == "" {
		middleware.WriteError(w, http.StatusUnprocessableEntity, "ERR_BENEFIT_PROOF_REQUIRED",
			"Bukti penyerahan wajib diisi: nomor referensi dokumen atau URL berita acara.",
			middleware.GetCorrelationID(r.Context()))
		return
	}

	payout, err := h.svc.MarkReceived(r.Context(), payoutID, strings.TrimSpace(req.ProofURL), strings.TrimSpace(req.ProofNote), actor)
	if err != nil {
		h.writeServiceError(w, r, err)
		return
	}
	middleware.WriteSuccess(w, http.StatusOK, payout)
}
