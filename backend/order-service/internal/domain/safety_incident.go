package domain

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

// ErrSafetyIncidentNotFound dipakai repository saat insiden tidak ada.
var ErrSafetyIncidentNotFound = errors.New("insiden keselamatan tidak ditemukan")

// ErrSafetyIncidentInvalid menandai masukan insiden yang tidak bisa dipakai.
var ErrSafetyIncidentInvalid = errors.New("insiden keselamatan tidak valid")

type SafetySeverity string

const (
	SafetySeverityLow      SafetySeverity = "LOW"
	SafetySeverityMedium   SafetySeverity = "MEDIUM"
	SafetySeverityHigh     SafetySeverity = "HIGH"
	SafetySeverityCritical SafetySeverity = "CRITICAL"
)

type SafetyIncidentState string

const (
	SafetyIncidentOpen         SafetyIncidentState = "OPEN"
	SafetyIncidentAcknowledged SafetyIncidentState = "ACKNOWLEDGED"
	SafetyIncidentEscalated    SafetyIncidentState = "ESCALATED"
	SafetyIncidentResolved     SafetyIncidentState = "RESOLVED"
	SafetyIncidentReopened     SafetyIncidentState = "REOPENED"
	SafetyIncidentDismissed    SafetyIncidentState = "DISMISSED"
)

type SafetyEvidenceReference struct {
	ID             uuid.UUID `json:"id"`
	IncidentID     uuid.UUID `json:"incident_id"`
	ActorID        uuid.UUID `json:"actor_id"`
	ObjectKey      string    `json:"object_key"`
	SHA256         string    `json:"sha256"`
	ContentType    string    `json:"content_type"`
	SizeBytes      int64     `json:"size_bytes"`
	RetentionUntil time.Time `json:"retention_until"`
	LegalHold      bool      `json:"legal_hold"`
}

type SafetyIncident struct {
	// Tag `db` ditambahkan bersama repository: tanpa itu sqlx gagal memetakan
	// kolom (mis. "missing destination name reporter_id"), sehingga insiden tidak
	// bisa dibaca balik walau berhasil ditulis.
	ID              uuid.UUID           `json:"id" db:"id"`
	ReporterID      uuid.UUID           `json:"reporter_id" db:"reporter_id"`
	CounterpartyID  *uuid.UUID          `json:"counterparty_id,omitempty" db:"counterparty_id"`
	OrderID         *uuid.UUID          `json:"order_id,omitempty" db:"order_id"`
	ServiceCode     string              `json:"service_code" db:"service_code"`
	MarketCode      string              `json:"market_code" db:"market_code"`
	Category        string              `json:"category" db:"category"`
	Severity        SafetySeverity      `json:"severity" db:"severity"`
	State           SafetyIncidentState `json:"state" db:"state"`
	EscalationState string              `json:"escalation_state" db:"escalation_state"`
	Latitude        *float64            `json:"latitude,omitempty" db:"latitude"`
	Longitude       *float64            `json:"longitude,omitempty" db:"longitude"`
	LocationAt      *time.Time          `json:"location_at,omitempty" db:"location_at"`
	CreatedAt       time.Time           `json:"created_at" db:"created_at"`
	UpdatedAt       time.Time           `json:"updated_at" db:"updated_at"`
	// Evidence tidak punya kolom di safety_incidents (disimpan di tabel terpisah),
	// jadi ditandai agar sqlx tidak mencarinya sebagai kolom.
	Evidence []SafetyEvidenceReference `json:"evidence,omitempty" db:"-"`
}

func (i SafetyIncident) Validate() error {
	if i.ID == uuid.Nil || i.ReporterID == uuid.Nil {
		return errors.New("safety incident identity is required")
	}
	if strings.TrimSpace(i.MarketCode) == "" || strings.TrimSpace(i.Category) == "" {
		return errors.New("safety incident market and category are required")
	}
	switch i.Severity {
	case SafetySeverityLow, SafetySeverityMedium, SafetySeverityHigh, SafetySeverityCritical:
	default:
		return fmt.Errorf("unsupported safety severity %q", i.Severity)
	}
	switch i.State {
	case SafetyIncidentOpen, SafetyIncidentAcknowledged, SafetyIncidentEscalated, SafetyIncidentResolved, SafetyIncidentReopened, SafetyIncidentDismissed:
	default:
		return fmt.Errorf("unsupported safety incident state %q", i.State)
	}
	if (i.Latitude == nil) != (i.Longitude == nil) {
		return errors.New("latitude and longitude must be provided together")
	}
	if i.Latitude != nil && (*i.Latitude < -90 || *i.Latitude > 90 || *i.Longitude < -180 || *i.Longitude > 180) {
		return errors.New("safety incident location is invalid")
	}
	return nil
}

