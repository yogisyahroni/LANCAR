package repository

import (
	"context"
	"database/sql"
	"fmt"
	"tembus/order-service/internal/domain"
)

type settlementRepo struct {
	db *sql.DB
}

func NewSettlementRepository(db *sql.DB) domain.SettlementRepository {
	return &settlementRepo{db: db}
}

func (r *settlementRepo) GetSettlementConfig(ctx context.Context, serviceCode string) (*domain.SettlementConfig, error) {
	return loadSettlementConfig(ctx, r.db, serviceCode, false)
}

// GetSettlementConfigForSettlement holds a share lock until the financial transaction commits.
func (r *settlementRepo) GetSettlementConfigForSettlement(ctx context.Context, tx *sql.Tx, serviceCode string) (*domain.SettlementConfig, error) {
	return loadSettlementConfig(ctx, tx, serviceCode, true)
}

type settlementConfigQueryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func loadSettlementConfig(ctx context.Context, q settlementConfigQueryer, serviceCode string, lock bool) (*domain.SettlementConfig, error) {
	query := `
		SELECT id, service_code, service_category, commission_basis, 
		       platform_commission_pct, mdr_pct, tax_pct,
		       courier_keeps_service_fee, courier_keeps_base_fee, courier_keeps_toll,
		       created_at, updated_at
		FROM settlement_configs 
		WHERE service_code = $1`
	if lock {
		query += " FOR SHARE"
	}

	config := &domain.SettlementConfig{}
	err := q.QueryRowContext(ctx, query, serviceCode).Scan(
		&config.ID, &config.ServiceCode, &config.ServiceCategory,
		&config.CommissionBasis, &config.PlatformCommissionPct,
		&config.MDRPct, &config.TaxPct,
		&config.CourierKeepsServiceFee, &config.CourierKeepsBaseFee, &config.CourierKeepsToll,
		&config.CreatedAt, &config.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("settlement config not found for %s: %w", serviceCode, err)
	}
	return config, nil
}

func (r *settlementRepo) GetAllSettlementConfigs(ctx context.Context) ([]*domain.SettlementConfig, error) {
	query := `
		SELECT id, service_code, service_category, commission_basis, 
		       platform_commission_pct, mdr_pct, tax_pct,
		       courier_keeps_service_fee, courier_keeps_base_fee, courier_keeps_toll,
		       created_at, updated_at
		FROM settlement_configs 
		ORDER BY service_code`

	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var configs []*domain.SettlementConfig
	for rows.Next() {
		config := &domain.SettlementConfig{}
		err := rows.Scan(
			&config.ID, &config.ServiceCode, &config.ServiceCategory,
			&config.CommissionBasis, &config.PlatformCommissionPct,
			&config.MDRPct, &config.TaxPct,
			&config.CourierKeepsServiceFee, &config.CourierKeepsBaseFee, &config.CourierKeepsToll,
			&config.CreatedAt, &config.UpdatedAt,
		)
		if err != nil {
			return nil, err
		}
		configs = append(configs, config)
	}
	return configs, nil
}

// ============================================================
// Availability Repository
// ============================================================
