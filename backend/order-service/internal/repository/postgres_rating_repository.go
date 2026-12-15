package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"tembus/order-service/internal/domain"

	"github.com/lib/pq"
)

// SaveOrderRating menyimpan rating (1-5) dan comment ke tabel orders.
// Juga menaikkan avg_rating kurir di tabel courier_profiles secara atomik.
func (r *postgresRepo) SaveOrderRating(ctx context.Context, orderID string, courierID string, rating float64, comment string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	queryOrder := `
		UPDATE orders 
		SET courier_rating = $1, rating_comment = $2, updated_at = NOW() 
		WHERE id = $3 AND courier_rating IS NULL`

	res, err := tx.ExecContext(ctx, queryOrder, rating, comment, orderID)
	if err != nil {
		return err
	}

	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return fmt.Errorf("order not found or already rated")
	}

	queryCourier := `
		UPDATE courier_profiles
		SET avg_rating = ((COALESCE(avg_rating, 5.0) * COALESCE(rating_count, 0)) + $1) / (COALESCE(rating_count, 0) + 1),
			rating_count = COALESCE(rating_count, 0) + 1,
			updated_at = NOW()
		WHERE user_id = $2
	`
	_, err = tx.ExecContext(ctx, queryCourier, rating, courierID)
	if err != nil {
		return err
	}

	return tx.Commit()
}

// SaveMerchantRating menyimpan rating makanan (FOOD-BIKE-059/060).
// INSERT ke merchant_ratings + update avg_rating merchants secara atomik.
// Idempotent via UNIQUE (order_id, merchant_id) — second rating → error.
func (r *postgresRepo) SaveMerchantRating(ctx context.Context, orderID string, merchantID string, ratedBy string, rating float64, comment string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	queryInsert := `
		INSERT INTO merchant_ratings (order_id, merchant_id, rated_by, stars, comment)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (order_id, merchant_id) DO NOTHING
		RETURNING id`
	var insertedID string
	if err := tx.QueryRowContext(ctx, queryInsert, orderID, merchantID, ratedBy, int(rating), comment).Scan(&insertedID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("merchant already rated for this order")
		}
		return err
	}

	queryMerchant := `
		UPDATE merchants
		SET avg_rating = ((COALESCE(avg_rating, 5.0) * COALESCE(rating_count, 0)) + $1) / (COALESCE(rating_count, 0) + 1),
			rating_count = COALESCE(rating_count, 0) + 1,
			updated_at = NOW()
		WHERE id = $2`
	_, err = tx.ExecContext(ctx, queryMerchant, rating, merchantID)
	if err != nil {
		return err
	}

	return tx.Commit()
}

// SavePassengerRating menyimpan penilaian driver terhadap penumpang (F1).
//
// Idempotent via UNIQUE (order_id, driver_id) sehingga penilaian kedua pada
// order yang sama ditolak sebagai konflik, bukan menimpa nilai sebelumnya.
// Tidak ada tabel agregat yang diperbarui: ringkasan penumpang dibaca langsung
// dari tabel ini karena penumpang belum punya tabel profil sendiri.
func (r *postgresRepo) SavePassengerRating(ctx context.Context, orderID string, driverID string, customerID string, score int, comment string, tags []string) error {
	query := `
		INSERT INTO ride_passenger_rating (order_id, driver_id, customer_id, score, comment, tags)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (order_id, driver_id) DO NOTHING
		RETURNING id`
	var insertedID string
	if tags == nil {
		// pq.Array(nil) menulis NULL, sedangkan kolom tags NOT NULL.
		tags = []string{}
	}
	if err := r.db.QueryRowContext(ctx, query, orderID, driverID, customerID, score, comment, pq.Array(tags)).Scan(&insertedID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: penumpang sudah dinilai untuk order ini", domain.ErrConflict)
		}
		return err
	}
	return nil
}

// GetPassengerRatingSummary menghitung agregat penilaian seorang penumpang
// pada arah driver menilai penumpang.
func (r *postgresRepo) GetPassengerRatingSummary(ctx context.Context, customerID string) (domain.RideRatingSummary, error) {
	query := `
		SELECT COALESCE(AVG(score), 0), COUNT(*)
		FROM ride_passenger_rating
		WHERE customer_id = $1`
	summary := domain.RideRatingSummary{
		Ratee:      domain.RideRaterCustomer,
		RatedByDir: domain.RideRaterDriver,
	}
	if err := r.readDB.QueryRowContext(ctx, query, customerID).Scan(&summary.Average, &summary.Count); err != nil {
		return domain.RideRatingSummary{}, err
	}
	return summary, nil
}

// GetDeliveredUnratedOrders mengambil order dengan status delivered, belum di-rating.
func (r *postgresRepo) GetDeliveredUnratedOrders(ctx context.Context, customerID string, maxReminder int, reminderIntervalHours int) ([]*domain.Order, error) {
	query := `
		SELECT 
			o.id, o.order_number,
			COALESCE((SELECT ol.courier_id::text FROM order_legs ol WHERE ol.order_id = o.id AND ol.leg_number = 1 LIMIT 1), ''),
			o.rating_reminder_count, o.last_rating_reminder_at
		FROM orders o
		WHERE (NULLIF($1, '') IS NULL OR o.customer_id = NULLIF($1, '')::uuid)
		AND o.status = 'delivered'
		AND o.courier_rating IS NULL
		AND COALESCE(o.rating_reminder_count, 0) < $2
		AND (o.last_rating_reminder_at IS NULL OR o.last_rating_reminder_at < NOW() - INTERVAL '1 hour' * $3)
		ORDER BY o.created_at DESC
		LIMIT 10
	`
	rows, err := r.readDB.QueryContext(ctx, query, customerID, maxReminder, reminderIntervalHours)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var orders []*domain.Order
	for rows.Next() {
		var o domain.Order
		var cID sql.NullString
		var lra sql.NullTime
		var rrc sql.NullInt32

		if err := rows.Scan(&o.ID, &o.OrderNumber, &cID, &rrc, &lra); err != nil {
			return nil, err
		}

		if cID.Valid {
			o.CourierID = &cID.String
		}
		if lra.Valid {
			o.LastRatingReminderAt = &lra.Time
		}
		if rrc.Valid {
			o.RatingReminderCount = int(rrc.Int32)
		}

		orders = append(orders, &o)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	for _, o := range orders {
		if o.CourierID != nil {
			info, err := r.GetCourierInfo(ctx, *o.CourierID)
			if err == nil && info != nil {
				o.Courier = info
			}
		}
	}

	return orders, nil
}

// IncrementRatingReminderCount menaikkan reminder_count.
func (r *postgresRepo) IncrementRatingReminderCount(ctx context.Context, orderID string) error {
	query := `
		UPDATE orders 
		SET rating_reminder_count = COALESCE(rating_reminder_count, 0) + 1,
			last_rating_reminder_at = NOW(),
			updated_at = NOW()
		WHERE id = $1
	`
	_, err := r.db.ExecContext(ctx, query, orderID)
	return err
}
