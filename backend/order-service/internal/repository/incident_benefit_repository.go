package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"tembus/order-service/internal/domain"
)

type incidentBenefitRepository struct {
	db *sqlx.DB
}

// NewIncidentBenefitRepository membuat repository santunan insiden.
func NewIncidentBenefitRepository(db *sqlx.DB) domain.IncidentBenefitRepository {
	return &incidentBenefitRepository{db: db}
}

const incidentBenefitColumns = `
	id, incident_id, courier_id, beneficiary_user_id, amount_idr, status,
	proof_url, proof_note, policy_version, disbursed_at, received_at,
	marked_by, created_at, updated_at`

func (r *incidentBenefitRepository) Create(ctx context.Context, payout *domain.IncidentBenefitPayout) error {
	query := `
		INSERT INTO incident_benefit_payouts (
			incident_id, courier_id, beneficiary_user_id, amount_idr, status,
			proof_url, proof_note, policy_version, disbursed_at, received_at,
			marked_by, created_at, updated_at
		) VALUES (
			:incident_id, :courier_id, :beneficiary_user_id, :amount_idr, :status,
			:proof_url, :proof_note, :policy_version, :disbursed_at, :received_at,
			:marked_by, :created_at, :updated_at
		) RETURNING id`
	stmt, err := r.db.PrepareNamedContext(ctx, query)
	if err != nil {
		return fmt.Errorf("prepare insert incident benefit payout: %w", err)
	}
	defer stmt.Close()
	if err := stmt.GetContext(ctx, payout, payout); err != nil {
		// Pelanggaran UNIQUE berarti santunan untuk penerima ini sudah ada pada
		// insiden yang sama. Diterjemahkan agar pemanggil tidak menebak dari kode
		// SQL, dan agar pembayaran ganda tidak pernah dianggap sukses.
		if isUniqueViolation(err) {
			return domain.ErrIncidentBenefitExists
		}
		return fmt.Errorf("insert incident benefit payout: %w", err)
	}
	return nil
}

func (r *incidentBenefitRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.IncidentBenefitPayout, error) {
	var payout domain.IncidentBenefitPayout
	query := `SELECT ` + incidentBenefitColumns + ` FROM incident_benefit_payouts WHERE id = $1`
	if err := r.db.GetContext(ctx, &payout, query, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrIncidentBenefitNotFound
		}
		return nil, fmt.Errorf("get incident benefit payout: %w", err)
	}
	return &payout, nil
}

func (r *incidentBenefitRepository) ListByIncident(ctx context.Context, incidentID uuid.UUID) ([]domain.IncidentBenefitPayout, error) {
	rows := []domain.IncidentBenefitPayout{}
	query := `SELECT ` + incidentBenefitColumns + `
		FROM incident_benefit_payouts WHERE incident_id = $1 ORDER BY created_at`
	if err := r.db.SelectContext(ctx, &rows, query, incidentID); err != nil {
		return nil, fmt.Errorf("list incident benefit payouts: %w", err)
	}
	return rows, nil
}

// UpdateStatus menyimpan perubahan status beserta bukti dan tanggalnya.
//
// Predikat `status = $old` mencegah dua admin saling menimpa: perubahan hanya
// berlaku bila status di database masih seperti yang dibaca. Bila tidak ada baris
// yang berubah, pemanggil mendapat error alih-alih sukses palsu.
func (r *incidentBenefitRepository) UpdateStatus(ctx context.Context, payout *domain.IncidentBenefitPayout) error {
	query := `
		UPDATE incident_benefit_payouts SET
			status = :status,
			proof_url = :proof_url,
			proof_note = :proof_note,
			disbursed_at = :disbursed_at,
			received_at = :received_at,
			marked_by = :marked_by,
			updated_at = :updated_at
		WHERE id = :id AND status = :previous_status`
	stmt, err := r.db.PrepareNamedContext(ctx, query)
	if err != nil {
		return fmt.Errorf("prepare update incident benefit payout: %w", err)
	}
	defer stmt.Close()

	params := map[string]any{
		"id":              payout.ID,
		"status":          payout.Status,
		"proof_url":       payout.ProofURL,
		"proof_note":      payout.ProofNote,
		"disbursed_at":    payout.DisbursedAt,
		"received_at":     payout.ReceivedAt,
		"marked_by":       payout.MarkedBy,
		"updated_at":      payout.UpdatedAt,
		"previous_status": payout.PreviousStatus,
	}
	res, err := stmt.ExecContext(ctx, params)
	if err != nil {
		return fmt.Errorf("update incident benefit payout: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("rows affected incident benefit payout: %w", err)
	}
	if affected == 0 {
		return fmt.Errorf("%w: status santunan sudah berubah", domain.ErrIncidentBenefitInvalid)
	}
	return nil
}

// ListReceivedBetween dipakai laporan cashflow.
func (r *incidentBenefitRepository) ListReceivedBetween(ctx context.Context, from, to time.Time) ([]domain.IncidentBenefitPayout, error) {
	rows := []domain.IncidentBenefitPayout{}
	query := `SELECT ` + incidentBenefitColumns + `
		FROM incident_benefit_payouts
		WHERE status = 'received' AND received_at >= $1 AND received_at < $2
		ORDER BY received_at`
	if err := r.db.SelectContext(ctx, &rows, query, from, to); err != nil {
		return nil, fmt.Errorf("list received incident benefits: %w", err)
	}
	return rows, nil
}

// isUniqueViolation mendeteksi pelanggaran UNIQUE Postgres (SQLSTATE 23505)
// tanpa mengimpor driver secara langsung di paket ini.
func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	type sqlStater interface{ SQLState() string }
	var st sqlStater
	if errors.As(err, &st) {
		return st.SQLState() == "23505"
	}
	return false
}
