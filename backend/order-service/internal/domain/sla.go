package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

type SLAConfig struct {
	ID             uuid.UUID `json:"id" db:"id"`
	Model          string    `json:"model" db:"model"`
	LegNumber      int       `json:"leg_number" db:"leg_number"`
	MaxMinutes     int       `json:"max_minutes" db:"max_minutes"`
	WarningMinutes int       `json:"warning_minutes" db:"warning_minutes"`
	IsActive       bool      `json:"is_active" db:"is_active"`
}

// SLALog mirrors the sla_logs table: one row per breached order leg.
type SLALog struct {
	ID               uuid.UUID `json:"id" db:"id"`
	OrderID          string    `json:"order_id" db:"order_id"`
	OrderLegID       uuid.UUID `json:"order_leg_id" db:"order_leg_id"`
	CourierID        string    `json:"courier_id" db:"courier_id"`
	SLADeadline      time.Time `json:"sla_deadline" db:"sla_deadline"`
	BreachDetectedAt time.Time `json:"breach_detected_at" db:"breach_detected_at"`
	BreachMinutes    int       `json:"breach_minutes" db:"breach_minutes"`
	PenaltyIDR       int       `json:"penalty_idr" db:"penalty_idr"`
	CreatedAt        time.Time `json:"created_at" db:"created_at"`
}

// SLAOnTimeSnapshot is one zone/courier bucket of completed legs over a
// rolling window. On time means the leg was completed at or before its SLA
// deadline.
type SLAOnTimeSnapshot struct {
	ZoneID    string `json:"zone_id" db:"zone_id"`
	CourierID string `json:"courier_id" db:"courier_id"`
	Completed int64  `json:"completed" db:"completed"`
	OnTime    int64  `json:"on_time" db:"on_time"`
}

type SLARepository interface {
	GetConfig(ctx context.Context, model string, legNumber int) (*SLAConfig, error)
	ListActiveLegs(ctx context.Context) ([]*OrderLegSLA, error)
	// SaveSLALog reports whether the breach was newly recorded, so the caller
	// can count and notify once per leg instead of once per worker tick.
	SaveSLALog(ctx context.Context, log *SLALog) (bool, error)
	GetComplianceRate(ctx context.Context, zoneID string, date string) (float64, error)
	GetOnTimeSnapshot(ctx context.Context, since time.Time) ([]*SLAOnTimeSnapshot, error)
	GetIdleCouriers(ctx context.Context, threshold time.Time) ([]*IdleCourier, error)
	SetLegSLADeadline(ctx context.Context, legID uuid.UUID, deadline time.Time) error
}

type OrderLegSLA struct {
	LegID       uuid.UUID `json:"leg_id" db:"leg_id"`
	OrderID     string    `json:"order_id" db:"order_id"`
	CourierID   string    `json:"courier_id" db:"courier_id"`
	ZoneID      string    `json:"zone_id" db:"zone_id"`
	Model       string    `json:"model" db:"model"`
	LegNumber   int       `json:"leg_number" db:"leg_number"`
	Status      string    `json:"status" db:"status"`
	SLADeadline time.Time `json:"sla_deadline" db:"sla_deadline"`
}

type IdleCourier struct {
	LegID          uuid.UUID `json:"leg_id" db:"leg_id"`
	OrderID        string    `json:"order_id" db:"order_id"`
	CourierID      string    `json:"courier_id" db:"courier_id"`
	MeetingPointID string    `json:"meeting_point_id" db:"meeting_point_id"`
	ArrivedAt      time.Time `json:"arrived_at" db:"arrived_at"`
}

type SLAService interface {
	SetSLADeadline(ctx context.Context, orderID string, legID uuid.UUID, model string, legNumber int) error
	ProcessSLAWarnings(ctx context.Context) error
	ProcessSLABreaches(ctx context.Context) error
	ProcessIdleCompensation(ctx context.Context) error
	GetComplianceDashboard(ctx context.Context, zoneID string, date string) (map[string]interface{}, error)
	PublishComplianceMetrics(ctx context.Context) error
}
