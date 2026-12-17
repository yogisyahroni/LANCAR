package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"tembus/order-service/internal/domain"
)

type safetyIncidentService struct {
	repo       domain.SafetyIncidentRepository
	benefitSvc domain.IncidentBenefitService
	now        func() time.Time
}

// NewSafetyIncidentService merakit service insiden keselamatan.
func NewSafetyIncidentService(repo domain.SafetyIncidentRepository, benefitSvc domain.IncidentBenefitService) domain.SafetyIncidentService {
	return &safetyIncidentService{repo: repo, benefitSvc: benefitSvc, now: time.Now}
}

// Report mencatat insiden, lalu mencoba membuat santunan dari aturan tanggung jawab.
//
// Urutannya disengaja: insiden disimpan LEBIH DULU. Bila pembuatan santunan
// gagal, insidennya tetap tercatat — kehilangan catatan insiden jauh lebih buruk
// daripada kehilangan baris santunan yang masih bisa dibuat ulang.
func (s *safetyIncidentService) Report(ctx context.Context, req domain.ReportIncidentRequest) (*domain.IncidentReportResult, error) {
	now := s.now()
	incident := &domain.SafetyIncident{
		ID:              uuid.New(),
		ReporterID:      req.ReporterID,
		CounterpartyID:  req.CounterpartyID,
		OrderID:         req.OrderID,
		ServiceCode:     strings.TrimSpace(req.ServiceCode),
		MarketCode:      strings.TrimSpace(req.MarketCode),
		Category:        strings.TrimSpace(req.Category),
		Severity:        req.Severity,
		State:           domain.SafetyIncidentOpen,
		EscalationState: "none",
		Latitude:        req.Latitude,
		Longitude:       req.Longitude,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	if err := incident.Validate(); err != nil {
		return nil, err
	}
	if err := s.repo.Create(ctx, incident); err != nil {
		return nil, err
	}

	result := &domain.IncidentReportResult{Incident: incident}

	// Tanpa service santunan, insiden tetap sah tercatat; yang hilang hanya
	// pembuatan santunan. Ini bukan alasan menggagalkan pelaporan.
	if s.benefitSvc == nil {
		result.BenefitReason = "layanan santunan tidak tersedia"
		return result, nil
	}

	in := domain.IncidentLiabilityInput{
		Victim:                   req.Victim,
		Outcome:                  req.Outcome,
		VictimHadTravelInsurance: req.HadTravelInsurance,
		CompanyAtFault:           req.CompanyAtFault,
	}

	payout, err := s.benefitSvc.Propose(ctx, in, incident.ID, req.CourierID, req.BeneficiaryID)
	if err != nil {
		// Tidak menggagalkan pelaporan: insiden sudah tersimpan dan tetap harus
		// bisa ditindaklanjuti manusia.
		result.BenefitReason = benefitReason(err)
		return result, nil
	}
	result.Benefit = payout
	return result, nil
}

// benefitReason menerjemahkan penolakan menjadi alasan yang bisa dibaca operator.
func benefitReason(err error) string {
	switch {
	case errors.Is(err, domain.ErrIncidentBenefitExists):
		return "santunan untuk penerima ini sudah ada pada insiden ini"
	case errors.Is(err, domain.ErrIncidentBenefitProofRequired):
		return "bukti penyerahan belum lengkap"
	case errors.Is(err, domain.ErrIncidentBenefitInvalid):
		return fmt.Sprintf("aturan tidak menghasilkan santunan: %v", err)
	default:
		return fmt.Sprintf("santunan gagal dibuat: %v", err)
	}
}

// List mengembalikan insiden terbaru dahulu, opsional difilter status.
//
// Status yang tidak dikenal DITOLAK alih-alih diabaikan: filter yang salah ketik
// akan diam-diam menampilkan semua insiden, sehingga admin mengira sedang
// melihat daftar yang sempit padahal tidak.
func (s *safetyIncidentService) List(ctx context.Context, state string, limit int) ([]domain.SafetyIncident, error) {
	trimmed := strings.TrimSpace(strings.ToUpper(state))
	if trimmed != "" {
		switch domain.SafetyIncidentState(trimmed) {
		case domain.SafetyIncidentOpen, domain.SafetyIncidentAcknowledged,
			domain.SafetyIncidentEscalated, domain.SafetyIncidentResolved,
			domain.SafetyIncidentReopened, domain.SafetyIncidentDismissed:
		default:
			return nil, fmt.Errorf("%w: status %q tidak dikenal", domain.ErrSafetyIncidentInvalid, state)
		}
	}
	return s.repo.List(ctx, domain.SafetyIncidentState(trimmed), limit)
}
