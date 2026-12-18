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

// PostgresRideDispatchRepo — RH-005: snapshot tawaran ride yang immutable.
// Kolom harga ditulis sekali saat tawaran dibuat dan tidak pernah diubah, jadi
// angka yang diterima driver adalah angka yang direproduksi jurnal settlement.
type PostgresRideDispatchRepo struct {
	primaryDB *sqlx.DB
	replicaDB *sqlx.DB
}

func NewPostgresRideDispatchRepo(primaryDB, replicaDB *sqlx.DB) *PostgresRideDispatchRepo {
	return &PostgresRideDispatchRepo{primaryDB: primaryDB, replicaDB: replicaDB}
}

const rideOfferSnapshotColumns = `
	id, order_id, driver_id, offer_seq, dispatch_mode, distance_basis,
	pickup_distance_m, fare_amount_idr, commission_rate_bps,
	commission_floor_amount_idr, max_subsidy_per_order_idr,
	pickup_incentive_amount_idr, incentive_from_commission_idr,
	incentive_from_promo_idr, incentive_unfunded_idr, funding_source,
	platform_commission_amount_idr, driver_net_payout_idr,
	pricing_policy_version, tariff_band_id, status, reservation_expires_at,
	release_reason, offered_at, finalized_at, released_at, created_at,
	active_trip_remaining_minutes, incentive_held_idr,
	pickup_fee_idr, pickup_fee_policy_version`

// CreateOfferSnapshot writes one offer. Re-sending the same
// (order, driver, offer_seq) is a no-op that returns the stored row, so a
// retried dispatch never produces a second price for the same offer.
func (r *PostgresRideDispatchRepo) CreateOfferSnapshot(ctx context.Context, snapshot domain.RideOfferSnapshot) (*domain.RideOfferSnapshot, error) {
	if err := snapshot.Validate(); err != nil {
		return nil, err
	}

	query := `
		INSERT INTO driver_offer_snapshots (
			order_id, driver_id, offer_seq, dispatch_mode, distance_basis,
			pickup_distance_m, fare_amount_idr, commission_rate_bps,
			commission_floor_amount_idr, max_subsidy_per_order_idr,
			pickup_incentive_amount_idr, incentive_from_commission_idr,
			incentive_from_promo_idr, incentive_unfunded_idr, funding_source,
			platform_commission_amount_idr, driver_net_payout_idr,
			pricing_policy_version, tariff_band_id, status,
			reservation_expires_at, offered_at, active_trip_remaining_minutes,
			incentive_held_idr, pickup_fee_idr, pickup_fee_policy_version
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25,$26)
		ON CONFLICT (order_id, driver_id, offer_seq) DO UPDATE
			SET status = driver_offer_snapshots.status
		RETURNING ` + rideOfferSnapshotColumns

	saved := domain.RideOfferSnapshot{}
	err := r.primaryDB.QueryRowxContext(ctx, query,
		snapshot.OrderID, snapshot.DriverID, snapshot.OfferSeq, snapshot.DispatchMode,
		snapshot.DistanceBasis, snapshot.PickupDistanceM, snapshot.FareIDR,
		snapshot.CommissionRateBPS, snapshot.CommissionFloorIDR, snapshot.MaxSubsidyIDR,
		snapshot.PickupIncentiveIDR, snapshot.IncentiveFromCommissionIDR,
		snapshot.IncentiveFromPromoIDR, snapshot.IncentiveUnfundedIDR,
		snapshot.FundingSource, snapshot.PlatformCommissionIDR, snapshot.DriverNetPayoutIDR,
		snapshot.PricingPolicyVersion, snapshot.TariffBandID, snapshot.Status,
		snapshot.ReservationExpiresAt, snapshot.OfferedAt, snapshot.ActiveTripRemainingMinutes,
		snapshot.IncentiveHeldIDR, snapshot.PickupFeeIDR, snapshot.PickupFeePolicyVersion,
	).Scan(
		&saved.ID, &saved.OrderID, &saved.DriverID, &saved.OfferSeq, &saved.DispatchMode,
		&saved.DistanceBasis, &saved.PickupDistanceM, &saved.FareIDR,
		&saved.CommissionRateBPS, &saved.CommissionFloorIDR, &saved.MaxSubsidyIDR,
		&saved.PickupIncentiveIDR, &saved.IncentiveFromCommissionIDR,
		&saved.IncentiveFromPromoIDR, &saved.IncentiveUnfundedIDR, &saved.FundingSource,
		&saved.PlatformCommissionIDR, &saved.DriverNetPayoutIDR,
		&saved.PricingPolicyVersion, &saved.TariffBandID, &saved.Status,
		&saved.ReservationExpiresAt, &saved.ReleaseReason, &saved.OfferedAt,
		&saved.FinalizedAt, &saved.ReleasedAt, &saved.CreatedAt,
		&saved.ActiveTripRemainingMinutes, &saved.IncentiveHeldIDR,
		&saved.PickupFeeIDR, &saved.PickupFeePolicyVersion,
	)
	if err != nil {
		return nil, fmt.Errorf("create ride offer snapshot: %w", err)
	}
	return &saved, nil
}