func SafetySLA(severity SafetySeverity) time.Duration {
	switch severity {
	case SafetySeverityCritical:
		return 1 * time.Minute
	case SafetySeverityHigh:
		return 5 * time.Minute
	case SafetySeverityMedium:
		return 30 * time.Minute
	default:
		return 4 * time.Hour
	}
}

func CanTransitionSafetyIncident(from, to SafetyIncidentState) bool {
	if from == to {
		return true
	}
	switch from {
	case SafetyIncidentOpen:
		return to == SafetyIncidentAcknowledged || to == SafetyIncidentEscalated || to == SafetyIncidentResolved || to == SafetyIncidentDismissed
	case SafetyIncidentAcknowledged:
		return to == SafetyIncidentEscalated || to == SafetyIncidentResolved || to == SafetyIncidentReopened
	case SafetyIncidentEscalated:
		return to == SafetyIncidentResolved || to == SafetyIncidentReopened
	case SafetyIncidentResolved, SafetyIncidentDismissed:
		return to == SafetyIncidentReopened
	case SafetyIncidentReopened:
		return to == SafetyIncidentAcknowledged || to == SafetyIncidentEscalated || to == SafetyIncidentResolved
	default:
		return false
	}
}

// SafetyIncidentRepository menyimpan insiden keselamatan.
//
// Ditambahkan bersama jalur santunan: tanpa repository, aturan tanggung jawab
// tidak punya insiden nyata untuk dioperasikan, dan tabel `safety_incidents`
// tetap berisi data yang tidak bisa ditulis aplikasi.
type SafetyIncidentRepository interface {
	Create(ctx context.Context, incident *SafetyIncident) error
	GetByID(ctx context.Context, id uuid.UUID) (*SafetyIncident, error)
	UpdateState(ctx context.Context, id uuid.UUID, state SafetyIncidentState) error
	// List mengembalikan insiden terbaru dahulu. `state` kosong berarti semua.
	// `cursor` kosong berarti halaman pertama.
	//
	// Tanpa daftar, admin harus tahu UUID insiden untuk melihat santunannya —
	// artinya fitur ini hanya bisa dipakai orang yang sudah tahu jawabannya.
	List(ctx context.Context, state SafetyIncidentState, cursor SafetyIncidentCursor, limit int) ([]SafetyIncident, error)
}

// SafetyIncidentCursor menandai posisi terakhir yang sudah dibaca.
//
// Keyset, bukan OFFSET: insiden baru terus masuk, dan OFFSET akan menggeser
// baris sehingga satu insiden muncul dua kali sementara yang lain terlewat.
// `ID` ikut disertakan karena `CreatedAt` bisa sama persis untuk beberapa baris
// (mis. hasil seed), dan tanpa tie-break baris di batas halaman akan hilang.
type SafetyIncidentCursor struct {
	CreatedAt time.Time
	ID        uuid.UUID
}

// IsZero menandai halaman pertama.
func (c SafetyIncidentCursor) IsZero() bool {
	return c.CreatedAt.IsZero() && c.ID == uuid.Nil
}

// ReportIncidentRequest adalah insiden yang dilaporkan lewat HTTP.
//
// `Victim` dan `Outcome` wajib dinyatakan, bukan disimpulkan dari `Category`.
// Kategori seperti "EMERGENCY_SOS" tidak memberi tahu apakah korban meninggal,
// dan menebak outcome berarti menebak apakah keluarga korban menerima santunan.
type ReportIncidentRequest struct {
	ReporterID         uuid.UUID
	CounterpartyID     *uuid.UUID
	OrderID            *uuid.UUID
	ServiceCode        string
	MarketCode         string
	Category           string
	Severity           SafetySeverity
	Victim             IncidentVictimParty
	Outcome            IncidentOutcome
	HadTravelInsurance bool
	CompanyAtFault     bool
	CourierID          *uuid.UUID
	BeneficiaryID      *uuid.UUID
	Latitude           *float64
	Longitude          *float64
}

// IncidentReportResult memuat insiden dan santunan yang dibuat.
//
// Benefit boleh nil: tidak setiap insiden melahirkan santunan (korban luka, atau
// besaran belum diatur). Itu bukan kegagalan — memaksakan baris akan mengarang
// nominal yang tidak pernah disetujui siapa pun.
type IncidentReportResult struct {
	Incident      *SafetyIncident
	Benefit       *IncidentBenefitPayout
	BenefitReason string
}

// SafetyIncidentService adalah permukaan yang dipakai handler.
type SafetyIncidentService interface {
	Report(ctx context.Context, req ReportIncidentRequest) (*IncidentReportResult, error)
	// List mengembalikan satu halaman insiden dan cursor untuk halaman berikutnya.
	// `next` kosong berarti tidak ada halaman lagi.
	List(ctx context.Context, state, cursor string, limit int) (incidents []SafetyIncident, next string, err error)
	// Transition memindahkan status insiden setelah memeriksa transisinya sah.
	Transition(ctx context.Context, incidentID uuid.UUID, target SafetyIncidentState) (*SafetyIncident, error)
}
