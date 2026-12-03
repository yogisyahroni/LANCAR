package repository

import (
	"context"
	"tembus/order-service/internal/domain"
)

func (r *postgresRepo) ListMeetingPoints(ctx context.Context, lat, lng float64, radiusKM float64) ([]domain.MeetingPoint, error) {
	query := `
		SELECT id, name, ST_Y(location::geometry), ST_X(location::geometry), category, address, is_active, created_at, updated_at
		FROM meeting_points
		WHERE is_active = true
		AND ST_DWithin(
			location,
			ST_SetSRID(ST_MakePoint($1, $2), 4326)::geography,
			$3 * 1000
		)
	`
	rows, err := r.db.QueryContext(ctx, query, lng, lat, radiusKM)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var mps []domain.MeetingPoint
	for rows.Next() {
		var mp domain.MeetingPoint
		if err := rows.Scan(&mp.ID, &mp.Name, &mp.Latitude, &mp.Longitude, &mp.Category, &mp.Address, &mp.IsActive, &mp.CreatedAt, &mp.UpdatedAt); err != nil {
			return nil, err
		}
		mps = append(mps, mp)
	}
	return mps, nil
}

func (r *postgresRepo) CreateMeetingPoint(ctx context.Context, mp *domain.MeetingPoint) error {
	query := `
		INSERT INTO meeting_points (id, name, location, category, address, is_active, created_at, updated_at)
		VALUES ($1, $2, ST_SetSRID(ST_MakePoint($3, $4), 4326), $5, $6, $7, NOW(), NOW())
	`
	_, err := r.db.ExecContext(ctx, query, mp.ID, mp.Name, mp.Longitude, mp.Latitude, mp.Category, mp.Address, mp.IsActive)
	return err
}

func (r *postgresRepo) UpdateMeetingPoint(ctx context.Context, mp *domain.MeetingPoint) error {
	query := `
		UPDATE meeting_points
		SET name = $2, location = ST_SetSRID(ST_MakePoint($3, $4), 4326), category = $5, address = $6, is_active = $7, updated_at = NOW()
		WHERE id = $1
	`
	_, err := r.db.ExecContext(ctx, query, mp.ID, mp.Name, mp.Longitude, mp.Latitude, mp.Category, mp.Address, mp.IsActive)
	return err
}

func (r *postgresRepo) DeleteMeetingPoint(ctx context.Context, id string) error {
	query := `DELETE FROM meeting_points WHERE id = $1`
	_, err := r.db.ExecContext(ctx, query, id)
	return err
}

func (r *postgresRepo) GetMeetingPointAnalytics(ctx context.Context) ([]domain.MeetingPointAnalytics, error) {
	query := `
		SELECT mp.id, mp.name,
		       ST_Y(mp.location::geometry), ST_X(mp.location::geometry),
		       COALESCE(mp.category, ''), COALESCE(mp.address, ''), COALESCE(mp.is_active, FALSE),
		       COUNT(o.id) as usage_count,
		       COALESCE(AVG(EXTRACT(EPOCH FROM (o.updated_at - o.created_at))/60), 0) as avg_wait_time
		FROM meeting_points mp
		LEFT JOIN orders o ON o.meeting_point_id = mp.id
		GROUP BY mp.id, mp.name, mp.location, mp.category, mp.address, mp.is_active
		ORDER BY usage_count DESC
	`
	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var analytics []domain.MeetingPointAnalytics
	for rows.Next() {
		var a domain.MeetingPointAnalytics
		if err := rows.Scan(&a.MeetingPointID, &a.Name, &a.Latitude, &a.Longitude, &a.Category, &a.Address, &a.IsActive, &a.UsageCount, &a.AvgWaitTimeMin); err != nil {
			return nil, err
		}
		analytics = append(analytics, a)
	}
	return analytics, nil
}