// FinalizeOfferSnapshot marks the newest live offer for this driver final.
// Nil, nil means there was nothing left to finalize (already released, expired
// or never created); the caller decides whether that is fatal.
func (r *PostgresRideDispatchRepo) FinalizeOfferSnapshot(ctx context.Context, orderID, driverID uuid.UUID, finalizedAt time.Time) (*domain.RideOfferSnapshot, error) {
	query := `
		UPDATE driver_offer_snapshots
		SET status = 'finalized', finalized_at = $3
		WHERE id = (
			SELECT id FROM driver_offer_snapshots
			WHERE order_id = $1 AND driver_id = $2 AND status = 'offered'
			ORDER BY offer_seq DESC
			LIMIT 1
		)
		RETURNING ` + rideOfferSnapshotColumns

	saved := domain.RideOfferSnapshot{}
	err := r.primaryDB.QueryRowxContext(ctx, query, orderID, driverID, finalizedAt).Scan(
		&saved.ID, &saved.OrderID, &saved.DriverID, &saved.OfferSeq, &saved.DispatchMode,
		&saved.DistanceBasis, &saved.PickupDistanceM, &saved.FareIDR,
		&saved.CommissionRateBPS, &saved.CommissionFloorIDR, &saved.MaxSubsidyIDR,
		&saved.PickupIncentiveIDR, &saved.IncentiveFromCommissionIDR,
		&saved.IncentiveFromPromoIDR, &saved.IncentiveUnfundedIDR, &saved.FundingSource,
		&saved.PlatformCommissionIDR, &saved.DriverNetPayoutIDR,
		&saved.PricingPolicyVersion, &saved.TariffBandID, &saved.Status,
		&saved.ReservationExpiresAt, &saved.ReleaseReason, &saved.OfferedAt,
		&saved.FinalizedAt, &saved.ReleasedAt, &saved.CreatedAt,
		&saved.ActiveTripRemainingMinutes, &saved.IncentiveHeldIDR,
		&saved.PickupFeeIDR, &saved.PickupFeePolicyVersion,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("finalize ride offer snapshot: %w", err)
	}
	return &saved, nil
}

// ReleaseOfferSnapshot frees a live offer. Releasing an offer that is already
// released or expired is a no-op, not an error, so the caller can retry.
func (r *PostgresRideDispatchRepo) ReleaseOfferSnapshot(ctx context.Context, orderID, driverID uuid.UUID, reason string, releasedAt time.Time) error {
	query := `
		UPDATE driver_offer_snapshots
		SET status = 'released', release_reason = $3, released_at = $4
		WHERE order_id = $1 AND driver_id = $2 AND status = 'offered'
	`
	if _, err := r.primaryDB.ExecContext(ctx, query, orderID, driverID, reason, releasedAt); err != nil {
		return fmt.Errorf("release ride offer snapshot: %w", err)
	}
	return nil
}

