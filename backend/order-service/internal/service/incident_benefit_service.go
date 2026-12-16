package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"tembus/order-service/internal/domain"
)

// configIncidentDeathBenefitIDR adalah key besaran santunan kematian.
//
// Sebelumnya angka ini konstanta `InsidenDefaultsDeathBenefitIDR` di domain.
// Keputusan pemilik 2026-12-17: dipindah ke database, karena santunan bukan
// sekadar fallback — ia jadi dasar bukti penyerahan ke penerima, cashflow, dan
// manajemen risiko. Konstanta tidak bisa menjawab ketiganya.
const configIncidentDeathBenefitIDR = "incident_death_benefit_idr"

// incidentDefaultPolicyVersion dipakai bila belum ada versi tersimpan.
const incidentDefaultPolicyVersion = "incident-liability-v1"

type incidentBenefitService struct {
	repo       domain.IncidentBenefitRepository
	configRepo domain.ConfigRepository
	now        func() time.Time
}

// NewIncidentBenefitService merakit service santunan insiden.
func NewIncidentBenefitService(repo domain.IncidentBenefitRepository, configRepo domain.ConfigRepository) domain.IncidentBenefitService {
	return &incidentBenefitService{repo: repo, configRepo: configRepo, now: time.Now}
}

// Policy membaca kebijakan santunan yang berlaku.
//
// Nol TIDAK diganti dengan default: pada aturan insiden, nol berarti "belum
// diatur" dan diperlakukan sebagai "perlu ditinjau manusia", bukan "tidak ada
// santunan". Menimpanya dengan angka bawaan akan membayar nominal yang tidak
// pernah disetujui siapa pun.
func (s *incidentBenefitService) Policy(ctx context.Context) (domain.IncidentLiabilityPolicy, error) {
	policy := domain.IncidentLiabilityPolicy{
		PolicyVersion: incidentDefaultPolicyVersion,
	}
	if s.configRepo != nil {
		policy.DeathBenefitIDR = int64(s.configRepo.GetIntConfig(ctx, configIncidentDeathBenefitIDR, 0))
	}
	if err := policy.Validate(); err != nil {
		return domain.IncidentLiabilityPolicy{}, err
	}
	return policy, nil
}

// Propose membuat santunan pending dari keputusan aturan tanggung jawab.
//
// Yang dibuat hanya baris `pending`. Tidak ada uang yang berpindah di sini, dan
// sengaja begitu: santunan berjalan lewat klaim manusia dengan dokumen, bukan
// tombol. Yang dibuat sistem adalah catatan yang tidak bisa hilang, bukan
// pembayaran otomatis.
func (s *incidentBenefitService) Propose(
	ctx context.Context,
	in domain.IncidentLiabilityInput,
	incidentID uuid.UUID,
	courierID, beneficiaryID *uuid.UUID,
) (*domain.IncidentBenefitPayout, error) {
	policy, err := s.Policy(ctx)
	if err != nil {
		return nil, err
	}

	decision, err := domain.EvaluateIncidentLiability(in, policy)
	if err != nil {
		return nil, err
	}

	// Aturan menyatakan tidak ada yang menanggung, atau nominal belum diatur.
	// Tidak ada baris yang dibuat: membuat baris nominal 0 akan tampak seperti
	// "sudah diputuskan" padahal justru belum.
	if !decision.Covered || decision.Coverage != domain.IncidentCoverageDeathBenefit {
		return nil, fmt.Errorf("%w: aturan tidak menghasilkan santunan kematian (coverage=%s)",
			domain.ErrIncidentBenefitInvalid, decision.Coverage)
	}
	if decision.BenefitIDR <= 0 {
		return nil, fmt.Errorf("%w: besaran santunan belum diatur, perlu peninjauan manusia",
			domain.ErrIncidentBenefitInvalid)
	}

	payout := &domain.IncidentBenefitPayout{
		IncidentID:    incidentID,
		CourierID:     courierID,
		Beneficiary:   beneficiaryID,
		AmountIDR:     decision.BenefitIDR,
		Status:        domain.IncidentBenefitPending,
		PolicyVersion: policy.PolicyVersion,
	}
	if err := payout.Validate(); err != nil {
		return nil, err
	}
	// Waktu pembuatan diisi di sini agar konsisten dan dapat diuji.
	now := s.now()
	payout.CreatedAt, payout.UpdatedAt = now, now

	if err := s.repo.Create(ctx, payout); err != nil {
		return nil, err
	}
	return payout, nil
}

// MarkDisbursed menandai dana sudah dilepas.
func (s *incidentBenefitService) MarkDisbursed(ctx context.Context, payoutID uuid.UUID, markedBy uuid.UUID) (*domain.IncidentBenefitPayout, error) {
	payout, err := s.repo.GetByID(ctx, payoutID)
	if err != nil {
		return nil, err
	}
	if payout.Status != domain.IncidentBenefitPending {
		return nil, fmt.Errorf("%w: hanya santunan pending yang bisa dicairkan (status=%s)",
			domain.ErrIncidentBenefitInvalid, payout.Status)
	}
	// Status lama disimpan agar UPDATE di repository hanya berlaku bila baris di
	// database belum diubah pihak lain.
	previous := payout.Status
	now := s.now()
	payout.Status = domain.IncidentBenefitDisbursed
	payout.DisbursedAt = &now
	payout.MarkedBy = &markedBy
	payout.UpdatedAt = now
	if err := payout.Validate(); err != nil {
		return nil, err
	}
	payout.PreviousStatus = previous
	if err := s.repo.UpdateStatus(ctx, payout); err != nil {
		return nil, err
	}
	return payout, nil
}

// MarkReceived menandai penerima sudah menerima, dengan bukti.
//
// Bukti wajib. Baris "diterima" tanpa bukti adalah klaim yang tidak bisa
// dipertanggungjawabkan, dan justru itulah yang diminta pemilik untuk bisa
// dibuktikan: apakah santunan sudah diserahkan atau belum.
func (s *incidentBenefitService) MarkReceived(ctx context.Context, payoutID uuid.UUID, proofURL, proofNote string, markedBy uuid.UUID) (*domain.IncidentBenefitPayout, error) {
	payout, err := s.repo.GetByID(ctx, payoutID)
	if err != nil {
		return nil, err
	}
	if payout.Status != domain.IncidentBenefitDisbursed {
		return nil, fmt.Errorf("%w: santunan harus dicairkan dulu sebelum ditandai diterima (status=%s)",
			domain.ErrIncidentBenefitInvalid, payout.Status)
	}
	previous := payout.Status
	now := s.now()
	payout.Status = domain.IncidentBenefitReceived
	payout.ProofURL = proofURL
	payout.ProofNote = proofNote
	payout.ReceivedAt = &now
	payout.MarkedBy = &markedBy
	payout.UpdatedAt = now
	if err := payout.Validate(); err != nil {
		return nil, err
	}
	payout.PreviousStatus = previous
	if err := s.repo.UpdateStatus(ctx, payout); err != nil {
		return nil, err
	}
	return payout, nil
}

// ListByIncident mengembalikan seluruh santunan untuk satu insiden.
func (s *incidentBenefitService) ListByIncident(ctx context.Context, incidentID uuid.UUID) ([]domain.IncidentBenefitPayout, error) {
	if incidentID == uuid.Nil {
		return nil, errors.New("incident id wajib diisi")
	}
	return s.repo.ListByIncident(ctx, incidentID)
}
