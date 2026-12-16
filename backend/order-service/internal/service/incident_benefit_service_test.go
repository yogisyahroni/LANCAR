package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"tembus/order-service/internal/domain"
)

// Santunan kematian: aturan yang menentukan apakah keluarga korban menerima apa pun.
//
// Angka besaran sebelumnya konstanta kode. Keputusan pemilik 2026-12-17: ia masuk
// database karena menjadi dasar bukti penyerahan, cashflow, dan manajemen risiko.
// Test ini mengunci tiga hal yang tidak boleh melunak:
//
//  1. nol berarti BELUM DIATUR (tinjau manusia), bukan "tidak ada santunan";
//  2. status "diterima" tanpa bukti ditolak;
//  3. santunan tidak bisa langsung "diterima" tanpa dicairkan lebih dulu.

type fakeIncidentBenefitRepo struct {
	domain.IncidentBenefitRepository
	created   []*domain.IncidentBenefitPayout
	stored    *domain.IncidentBenefitPayout
	createErr error
}

func (f *fakeIncidentBenefitRepo) Create(_ context.Context, p *domain.IncidentBenefitPayout) error {
	if f.createErr != nil {
		return f.createErr
	}
	p.ID = uuid.New()
	f.created = append(f.created, p)
	return nil
}

func (f *fakeIncidentBenefitRepo) GetByID(context.Context, uuid.UUID) (*domain.IncidentBenefitPayout, error) {
	if f.stored == nil {
		return nil, domain.ErrIncidentBenefitNotFound
	}
	return f.stored, nil
}

func (f *fakeIncidentBenefitRepo) UpdateStatus(_ context.Context, p *domain.IncidentBenefitPayout) error {
	if p.PreviousStatus == "" {
		return errors.New("PreviousStatus tidak diisi; optimistic lock akan selalu gagal")
	}
	f.stored = p
	return nil
}

type fakeBenefitConfig struct {
	domain.ConfigRepository
	value int
}

func (f fakeBenefitConfig) GetIntConfig(context.Context, string, int) int { return f.value }

func driverDeathInput() domain.IncidentLiabilityInput {
	return domain.IncidentLiabilityInput{
		Victim:  domain.IncidentVictimDriver,
		Outcome: domain.IncidentOutcomeDeath,
	}
}

func newBenefitService(repo *fakeIncidentBenefitRepo, benefitIDR int) domain.IncidentBenefitService {
	return NewIncidentBenefitService(repo, fakeBenefitConfig{value: benefitIDR})
}

// Nol = belum diatur. Propose harus MENOLAK, tidak membuat baris 0 yang tampak
// seolah sudah diputuskan.
func TestProposeRejectsWhenBenefitNotConfigured(t *testing.T) {
	repo := &fakeIncidentBenefitRepo{}
	svc := newBenefitService(repo, 0)

	_, err := svc.Propose(context.Background(), driverDeathInput(), uuid.New(), nil, ptrUUID(uuid.New()))
	if err == nil {
		t.Fatal("besaran belum diatur harus ditolak, bukan membuat santunan 0")
	}
	if len(repo.created) != 0 {
		t.Fatalf("baris santunan dibuat padahal besaran belum diatur: %+v", repo.created)
	}
}

// Besaran diatur -> baris pending dengan nominal dari CONFIG, bukan konstanta.
func TestProposeUsesConfiguredAmount(t *testing.T) {
	repo := &fakeIncidentBenefitRepo{}
	svc := newBenefitService(repo, 2_500_000)

	payout, err := svc.Propose(context.Background(), driverDeathInput(), uuid.New(), nil, ptrUUID(uuid.New()))
	if err != nil {
		t.Fatalf("Propose: %v", err)
	}
	if payout.AmountIDR != 2_500_000 {
		t.Fatalf("nominal = %d, want 2500000 dari config", payout.AmountIDR)
	}
	if payout.Status != domain.IncidentBenefitPending {
		t.Fatalf("status = %s, want pending (uang tidak berpindah otomatis)", payout.Status)
	}
}

// Bukti wajib saat menandai diterima.
func TestMarkReceivedRequiresProof(t *testing.T) {
	disbursed := time.Now()
	repo := &fakeIncidentBenefitRepo{stored: &domain.IncidentBenefitPayout{
		ID:            uuid.New(),
		IncidentID:    uuid.New(),
		Beneficiary:   ptrUUID(uuid.New()),
		AmountIDR:     1_000_000,
		Status:        domain.IncidentBenefitDisbursed,
		PolicyVersion: "incident-liability-v1",
		DisbursedAt:   &disbursed,
	}}
	svc := newBenefitService(repo, 1_000_000)

	_, err := svc.MarkReceived(context.Background(), repo.stored.ID, "", "", uuid.New())
	if err == nil {
		t.Fatal("status diterima tanpa bukti harus ditolak")
	}
	if !errors.Is(err, domain.ErrIncidentBenefitProofRequired) {
		t.Fatalf("error = %v, want ErrIncidentBenefitProofRequired", err)
	}
}

// Tidak bisa melompati pencairan.
func TestMarkReceivedRequiresDisbursedFirst(t *testing.T) {
	repo := &fakeIncidentBenefitRepo{stored: &domain.IncidentBenefitPayout{
		ID:            uuid.New(),
		IncidentID:    uuid.New(),
		Beneficiary:   ptrUUID(uuid.New()),
		AmountIDR:     1_000_000,
		Status:        domain.IncidentBenefitPending,
		PolicyVersion: "incident-liability-v1",
	}}
	svc := newBenefitService(repo, 1_000_000)

	_, err := svc.MarkReceived(context.Background(), repo.stored.ID, "https://cdn.example.test/ba.pdf", "", uuid.New())
	if err == nil {
		t.Fatal("santunan pending tidak boleh langsung ditandai diterima")
	}
}

// Jalur lengkap: pending -> disbursed -> received, dengan bukti tersimpan.
func TestBenefitLifecycleWithProof(t *testing.T) {
	repo := &fakeIncidentBenefitRepo{stored: &domain.IncidentBenefitPayout{
		ID:            uuid.New(),
		IncidentID:    uuid.New(),
		Beneficiary:   ptrUUID(uuid.New()),
		AmountIDR:     1_000_000,
		Status:        domain.IncidentBenefitPending,
		PolicyVersion: "incident-liability-v1",
	}}
	svc := newBenefitService(repo, 1_000_000)

	paid, err := svc.MarkDisbursed(context.Background(), repo.stored.ID, uuid.New())
	if err != nil {
		t.Fatalf("MarkDisbursed: %v", err)
	}
	if paid.DisbursedAt == nil {
		t.Fatal("tanggal pencairan wajib terisi")
	}

	received, err := svc.MarkReceived(context.Background(), repo.stored.ID, "https://cdn.example.test/berita-acara.pdf", "diserahkan ke keluarga", uuid.New())
	if err != nil {
		t.Fatalf("MarkReceived: %v", err)
	}
	if received.Status != domain.IncidentBenefitReceived {
		t.Fatalf("status = %s, want received", received.Status)
	}
	if received.ProofURL == "" || received.ReceivedAt == nil {
		t.Fatal("bukti dan tanggal diterima wajib tersimpan")
	}
}

func ptrUUID(id uuid.UUID) *uuid.UUID { return &id }
