package repository

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/google/uuid"
	"tembus/order-service/internal/domain"
)

// PostgresRideShadowRepository writes RH-008 shadow rows.
//
// It deliberately has one method. A shadow ledger that also offered Update or
// Delete would be a ledger an incident responder cannot trust, and the database
// trigger rejects both anyway; exposing them here would only move the failure
// from compile time to runtime.
type PostgresRideShadowRepository struct {
	db *sql.DB
}

func NewPostgresRideShadowRepository(db *sql.DB) *PostgresRideShadowRepository {
	return &PostgresRideShadowRepository{db: db}
}

// RecordShadow appends one shadow row. A nil record pointer is rejected rather
// than written as a row of nulls, because an all-null row would look like a
// successful comparison that compared nothing.
func (r *PostgresRideShadowRepository) RecordShadow(ctx context.Context, record domain.ShadowRecord) error {
	if err := record.Validate(); err != nil {
		return err
	}

	id := record.ID
	if id == uuid.Nil {
		id = uuid.New()
	}

	_, err := r.db.ExecContext(ctx, `
		INSERT INTO ride_shadow_records (
			id, mode, status, order_id, driver_id, offer_seq,
			live_dispatch_mode, live_driver_net_payout_idr, live_pickup_incentive_idr, live_platform_fee_idr,
			shadow_dispatch_mode, shadow_driver_net_payout_idr, shadow_pickup_incentive_idr, shadow_platform_fee_idr,
			payout_delta_idr, incentive_delta_idr, platform_fee_delta_idr,
			policy_version, tariff_band_id, reason, correlation_id, recorded_at
		) VALUES (
			$1,$2,$3,$4,$5,$6,
			$7,$8,$9,$10,
			$11,$12,$13,$14,
			$15,$16,$17,
			$18,$19,$20,$21,$22
		)`,
		id, string(record.Mode), string(record.Status), record.OrderID, nullableUUID(record.DriverID), record.OfferSeq,
		nullableDispatchMode(record.LiveDispatchMode), nullableInt64(record.LiveDriverNetPayoutIDR),
		nullableInt64(record.LivePickupIncentiveIDR), nullableInt64(record.LivePlatformFeeIDR),
		nullableDispatchMode(record.ShadowDispatchMode), nullableInt64(record.ShadowDriverNetPayoutIDR),
		nullableInt64(record.ShadowPickupIncentiveIDR), nullableInt64(record.ShadowPlatformFeeIDR),
		nullableInt64(record.PayoutDeltaIDR), nullableInt64(record.IncentiveDeltaIDR),
		nullableInt64(record.PlatformFeeDeltaIDR),
		record.PolicyVersion, record.TariffBandID, record.Reason, record.CorrelationID, record.RecordedAt,
	)
	if err != nil {
		return fmt.Errorf("insert ride shadow record: %w", err)
	}
	return nil
}

func nullableUUID(value *uuid.UUID) any {
	if value == nil || *value == uuid.Nil {
		return nil
	}
	return *value
}

func nullableInt64(value *int64) any {
	if value == nil {
		return nil
	}
	return *value
}

func nullableDispatchMode(value *domain.DispatchMode) any {
	if value == nil {
		return nil
	}
	return string(*value)
}
