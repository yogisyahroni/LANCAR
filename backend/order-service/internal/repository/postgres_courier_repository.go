package repository

import (
	"context"
	"database/sql"
	"tembus/order-service/internal/domain"
)

func (r *postgresRepo) GetCourierInfo(ctx context.Context, courierID string) (*domain.CourierInfo, error) {
	query := `
		SELECT 
			u.id, u.full_name, COALESCE(u.photo_url, ''),
			COALESCE(cp.vehicle_type, ''), COALESCE(cp.vehicle_plate, ''), COALESCE(cp.courier_score, 0)
		FROM users u
		LEFT JOIN courier_profiles cp ON u.id = cp.user_id
		WHERE u.id = $1
	`
	info := &domain.CourierInfo{}
	var fullName, photoURL, vehicleType, vehiclePlate string
	var courierScore float64
	var id string

	err := r.readDB.QueryRowContext(ctx, query, courierID).Scan(
		&id, &fullName, &photoURL, &vehicleType, &vehiclePlate, &courierScore,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	info.ID = id
	info.FullName = fullName
	info.ProfilePhotoURL = photoURL
	if len(fullName) > 0 {
		info.Initial = string(fullName[0])
	}
	info.VehicleType = vehicleType
	info.VehiclePlate = vehiclePlate
	info.AvgPartnerRating = courierScore

	return info, nil
}

func (r *postgresRepo) GetUserSenderName(ctx context.Context, userID string) (string, error) {
	query := `SELECT COALESCE(awb_sender_name, '') FROM users WHERE id = $1`
	var senderName string
	err := r.db.QueryRowContext(ctx, query, userID).Scan(&senderName)
	return senderName, err
}

func (r *postgresRepo) GetUserSenderContact(ctx context.Context, userID string) (string, string, error) {
	query := `SELECT COALESCE(NULLIF(awb_sender_name, ''), NULLIF(full_name, ''), ''), COALESCE(phone_number, '') FROM users WHERE id = $1`
	var senderName, senderPhone string
	if err := r.db.QueryRowContext(ctx, query, userID).Scan(&senderName, &senderPhone); err != nil {
		return "", "", err
	}
	return senderName, senderPhone, nil
}