// ReleaseChainedReservationsForDriver frees every live chained reservation the
// driver holds except the order being accepted. The partial unique index allows
// one live chained reservation per driver, so accepting another order must
// release the old one in the same request.
func (r *PostgresRideDispatchRepo) ReleaseChainedReservationsForDriver(ctx context.Context, driverID, exceptOrderID uuid.UUID, reason string, releasedAt time.Time) (int64, error) {
	query := `
		UPDATE driver_offer_snapshots
		SET status = 'released', release_reason = $3, released_at = $4
		WHERE driver_id = $1 AND order_id <> $2
		  AND status = 'offered' AND dispatch_mode = 'CHAINED'
	`
	result, err := r.primaryDB.ExecContext(ctx, query, driverID, exceptOrderID, reason, releasedAt)
	if err != nil {
		return 0, fmt.Errorf("release chained ride reservations: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("release chained ride reservations: %w", err)
	}
	return affected, nil
}

// ActiveOfferSnapshot returns the offer a driver is currently bound to for an
// order: either still offered or already finalized at accept.
func (r *PostgresRideDispatchRepo) ActiveOfferSnapshot(ctx context.Context, orderID uuid.UUID) (*domain.RideOfferSnapshot, error) {
	query := `
		SELECT ` + rideOfferSnapshotColumns + `
		FROM driver_offer_snapshots
		WHERE order_id = $1 AND status IN ('offered', 'finalized')
		ORDER BY offer_seq DESC
		LIMIT 1
	`
	saved := domain.RideOfferSnapshot{}
	err := r.replicaDB.QueryRowxContext(ctx, query, orderID).Scan(
		&saved.ID, &saved.OrderID, &saved.DriverID, &saved.OfferSeq, &saved.DispatchMode,
		&saved.DistanceBasis, &saved.PickupDistanceM, &saved.FareIDR,
		&saved.CommissionRateBPS, &saved.CommissionFloorIDR, &saved.MaxSubsidyIDR,
		&saved.PickupIncentiveIDR, &saved.IncentiveFromCommissionIDR,
		&saved.IncentiveFromPromoIDR, &saved.IncentiveUnfundedIDR, &saved.FundingSource,
		&saved.PlatformCommissionIDR, &saved.DriverNetPayoutIDR,
		&saved.PricingPolicyVersion, &saved.TariffBandID, &saved.Status,
		&saved.ReservationExpiresAt, &saved.ReleaseReason, &saved.OfferedAt,
		&saved.FinalizedAt, &saved.ReleasedAt, &saved.CreatedAt,
		&saved.ActiveTripRemainingMinutes, &saved.IncentiveHeldIDR,
		&saved.PickupFeeIDR, &saved.PickupFeePolicyVersion,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("read active ride offer snapshot: %w", err)
	}
	return &saved, nil
}

// ExpireReservations releases every chained reservation whose TTL has passed
// and reports how many were expired.
func (r *PostgresRideDispatchRepo) ExpireReservations(ctx context.Context, now time.Time) (int64, error) {
	query := `
		UPDATE driver_offer_snapshots
		SET status = 'expired', released_at = $1, release_reason = 'reservation_ttl_elapsed'
		WHERE status = 'offered' AND reservation_expires_at IS NOT NULL AND reservation_expires_at <= $1
	`
	result, err := r.primaryDB.ExecContext(ctx, query, now)
	if err != nil {
		return 0, fmt.Errorf("expire ride reservations: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("expire ride reservations: %w", err)
	}
	return affected, nil
}

// Batas antrean tahanan insentif (RH-016 butir 3). Nilainya sama dengan antrean
// banding: keduanya permukaan tinjauan operator yang dibaca manusia, bukan API
// data yang dipakai program.
const (
	DefaultRideIncentiveHoldQueueLimit = 50
	MaxRideIncentiveHoldQueueLimit     = 200
)

// ListPendingIncentiveHolds mengembalikan tahanan insentif yang masih menunggu
// keputusan manusia, yang paling lama menunggu lebih dulu.
//
// Filternya `incentive_held_idr > 0`, bukan status snapshot: tahanan tetap
// tahanan meskipun penawaran sudah tidak aktif lagi, dan yang dicari peninjau
// adalah "uang siapa yang masih berhenti", bukan "penawaran mana yang terbuka".
//
// Urutan naik pada offered_at disengaja: tahanan yang paling lama tidak
// diputuskan adalah yang paling merugikan pengemudi.
func (r *PostgresRideDispatchRepo) ListPendingIncentiveHolds(ctx context.Context, limit int) ([]domain.RideIncentiveHold, error) {
	if limit <= 0 {
		limit = DefaultRideIncentiveHoldQueueLimit
	}
	if limit > MaxRideIncentiveHoldQueueLimit {
		limit = MaxRideIncentiveHoldQueueLimit
	}

	const query = `
		SELECT dos.order_id, dos.driver_id, COALESCE(u.full_name, ''), dos.incentive_held_idr,
		       dos.fare_amount_idr, dos.driver_net_payout_idr, dos.offered_at,
		       GREATEST(0, FLOOR(EXTRACT(EPOCH FROM (NOW() - dos.offered_at)) / 3600))::int
		  FROM driver_offer_snapshots dos
		  LEFT JOIN courier_profiles cp ON cp.id = dos.driver_id
		  LEFT JOIN users u ON u.id = cp.user_id
		 WHERE dos.incentive_held_idr > 0
		 ORDER BY dos.offered_at ASC, dos.order_id ASC
		 LIMIT $1`

	// Dibaca dari replika: antrean tinjauan bukan jalur penulisan, dan menahan
	// pembacaan di primary hanya menambah beban pada jalur penawaran.
	rows, err := r.replicaDB.QueryContext(ctx, query, limit)
	if err != nil {
		return nil, fmt.Errorf("list pending incentive holds: %w", err)
	}
	defer rows.Close()

	holds := make([]domain.RideIncentiveHold, 0, limit)
	for rows.Next() {
		var hold domain.RideIncentiveHold
		if err := rows.Scan(
			&hold.OrderID,
			&hold.DriverID,
			&hold.CourierName,
			&hold.HeldIDR,
			&hold.FareIDR,
			&hold.DriverNetPayoutIDR,
			&hold.OfferedAt,
			&hold.WaitingHours,
		); err != nil {
			return nil, fmt.Errorf("scan pending incentive hold: %w", err)
		}
		holds = append(holds, hold)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate pending incentive holds: %w", err)
	}
	return holds, nil
}
