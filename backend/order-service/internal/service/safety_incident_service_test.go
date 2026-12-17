package service

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"tembus/order-service/internal/domain"
)

// Jalur insiden: pelaporan insiden akhirnya memicu aturan santunan.
//
// Sebelumnya `Propose` tidak punya pemanggil HTTP sama sekali — domain
// `SafetyIncident` lengkap tetapi tidak dipakai satu jalur produksi pun, sehingga
// santunan tidak bisa dibuat dari aplikasi. Test ini mengunci rantainya:
//
//	Report() -> simpan insiden -> EvaluateIncidentLiability -> Propose()
//
// Dua hal yang tidak boleh melunak:
//  1. insiden disimpan LEBIH DULU; kegagalan santunan tidak boleh menghapusnya;
//  2. hanya kematian yang melahirkan santunan. Korban luka menghasilkan null
//     dengan alasan tertulis, bukan baris nominal 0 yang tampak "sudah diputuskan".

type fakeSafetyIncidentRepo struct {
	domain.SafetyIncidentRepository
	created []*domain.SafetyIncident
	err     error
}

func (f *fakeSafetyIncidentRepo) Create(_ context.Context, incident *domain.SafetyIncident) error {
	if f.err != nil {
		return f.err
	}
	f.created = append(f.created, incident)
	return nil
}

type recordingBenefitSvc struct {
	domain.IncidentBenefitService
	calls  int
	lastIn domain.IncidentLiabilityInput
	err    error
	made   *domain.IncidentBenefitPayout
}

func (r *recordingBenefitSvc) Propose(_ context.Context, in domain.IncidentLiabilityInput, incidentID uuid.UUID, courierID, beneficiaryID *uuid.UUID) (*domain.IncidentBenefitPayout, error) {
	r.calls++
	r.lastIn = in
	if r.err != nil {
		return nil, r.err
	}
	r.made = &domain.IncidentBenefitPayout{
		ID:            uuid.New(),
		IncidentID:    incidentID,
		CourierID:     courierID,
		Beneficiary:   beneficiaryID,
		AmountIDR:     1_000_000,
		Status:        domain.IncidentBenefitPending,
		PolicyVersion: "incident-liability-v1",
	}
	return r.made, nil
}

func incidentRequest(outcome domain.IncidentOutcome) domain.ReportIncidentRequest {
	return domain.ReportIncidentRequest{
		ReporterID: uuid.New(),
		MarketCode: "JKT",
		Category:   "EMERGENCY_SOS",
		Severity:   domain.SafetySeverityCritical,
		Victim:     domain.IncidentVictimDriver,
		Outcome:    outcome,
		CourierID:  ptrUuid(uuid.New()),
	}
}

func ptrUuid(id uuid.UUID) *uuid.UUID { return &id }

// Kematian driver -> insiden tersimpan DAN santunan dibuat.
func TestReportDriverDeathCreatesBenefit(t *testing.T) {
	repo := &fakeSafetyIncidentRepo{}
	benefit := &recordingBenefitSvc{}
	svc := NewSafetyIncidentService(repo, benefit)

	result, err := svc.Report(context.Background(), incidentRequest(domain.IncidentOutcomeDeath))
	if err != nil {
		t.Fatalf("Report: %v", err)
	}
	if len(repo.created) != 1 {
		t.Fatalf("insiden tersimpan %d, want 1", len(repo.created))
	}
	if benefit.calls != 1 {
		t.Fatalf("Propose dipanggil %d kali, want 1", benefit.calls)
	}
	if benefit.lastIn.Outcome != domain.IncidentOutcomeDeath {
		t.Fatalf("outcome diteruskan sebagai %q", benefit.lastIn.Outcome)
	}
	if result.Benefit == nil {
		t.Fatalf("santunan kematian tidak dibuat; alasan: %q", result.BenefitReason)
	}
	if result.Benefit.IncidentID != result.Incident.ID {
		t.Fatal("santunan tidak terikat ke insiden yang baru dibuat")
	}
}

// Korban luka -> insiden tersimpan, TIDAK ada santunan, alasan tercatat.
func TestReportDriverInjuryProducesNoBenefit(t *testing.T) {
	repo := &fakeSafetyIncidentRepo{}
	benefit := &recordingBenefitSvc{err: domain.ErrIncidentBenefitInvalid}
	svc := NewSafetyIncidentService(repo, benefit)

	result, err := svc.Report(context.Background(), incidentRequest(domain.IncidentOutcomeInjury))
	if err != nil {
		t.Fatalf("pelaporan insiden tidak boleh gagal karena santunan tidak berlaku: %v", err)
	}
	if len(repo.created) != 1 {
		t.Fatal("insiden harus tetap tersimpan walau tidak ada santunan")
	}
	if result.Benefit != nil {
		t.Fatal("korban luka tidak boleh menghasilkan santunan")
	}
	if result.BenefitReason == "" {
		t.Fatal("null tanpa alasan terbaca seperti kegagalan yang disembunyikan")
	}
}

// Kegagalan pembuatan santunan TIDAK menghapus catatan insiden.
func TestReportKeepsIncidentWhenBenefitFails(t *testing.T) {
	repo := &fakeSafetyIncidentRepo{}
	benefit := &recordingBenefitSvc{err: domain.ErrIncidentBenefitExists}
	svc := NewSafetyIncidentService(repo, benefit)

	result, err := svc.Report(context.Background(), incidentRequest(domain.IncidentOutcomeDeath))
	if err != nil {
		t.Fatalf("Report: %v", err)
	}
	if len(repo.created) != 1 || result.Incident == nil {
		t.Fatal("insiden harus tersimpan meski santunan gagal; kehilangan catatan insiden lebih buruk")
	}
	if result.Benefit != nil {
		t.Fatal("santunan seharusnya tidak ada saat gagal")
	}
	if result.BenefitReason == "" {
		t.Fatal("alasan kegagalan santunan wajib diisi")
	}
}

// Insiden tidak valid ditolak sebelum apa pun tersimpan.
func TestReportRejectsInvalidIncident(t *testing.T) {
	repo := &fakeSafetyIncidentRepo{}
	svc := NewSafetyIncidentService(repo, &recordingBenefitSvc{})

	req := incidentRequest(domain.IncidentOutcomeDeath)
	req.MarketCode = "" // wajib

	if _, err := svc.Report(context.Background(), req); err == nil {
		t.Fatal("insiden tanpa market_code harus ditolak")
	}
	if len(repo.created) != 0 {
		t.Fatal("tidak ada yang boleh tersimpan untuk insiden tidak valid")
	}
}

// Tanpa layanan santunan, insiden tetap tercatat.
func TestReportWorksWithoutBenefitService(t *testing.T) {
	repo := &fakeSafetyIncidentRepo{}
	svc := NewSafetyIncidentService(repo, nil)

	result, err := svc.Report(context.Background(), incidentRequest(domain.IncidentOutcomeDeath))
	if err != nil {
		t.Fatalf("Report: %v", err)
	}
	if len(repo.created) != 1 {
		t.Fatal("insiden harus tetap tersimpan")
	}
	if result.Benefit != nil || result.BenefitReason == "" {
		t.Fatal("tanpa layanan santunan, alasan harus dinyatakan")
	}
}
