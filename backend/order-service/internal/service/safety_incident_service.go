package service

import (
	"context"
	"encoding/base64"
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
func (s *safetyIncidentService) List(
	ctx context.Context,
	state, cursor string,
	limit int,
) ([]domain.SafetyIncident, string, error) {
	trimmedState := strings.TrimSpace(strings.ToUpper(state))
	if trimmedState != "" {
		if !isKnownSafetyState(domain.SafetyIncidentState(trimmedState)) {
			return nil, "", fmt.Errorf("%w: status %q tidak dikenal", domain.ErrSafetyIncidentInvalid, state)
		}
	}

	parsedCursor, err := decodeIncidentCursor(cursor)
	if err != nil {
		return nil, "", err
	}

	// Ambil limit+1: kehadiran baris ekstra adalah bukti masih ada halaman
	// berikutnya, tanpa perlu kueri hitung terpisah yang bisa tidak konsisten
	// dengan halaman yang baru saja dibaca.
	rows, err := s.repo.List(ctx, domain.SafetyIncidentState(trimmedState), parsedCursor, limit+1)
	if err != nil {
		return nil, "", err
	}

	next := ""
	if len(rows) > limit {
		rows = rows[:limit]
		last := rows[len(rows)-1]
		next = encodeIncidentCursor(domain.SafetyIncidentCursor{CreatedAt: last.CreatedAt, ID: last.ID})
	}
	return rows, next, nil
}

// isKnownSafetyState menolak status di luar himpunan tertutup.
func isKnownSafetyState(state domain.SafetyIncidentState) bool {
	switch state {
	case domain.SafetyIncidentOpen, domain.SafetyIncidentAcknowledged,
		domain.SafetyIncidentEscalated, domain.SafetyIncidentResolved,
		domain.SafetyIncidentReopened, domain.SafetyIncidentDismissed:
		return true
	default:
		return false
	}
}

// encodeIncidentCursor membuat cursor opaque.
//
// Opaque disengaja: klien tidak boleh menyusun cursor sendiri dari timestamp,
// karena cursor yang salah bentuk akan menampilkan halaman kosong tanpa alasan
// yang jelas. Format internal juga bebas berubah tanpa memutus kontrak.
func encodeIncidentCursor(c domain.SafetyIncidentCursor) string {
	raw := c.CreatedAt.UTC().Format(time.RFC3339Nano) + "|" + c.ID.String()
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

// decodeIncidentCursor menolak cursor rusak dengan alasan yang bisa dibaca,
// bukan diam-diam kembali ke halaman pertama (yang akan mengulang data).
func decodeIncidentCursor(raw string) (domain.SafetyIncidentCursor, error) {
	if strings.TrimSpace(raw) == "" {
		return domain.SafetyIncidentCursor{}, nil
	}
	decoded, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return domain.SafetyIncidentCursor{}, fmt.Errorf("%w: cursor tidak valid", domain.ErrSafetyIncidentInvalid)
	}
	parts := strings.SplitN(string(decoded), "|", 2)
	if len(parts) != 2 {
		return domain.SafetyIncidentCursor{}, fmt.Errorf("%w: cursor tidak valid", domain.ErrSafetyIncidentInvalid)
	}
	createdAt, err := time.Parse(time.RFC3339Nano, parts[0])
	if err != nil {
		return domain.SafetyIncidentCursor{}, fmt.Errorf("%w: cursor tidak valid", domain.ErrSafetyIncidentInvalid)
	}
	id, err := uuid.Parse(parts[1])
	if err != nil {
		return domain.SafetyIncidentCursor{}, fmt.Errorf("%w: cursor tidak valid", domain.ErrSafetyIncidentInvalid)
	}
	return domain.SafetyIncidentCursor{CreatedAt: createdAt, ID: id}, nil
}

// Transition memindahkan status insiden, menolak lompatan yang tidak sah.
//
// Transisi diperiksa sebelum menulis: insiden yang sudah RESOLVED tidak boleh
// diam-diam kembali OPEN tanpa lewat REOPENED, karena riwayat penanganan adalah
// bukti operasional — bukan sekadar label.
func (s *safetyIncidentService) Transition(
	ctx context.Context,
	incidentID uuid.UUID,
	target domain.SafetyIncidentState,
) (*domain.SafetyIncident, error) {
	if incidentID == uuid.Nil {
		return nil, fmt.Errorf("%w: id insiden wajib diisi", domain.ErrSafetyIncidentInvalid)
	}
	if !isKnownSafetyState(target) {
		return nil, fmt.Errorf("%w: status tujuan %q tidak dikenal", domain.ErrSafetyIncidentInvalid, target)
	}

	incident, err := s.repo.GetByID(ctx, incidentID)
	if err != nil {
		return nil, err
	}
	if !domain.CanTransitionSafetyIncident(incident.State, target) {
		return nil, fmt.Errorf("%w: transisi %s -> %s tidak diizinkan",
			domain.ErrSafetyIncidentInvalid, incident.State, target)
	}
	if err := s.repo.UpdateState(ctx, incidentID, target); err != nil {
		return nil, err
	}

	incident.State = target
	incident.UpdatedAt = s.now()
	return incident, nil
}
