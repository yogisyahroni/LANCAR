package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"tembus/order-service/internal/domain"
)

type safetyIncidentRepository struct {
	db *sqlx.DB
}

// NewSafetyIncidentRepository membuat repository insiden keselamatan.
//
// Tabel `safety_incidents` sudah ada sejak lama, tetapi tidak pernah punya
// repository maupun service — domain-nya lengkap dan tidak dipakai satu jalur
// produksi pun. Repository ini yang membuat insiden bisa dicatat lewat HTTP,
// sehingga aturan santunan punya sesuatu untuk dioperasikan.
func NewSafetyIncidentRepository(db *sqlx.DB) domain.SafetyIncidentRepository {
	return &safetyIncidentRepository{db: db}
}

func (r *safetyIncidentRepository) Create(ctx context.Context, incident *domain.SafetyIncident) error {
	query := `
		INSERT INTO safety_incidents (
			id, reporter_id, counterparty_id, order_id, service_code, market_code,
			category, severity, state, escalation_state, latitude, longitude,
			created_at, updated_at
		) VALUES (
			:id, :reporter_id, :counterparty_id, :order_id, :service_code, :market_code,
			:category, :severity, :state, :escalation_state, :latitude, :longitude,
			:created_at, :updated_at
		)`
	stmt, err := r.db.PrepareNamedContext(ctx, query)
	if err != nil {
		return fmt.Errorf("prepare insert safety incident: %w", err)
	}
	defer stmt.Close()
	if _, err := stmt.ExecContext(ctx, incident); err != nil {
		return fmt.Errorf("insert safety incident: %w", err)
	}
	return nil
}

func (r *safetyIncidentRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.SafetyIncident, error) {
	var incident domain.SafetyIncident
	query := `
		SELECT id, reporter_id, counterparty_id, order_id, service_code, market_code,
		       category, severity, state, escalation_state, latitude, longitude,
		       created_at, updated_at
		FROM safety_incidents WHERE id = $1`
	if err := r.db.GetContext(ctx, &incident, query, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrSafetyIncidentNotFound
		}
		return nil, fmt.Errorf("get safety incident: %w", err)
	}
	return &incident, nil
}

func (r *safetyIncidentRepository) UpdateState(ctx context.Context, id uuid.UUID, state domain.SafetyIncidentState) error {
	query := `UPDATE safety_incidents SET state = $1, updated_at = NOW() WHERE id = $2`
	res, err := r.db.ExecContext(ctx, query, state, id)
	if err != nil {
		return fmt.Errorf("update safety incident state: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("rows affected safety incident: %w", err)
	}
	if affected == 0 {
		return domain.ErrSafetyIncidentNotFound
	}
	return nil
}

// List mengembalikan insiden terbaru dahulu.
//
// Memakai index yang sudah ada: `idx_safety_incidents_queue (state, severity,
// created_at)`. Saat `state` kosong, kueri tetap diurutkan `created_at DESC`
// sehingga halaman pertama berisi insiden terbaru — yang biasanya sedang
// ditangani.
func (r *safetyIncidentRepository) List(ctx context.Context, state domain.SafetyIncidentState, limit int) ([]domain.SafetyIncident, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}

	base := `
		SELECT id, reporter_id, counterparty_id, order_id, service_code, market_code,
		       category, severity, state, escalation_state, latitude, longitude,
		       created_at, updated_at
		FROM safety_incidents`

	rows := []domain.SafetyIncident{}
	var err error
	if strings.TrimSpace(string(state)) == "" {
		err = r.db.SelectContext(ctx, &rows, base+` ORDER BY created_at DESC LIMIT $1`, limit)
	} else {
		err = r.db.SelectContext(ctx, &rows, base+` WHERE state = $1 ORDER BY created_at DESC LIMIT $2`, state, limit)
	}
	if err != nil {
		return nil, fmt.Errorf("list safety incidents: %w", err)
	}
	return rows, nil
}
