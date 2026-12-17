package service

import (
	"context"
	"testing"
	"time"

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

	listResult       []domain.SafetyIncident
	listErr          error
	lastLimit        int
	lastState        domain.SafetyIncidentState
	lastCursor       domain.SafetyIncidentCursor
	storedIncident   *domain.SafetyIncident
	updateStateCalls int
	updatedState     domain.SafetyIncidentState
}

func (f *fakeSafetyIncidentRepo) List(_ context.Context, state domain.SafetyIncidentState, cursor domain.SafetyIncidentCursor, limit int) ([]domain.SafetyIncident, error) {
	f.lastState = state
	f.lastCursor = cursor
	f.lastLimit = limit
	if f.listErr != nil {
		return nil, f.listErr
	}
	return f.listResult, nil
}

func (f *fakeSafetyIncidentRepo) GetByID(context.Context, uuid.UUID) (*domain.SafetyIncident, error) {
	if f.storedIncident == nil {
		return nil, domain.ErrSafetyIncidentNotFound
	}
	return f.storedIncident, nil
}

func (f *fakeSafetyIncidentRepo) UpdateState(_ context.Context, _ uuid.UUID, state domain.SafetyIncidentState) error {
	f.updateStateCalls++
	f.updatedState = state
	if f.storedIncident != nil {
		f.storedIncident.State = state
	}
	return nil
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

// Paginasi: limit+1 dibaca agar kehadiran halaman berikutnya terbukti tanpa
// kueri hitung terpisah, dan cursor yang dikembalikan menunjuk baris terakhir
// yang BENAR-BENAR terkirim (bukan baris ekstra yang dibuang).
func TestListReturnsNextCursorOnlyWhenMoreRowsExist(t *testing.T) {
	base := time.Now().Add(-time.Hour)
	var made []domain.SafetyIncident
	for i := 0; i < 3; i++ {
		made = append(made, domain.SafetyIncident{
			ID:        uuid.New(),
			State:     domain.SafetyIncidentOpen,
			CreatedAt: base.Add(time.Duration(i) * time.Minute),
		})
	}
	// Repository mengembalikan 3 baris untuk limit 2 -> berarti masih ada lanjutan.
	repo := &fakeSafetyIncidentRepo{listResult: made}
	svc := NewSafetyIncidentService(repo, nil)

	rows, next, err := svc.List(context.Background(), "", "", 2)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("baris = %d, want 2 (limit)", len(rows))
	}
	if next == "" {
		t.Fatal("next cursor kosong padahal masih ada baris")
	}
	if repo.lastLimit != 3 {
		t.Fatalf("repository diminta limit %d, want 3 (limit+1)", repo.lastLimit)
	}
	// Cursor harus menunjuk baris terakhir yang terkirim.
	want := rows[len(rows)-1]
	decoded, err := decodeIncidentCursor(next)
	if err != nil {
		t.Fatalf("decode cursor: %v", err)
	}
	if decoded.ID != want.ID {
		t.Fatalf("cursor menunjuk %s, want %s", decoded.ID, want.ID)
	}
}

// Halaman terakhir: tidak ada cursor lanjutan.
func TestListReturnsEmptyCursorOnLastPage(t *testing.T) {
	repo := &fakeSafetyIncidentRepo{listResult: []domain.SafetyIncident{
		{ID: uuid.New(), State: domain.SafetyIncidentOpen, CreatedAt: time.Now()},
	}}
	svc := NewSafetyIncidentService(repo, nil)

	rows, next, err := svc.List(context.Background(), "", "", 5)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(rows) != 1 || next != "" {
		t.Fatalf("rows=%d next=%q, want 1 dan cursor kosong", len(rows), next)
	}
}

// Cursor rusak DITOLAK, bukan diam-diam kembali ke halaman pertama — itu akan
// mengulang data tanpa terlihat.
func TestListRejectsMalformedCursor(t *testing.T) {
	svc := NewSafetyIncidentService(&fakeSafetyIncidentRepo{}, nil)

	if _, _, err := svc.List(context.Background(), "", "bukan-cursor", 10); err == nil {
		t.Fatal("cursor rusak harus ditolak")
	}
	if _, _, err := svc.List(context.Background(), "", "!!!", 10); err == nil {
		t.Fatal("cursor tidak base64 harus ditolak")
	}
}

// Transisi tidak sah ditolak sebelum menulis apa pun.
func TestTransitionRejectsIllegalMove(t *testing.T) {
	incident := &domain.SafetyIncident{ID: uuid.New(), State: domain.SafetyIncidentResolved}
	repo := &fakeSafetyIncidentRepo{storedIncident: incident}
	svc := NewSafetyIncidentService(repo, nil)

	// RESOLVED -> OPEN tidak ada di tabel transisi (harus lewat REOPENED).
	if _, err := svc.Transition(context.Background(), incident.ID, domain.SafetyIncidentOpen); err == nil {
		t.Fatal("transisi RESOLVED -> OPEN harus ditolak")
	}
	if repo.updateStateCalls != 0 {
		t.Fatal("status tersimpan padahal transisi tidak sah")
	}
}

// Transisi sah tersimpan.
func TestTransitionAppliesLegalMove(t *testing.T) {
	incident := &domain.SafetyIncident{ID: uuid.New(), State: domain.SafetyIncidentOpen}
	repo := &fakeSafetyIncidentRepo{storedIncident: incident}
	svc := NewSafetyIncidentService(repo, nil)

	got, err := svc.Transition(context.Background(), incident.ID, domain.SafetyIncidentAcknowledged)
	if err != nil {
		t.Fatalf("Transition: %v", err)
	}
	if got.State != domain.SafetyIncidentAcknowledged {
		t.Fatalf("state = %q, want ACKNOWLEDGED", got.State)
	}
	if repo.updateStateCalls != 1 {
		t.Fatalf("UpdateState dipanggil %d kali, want 1", repo.updateStateCalls)
	}
}

// Status tujuan tak dikenal ditolak.
func TestTransitionRejectsUnknownTarget(t *testing.T) {
	incident := &domain.SafetyIncident{ID: uuid.New(), State: domain.SafetyIncidentOpen}
	svc := NewSafetyIncidentService(&fakeSafetyIncidentRepo{storedIncident: incident}, nil)

	if _, err := svc.Transition(context.Background(), incident.ID, domain.SafetyIncidentState("NYAWA")); err == nil {
		t.Fatal("status tujuan tak dikenal harus ditolak")
	}
}
