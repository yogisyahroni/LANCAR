package domain

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Status santunan yang dibayarkan atas sebuah insiden.
//
// Nama status sengaja satu arah: pending → disbursed → received. Tidak ada jalan
// kembali ke pending, karena uang yang sudah keluar tidak bisa "tidak keluar".
type IncidentBenefitStatus string

const (
	// IncidentBenefitPending berarti santunan diputuskan tetapi belum dibayarkan.
	IncidentBenefitPending IncidentBenefitStatus = "pending"
	// IncidentBenefitDisbursed berarti dana sudah dilepas ke penerima.
	IncidentBenefitDisbursed IncidentBenefitStatus = "disbursed"
	// IncidentBenefitReceived berarti penerima mengonfirmasi menerima, DENGAN bukti.
	IncidentBenefitReceived IncidentBenefitStatus = "received"
	// IncidentBenefitCancelled berarti santunan dibatalkan dan tidak dibayarkan.
	IncidentBenefitCancelled IncidentBenefitStatus = "cancelled"
)

var (
	ErrIncidentBenefitInvalid       = errors.New("santunan insiden tidak valid")
	ErrIncidentBenefitProofRequired = errors.New("santunan berstatus diterima wajib menyertakan bukti")
	ErrIncidentBenefitExists        = errors.New("santunan untuk penerima ini pada insiden ini sudah ada")
	ErrIncidentBenefitNotFound      = errors.New("santunan insiden tidak ditemukan")
)

// IncidentBenefitPayout adalah satu peristiwa pembayaran santunan.
//
// Ini bukan sekadar catatan nominal: ia yang menjawab "apakah santunan ini sudah
// diserahkan atau belum", menjadi dasar cashflow (uang keluar per periode), dan
// bahan manajemen risiko (eksposur perusahaan bila terjadi kematian).
type IncidentBenefitPayout struct {
	ID          uuid.UUID             `json:"id" db:"id"`
	IncidentID  uuid.UUID             `json:"incident_id" db:"incident_id"`
	CourierID   *uuid.UUID            `json:"courier_id,omitempty" db:"courier_id"`
	Beneficiary *uuid.UUID            `json:"beneficiary_user_id,omitempty" db:"beneficiary_user_id"`
	AmountIDR   int64                 `json:"amount_idr" db:"amount_idr"`
	Status      IncidentBenefitStatus `json:"status" db:"status"`
	ProofURL    string                `json:"proof_url,omitempty" db:"proof_url"`
	ProofNote   string                `json:"proof_note,omitempty" db:"proof_note"`
	// PolicyVersion adalah versi kebijakan/angka santunan yang dipakai saat baris
	// ini dibuat. Disalin, bukan dirujuk: bila besaran berubah tahun depan, baris
	// lama tetap menunjukkan angka yang benar-benar dibayarkan.
	PolicyVersion string     `json:"policy_version" db:"policy_version"`
	DisbursedAt   *time.Time `json:"disbursed_at,omitempty" db:"disbursed_at"`
	ReceivedAt    *time.Time `json:"received_at,omitempty" db:"received_at"`
	MarkedBy      *uuid.UUID `json:"marked_by,omitempty" db:"marked_by"`
	CreatedAt     time.Time  `json:"created_at" db:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at" db:"updated_at"`

	// PreviousStatus bukan kolom database. Dipakai saat UpdateStatus untuk
	// memastikan perubahan hanya berlaku bila status di database masih seperti
	// yang dibaca — mencegah dua admin saling menimpa tanpa sadar.
	PreviousStatus IncidentBenefitStatus `json:"-" db:"-"`
}

// Validate menolak baris yang tidak bisa dipertanggungjawabkan.
//
// Aturan yang sama ditegakkan CHECK di database. Duplikasi ini disengaja: service
// memberi pesan yang bisa ditindaklanjuti, database menjamin tidak ada jalur lain
// (backfill, skrip manual, bug) yang bisa menyelundupkan baris "diterima" tanpa
// bukti.
func (p IncidentBenefitPayout) Validate() error {
	if p.IncidentID == uuid.Nil {
		return fmt.Errorf("%w: insiden wajib diisi", ErrIncidentBenefitInvalid)
	}
	if p.AmountIDR < 0 {
		return fmt.Errorf("%w: nominal tidak boleh negatif", ErrIncidentBenefitInvalid)
	}
	if strings.TrimSpace(p.PolicyVersion) == "" {
		return fmt.Errorf("%w: versi kebijakan wajib diisi", ErrIncidentBenefitInvalid)
	}
	// Penerima harus jelas: santunan tanpa penerima tidak bisa diserahkan dan
	// tidak bisa masuk laporan.
	if p.CourierID == nil && p.Beneficiary == nil {
		return fmt.Errorf("%w: penerima santunan wajib diisi", ErrIncidentBenefitInvalid)
	}
	switch p.Status {
	case IncidentBenefitPending, IncidentBenefitDisbursed,
		IncidentBenefitReceived, IncidentBenefitCancelled:
	default:
		return fmt.Errorf("%w: status %q tidak dikenal", ErrIncidentBenefitInvalid, p.Status)
	}
	if p.Status == IncidentBenefitReceived {
		if strings.TrimSpace(p.ProofURL) == "" {
			return fmt.Errorf("%w: tanpa bukti, status diterima hanya klaim", ErrIncidentBenefitProofRequired)
		}
		if p.ReceivedAt == nil {
			return fmt.Errorf("%w: tanggal diterima wajib diisi", ErrIncidentBenefitProofRequired)
		}
	}
	if p.Status == IncidentBenefitDisbursed && p.DisbursedAt == nil {
		return fmt.Errorf("%w: tanggal pencairan wajib diisi", ErrIncidentBenefitInvalid)
	}
	return nil
}

// IncidentBenefitRepository menyimpan dan membaca santunan.
type IncidentBenefitRepository interface {
	Create(ctx context.Context, payout *IncidentBenefitPayout) error
	GetByID(ctx context.Context, id uuid.UUID) (*IncidentBenefitPayout, error)
	ListByIncident(ctx context.Context, incidentID uuid.UUID) ([]IncidentBenefitPayout, error)
	// UpdateStatus mengubah status beserta bukti/tanggalnya.
	UpdateStatus(ctx context.Context, payout *IncidentBenefitPayout) error
	// ListReceivedBetween dipakai laporan cashflow: santunan yang benar-benar
	// sudah diterima pada rentang tanggal.
	ListReceivedBetween(ctx context.Context, from, to time.Time) ([]IncidentBenefitPayout, error)
}

// IncidentBenefitService adalah permukaan yang dipakai handler.
type IncidentBenefitService interface {
	// Policy membaca kebijakan santunan yang berlaku (dari konfigurasi).
	Policy(ctx context.Context) (IncidentLiabilityPolicy, error)
	// Propose membuat santunan pending dari keputusan aturan untuk satu insiden.
	Propose(ctx context.Context, in IncidentLiabilityInput, incidentID uuid.UUID, courierID, beneficiaryID *uuid.UUID) (*IncidentBenefitPayout, error)
	MarkDisbursed(ctx context.Context, payoutID uuid.UUID, markedBy uuid.UUID) (*IncidentBenefitPayout, error)
	MarkReceived(ctx context.Context, payoutID uuid.UUID, proofURL, proofNote string, markedBy uuid.UUID) (*IncidentBenefitPayout, error)
	ListByIncident(ctx context.Context, incidentID uuid.UUID) ([]IncidentBenefitPayout, error)
}
